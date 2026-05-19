package hub

import (
	"errors"
	"sync"

	"github.com/NeilP211/exfil/server/internal/fixedp"
	"github.com/NeilP211/exfil/server/internal/game"
	"github.com/NeilP211/exfil/server/internal/interest"
	"github.com/NeilP211/exfil/server/internal/loot"
	"github.com/NeilP211/exfil/server/internal/protocol"
	"github.com/NeilP211/exfil/server/internal/sim"
)

// ErrGameFull is returned by Join when every slot is taken.
var ErrGameFull = errors.New("hub: game full")

// Client identifies one connected player by its slot.
type Client struct{ Slot int }

// Hub owns the slot allocator and mediates access to one game Loop.
type Hub struct {
	mu          sync.Mutex
	loop        *game.Loop
	slots       *Slots
	field       *loot.LootField
	inventories [sim.MaxPlayers]*loot.Inventory
}

func NewHub(loop *game.Loop) *Hub {
	h := &Hub{
		loop:  loop,
		slots: NewSlots(),
		field: loot.NewLootField(defaultLootSpawns()),
	}
	for i := range h.inventories {
		h.inventories[i] = loot.NewInventory(loot.InventoryCapacity)
	}
	return h
}

// defaultLootSpawns is the loot layout used until the map (Phase 12) supplies
// real spawn zones.
func defaultLootSpawns() []loot.Spawn {
	return []loot.Spawn{
		{Type: loot.Ammo, PosX: fixedp.FromInt(15), PosY: fixedp.FromInt(15)},
		{Type: loot.Medkit, PosX: fixedp.FromInt(85), PosY: fixedp.FromInt(85)},
		{Type: loot.Valuable, PosX: fixedp.FromInt(50), PosY: fixedp.FromInt(20)},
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
