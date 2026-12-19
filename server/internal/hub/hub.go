package hub

import (
	"errors"
	"sync"

	"github.com/NeilP211/exfil/server/internal/fixedp"
	"github.com/NeilP211/exfil/server/internal/game"
	"github.com/NeilP211/exfil/server/internal/gamemap"
	"github.com/NeilP211/exfil/server/internal/interest"
	"github.com/NeilP211/exfil/server/internal/loot"
	"github.com/NeilP211/exfil/server/internal/protocol"
	"github.com/NeilP211/exfil/server/internal/scav"
	"github.com/NeilP211/exfil/server/internal/sim"
	"github.com/NeilP211/exfil/server/internal/weapon"
)

// ErrGameFull is returned by Join when every slot is taken.
var ErrGameFull = errors.New("hub: game full")

// Client identifies one connected player by its slot.
type Client struct{ Slot int }

// maxShotLog bounds the retained scav-shot history (broadcast to clients).
const maxShotLog = 256

// spawnGraceTicks is how long (~3s at 64Hz) a just-spawned player stays
// invisible to scavs, so you are not killed before you can move.
const spawnGraceTicks = 192

// Hub owns the slot allocator and mediates access to one game Loop.
type Hub struct {
	mu          sync.Mutex
	loop        *game.Loop
	slots       *Slots
	field       *loot.LootField
	inventories [sim.MaxPlayers]*loot.Inventory
	outcomes    [sim.MaxPlayers]Outcome
	extractHold [sim.MaxPlayers]int // ticks held in an open extraction zone
	spawnGrace  [sim.MaxPlayers]int // ticks a freshly-spawned player is invisible to scavs
	scavs       *scav.Field

	// shotLog is a rolling buffer of scav shots fired, broadcast to clients so
	// they can draw tracers. shotBase is the global index of shotLog[0]; each
	// connection reads forward from its own cursor via ShotsSince.
	shotLog  []protocol.ShotEvent
	shotBase int
}

func NewHub(loop *game.Loop) *Hub {
	h := &Hub{
		loop:  loop,
		slots: NewSlots(),
		field: loot.NewLootField(gamemap.LootSpawns()),
		scavs: scav.NewField(defaultScavSpawns(), 0x5CA0),
	}
	for i := range h.inventories {
		h.inventories[i] = loot.NewInventory(loot.InventoryCapacity)
	}
	return h
}

// defaultScavSpawns places scavs in the maze's side and corner rooms — well
// outside the player's spawn aggro radius (40u from the centre at (100,100)),
// so you get breathing room and engage by peeking a doorway corner. They are
// kept OUT of the centre column (the north/south corridors to the extraction
// zones) so the exits are reachable rather than blind death funnels — you still
// meet scavs while looting the side rooms. (Connectivity is asserted by a test.)
func defaultScavSpawns() []scav.Spawn {
	// Four scavs, one per corner room, deep enough that no wall-line reaches the
	// centre spawn (no instant sightline). Combined with spawn protection you get
	// breathing room and engage by peeking, rather than spawning into crossfire.
	return []scav.Spawn{
		{PosX: fixedp.FromInt(45), PosY: fixedp.FromInt(45)},   // NW room
		{PosX: fixedp.FromInt(155), PosY: fixedp.FromInt(45)},  // NE room
		{PosX: fixedp.FromInt(45), PosY: fixedp.FromInt(155)},  // SW room
		{PosX: fixedp.FromInt(155), PosY: fixedp.FromInt(155)}, // SE room
	}
}

// Loop exposes the underlying game loop (used by the driver and tests).
func (h *Hub) Loop() *game.Loop { return h.loop }

// Join assigns a slot, spawns the player, and returns a Client handle.
func (h *Hub) Join() (*Client, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	slot, ok := h.slots.Acquire()
	if !ok {
		return nil, ErrGameFull
	}
	h.loop.AddPlayer(slot)
	h.spawnGrace[slot] = spawnGraceTicks // ~3s of protection: scavs can't target you yet
	// Start a fresh raid for this slot: clear any prior match state left behind
	// by a previous player (otherwise a reused slot inherits e.g. an Extracted
	// outcome and the new client is told it has already extracted).
	h.outcomes[slot] = InProgress
	h.extractHold[slot] = 0
	h.inventories[slot] = loot.NewInventory(loot.InventoryCapacity)
	return &Client{Slot: slot}, nil
}

// Leave despawns the player and frees the slot.
func (h *Hub) Leave(c *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.slots.Release(c.Slot)
	h.loop.RemovePlayer(c.Slot)
}

// SubmitInput forwards a decoded client input to the loop.
func (h *Hub) SubmitInput(c *Client, in protocol.Input) {
	h.loop.SubmitInput(c.Slot, in.Seq, sim.PlayerInput{
		MoveX: in.MoveX,
		MoveY: in.MoveY,
	})
}

// ResolveShot validates a shot from a client against the lag-compensated world.
func (h *Hub) ResolveShot(c *Client, s protocol.Shoot) (protocol.Hit, bool) {
	return h.loop.ResolveShot(c.Slot, s)
}

// SnapshotFor builds a full snapshot for a client from the current world.
func (h *Hub) SnapshotFor(c *Client) protocol.Snapshot {
	w, ackSeq := h.loop.Snapshot(c.Slot)
	snap := protocol.Snapshot{
		Tick:   w.Tick,
		AckSeq: ackSeq,
	}
	vis := interest.Visible(&w, c.Slot)
	for slot := 0; slot < sim.MaxPlayers; slot++ {
		if !vis[slot] {
			continue
		}
		p := w.Players[slot]
		snap.Players = append(snap.Players, protocol.SnapPlayer{
			Slot:   uint8(slot),
			PosX:   int32(p.PosX),
			PosY:   int32(p.PosY),
			Health: p.Health,
		})
	}
	return snap
}

// TryPickup attempts a loot pickup for a client: the loot field validates
// proximity, then the player's inventory must have space.
func (h *Hub) TryPickup(c *Client, itemID uint32) (loot.ItemType, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	w := h.loop.World()
	p := w.Players[c.Slot]
	if p.Health <= 0 {
		return 0, false // a downed player cannot loot
	}
	inv := h.inventories[c.Slot]
	if !inv.HasSpace() {
		return 0, false
	}
	item, ok := h.field.TryPickup(p.PosX, p.PosY, itemID)
	if !ok {
		return 0, false
	}
	inv.TryAdd(item.Type)
	return item.Type, true
}

// InventoryFor returns the item types a client currently holds.
func (h *Hub) InventoryFor(c *Client) []loot.ItemType {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.inventories[c.Slot].Items()
}

// LootItems returns the loot still on the ground.
func (h *Hub) LootItems() []loot.Item {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.field.Active()
}

// SeedLootForTest replaces the loot field with a single item at (x,y) and
// returns its id. Test support only.
func (h *Hub) SeedLootForTest(t loot.ItemType, x, y int32) uint32 {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.field = loot.NewLootField([]loot.Spawn{
		{Type: t, PosX: fixedp.FromInt(x), PosY: fixedp.FromInt(y)},
	})
	return h.field.Active()[0].ID
}

// TickScavs advances the scav AI one tick against the live world and applies
// scav melee damage to players.
func (h *Hub) TickScavs() {
	w := h.loop.World()
	h.mu.Lock()
	var players []scav.PlayerPos
	for slot := 0; slot < sim.MaxPlayers; slot++ {
		p := w.Players[slot]
		if !p.Occupied {
			continue
		}
		if h.spawnGrace[slot] > 0 {
			h.spawnGrace[slot]-- // spawn protection: invisible to scavs this tick
			continue
		}
		players = append(players, scav.PlayerPos{
			Slot: slot, X: p.PosX, Y: p.PosY, Alive: p.Health > 0,
		})
	}
	attacks, shots := h.scavs.Update(players)
	h.mu.Unlock()
	for _, a := range attacks {
		h.loop.DamagePlayer(a.Slot, a.Damage)
	}
	if len(shots) > 0 {
		evs := make([]protocol.ShotEvent, len(shots))
		for i, s := range shots {
			evs[i] = protocol.ShotEvent{
				FromX:       int32(s.FromX),
				FromY:       int32(s.FromY),
				ToX:         int32(s.ToX),
				ToY:         int32(s.ToY),
				ShooterKind: protocol.ShooterScav,
			}
		}
		h.appendScavShots(evs)
	}
}

// appendScavShots adds newly fired scav shots to the rolling broadcast log,
// trimming the oldest beyond maxShotLog.
func (h *Hub) appendScavShots(evs []protocol.ShotEvent) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.shotLog = append(h.shotLog, evs...)
	if over := len(h.shotLog) - maxShotLog; over > 0 {
		h.shotLog = append(h.shotLog[:0], h.shotLog[over:]...)
		h.shotBase += over
	}
}

// ShotsSince returns the shots with global index >= idx and the next index a
// caller should pass on its following query. A connection advances its own
// cursor with the returned index so each shot reaches it exactly once.
func (h *Hub) ShotsSince(idx int) ([]protocol.ShotEvent, int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	next := h.shotBase + len(h.shotLog)
	start := idx - h.shotBase
	if start < 0 {
		start = 0
	}
	if start > len(h.shotLog) {
		start = len(h.shotLog)
	}
	return append([]protocol.ShotEvent(nil), h.shotLog[start:]...), next
}

// ScavList returns the living scavs (for broadcasting).
func (h *Hub) ScavList() []scav.Scav {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.scavs.Alive()
}

// ResolveScavShot damages scavs along a shot's pellets (one ray for most
// weapons, a fan for the shotgun), using the weapon's damage and range. The
// shot's origin is the shooter's current position.
func (h *Hub) ResolveScavShot(shooterSlot int, s protocol.Shoot) {
	w := h.loop.World()
	sp := w.Players[shooterSlot]
	if !sp.Occupied || sp.Health <= 0 {
		return // a downed player cannot shoot (same rule as game.ResolveShot)
	}
	st := weapon.Stats(s.Weapon)
	rng := fixedp.FromInt(st.Range)
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, dir := range weapon.PelletDirs(fixedp.Fixed(s.AimX), fixedp.Fixed(s.AimY), s.Weapon) {
		h.scavs.ResolveShot(sp.PosX, sp.PosY, dir[0], dir[1], rng, st.Damage)
	}
}

// SeedScavForTest replaces the scav field with one scav at (x,y). Test only.
func (h *Hub) SeedScavForTest(x, y int32) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.scavs = scav.NewField([]scav.Spawn{{PosX: fixedp.FromInt(x), PosY: fixedp.FromInt(y)}}, 1)
}
