# Exfil — Playability Pass: AI Scavs & Clarity HUD

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development. Steps use checkbox (`- [ ]`) syntax.

**Goal:** Make Exfil understandable and fun to play solo. Add server-authoritative AI "scav" bots that wander and fight, and a client clarity layer: an on-screen objective + controls, visible extraction zones, a crosshair and aim line, shot tracers, and hit/extraction feedback.

**Architecture:** Scavs are server-side game state (like loot and hit detection) — *not* in the deterministic `WorldState`, so the cross-language sim contract is untouched. A `scav` package runs simple AI (wander → chase nearest player → melee attack) each tick; a goroutine in the server entrypoint ticks it against the live world and applies scav damage to players. `ResolveShot` is extended to also damage scavs. Scav positions reach clients via a new `ScavState` message, decoded and drawn in TypeScript (scavs need no prediction, so the WASM client is unchanged). The clarity layer is pure frontend.

**Tech Stack:** Go (`server`), TypeScript/React/Canvas2D (`web`).

**Scope:** A post-completion playability pass on the finished project. Builds on all 8 plans.

**Conventions:** Commit directly to `main`, descriptive messages, no `Co-Authored-By`, never `--no-verify`; GPG-signing failure → `git -c commit.gpgsign=false commit ...`. TDD for the Go logic; the frontend rendering is build-verified with Vitest tests on pure helpers. After each task run the relevant suite; at the end `cd server && go test -race ./...`, `cargo test --workspace`, `cd web && npm run build && npm test` all clean, then `git push origin main`.

---

## Task 1: AI scav package

**Files:**
- Create: `server/internal/scav/scav.go`
- Create: `server/internal/scav/scav_test.go`

- [ ] **Step 1: Write the failing tests**

`server/internal/scav/scav_test.go`:
```go
package scav

import (
	"testing"

	"github.com/NeilP211/exfil/server/internal/fixedp"
)

func f(n int32) fixedp.Fixed { return fixedp.FromInt(n) }

func TestScavWandersWhenNoPlayerNear(t *testing.T) {
	fld := NewField([]Spawn{{PosX: f(50), PosY: f(50)}}, 1)
	start := fld.Alive()[0]
	// No players in range — the scav should still move (wander), deterministically.
	for i := 0; i < 64; i++ {
		fld.Update(nil)
	}
	end := fld.Alive()[0]
	if end.PosX == start.PosX && end.PosY == start.PosY {
		t.Fatal("a scav with no target should wander, not sit still")
	}
}

func TestScavChasesNearbyPlayer(t *testing.T) {
	fld := NewField([]Spawn{{PosX: f(50), PosY: f(50)}}, 1)
	// Player a few units to the +x side, within aggro range.
	players := []PlayerPos{{Slot: 0, X: f(60), Y: f(50), Alive: true}}
	startX := fld.Alive()[0].PosX
	for i := 0; i < 32; i++ {
		fld.Update(players)
	}
	if fld.Alive()[0].PosX <= startX {
		t.Fatal("a scav should move toward a nearby player")
	}
}

func TestScavAttacksAdjacentPlayer(t *testing.T) {
	fld := NewField([]Spawn{{PosX: f(50), PosY: f(50)}}, 1)
	players := []PlayerPos{{Slot: 2, X: f(51), Y: f(50), Alive: true}}
	var totalDmg int32
	for i := 0; i < 64; i++ {
		for _, atk := range fld.Update(players) {
			if atk.Slot != 2 {
				t.Fatalf("attack targeted wrong slot: %d", atk.Slot)
			}
			totalDmg += atk.Damage
		}
	}
	if totalDmg == 0 {
		t.Fatal("an adjacent player should be attacked")
	}
}

func TestScavShotKillsScav(t *testing.T) {
	fld := NewField([]Spawn{{PosX: f(60), PosY: f(50)}}, 1)
	id := fld.Alive()[0].ID
	// Fire enough shots straight at it from the origin along +x.
	killed := false
	for i := 0; i < 20 && !killed; i++ {
		if hitID, k, ok := fld.ResolveShot(f(50), f(50), f(1), f(0), f(60)); ok && hitID == id {
			killed = k
		}
	}
	if !killed {
		t.Fatal("repeated lined-up shots should kill the scav")
	}
	if len(fld.Alive()) != 0 {
		t.Fatal("a killed scav must leave the alive set")
	}
}
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `cd server && go test ./internal/scav/`
Expected: FAIL — `undefined: NewField`.

- [ ] **Step 3: Implement the scav field**

`server/internal/scav/scav.go`:
```go
// Package scav is server-authoritative AI: wandering "scav" bots that chase
// and attack players. Scavs are not part of the deterministic simulation —
// they are server-side game state, like loot.
package scav

import (
	"github.com/NeilP211/exfil/server/internal/fixedp"
	"github.com/NeilP211/exfil/server/internal/hit"
	"github.com/NeilP211/exfil/server/internal/simrng"
	"github.com/NeilP211/exfil/server/internal/sim"
)

const (
	ScavMaxHealth     = 50
	scavDamage        = 6
	attackCooldown    = 24 // ticks between attacks (~0.4s at 64Hz)
	aggroRadius       = 22 // whole units
	attackRadius      = 2  // whole units
	shotRange         = 60
)

var (
	moveStep = fixedp.Fixed(1024).Mul(fixedp.FromInt(6)) // matches player units/tick
	arena    = fixedp.FromInt(100)
	zero     = fixedp.Fixed(0)
)

// Spawn is where a scav starts.
type Spawn struct {
	PosX, PosY fixedp.Fixed
}

// PlayerPos is a player's position passed into the AI each tick.
type PlayerPos struct {
	Slot       int
	X, Y       fixedp.Fixed
	Alive      bool
}

// Attack is a scav hitting a player this tick.
type Attack struct {
	Slot   int
	Damage int32
}

// Scav is one AI bot.
type Scav struct {
	ID       uint32
	PosX     fixedp.Fixed
	PosY     fixedp.Fixed
	Health   int32
	cooldown int
}

// Field is all the scavs in a match.
type Field struct {
	scavs []Scav
	rng   *simrng.Pcg32
}

// NewField spawns scavs at the given points.
func NewField(spawns []Spawn, seed uint64) *Field {
	fld := &Field{rng: simrng.Seeded(seed)}
	for i, s := range spawns {
		fld.scavs = append(fld.scavs, Scav{
			ID: uint32(i + 1), PosX: s.PosX, PosY: s.PosY, Health: ScavMaxHealth,
		})
	}
	return fld
}

// Alive returns the living scavs.
func (fld *Field) Alive() []Scav {
	out := make([]Scav, 0, len(fld.scavs))
	for _, s := range fld.scavs {
		if s.Health > 0 {
			out = append(out, s)
		}
	}
	return out
}

// Update advances every scav one tick against the given player positions,
// returning any attacks that landed this tick.
func (fld *Field) Update(players []PlayerPos) []Attack {
	var attacks []Attack
	for i := range fld.scavs {
		s := &fld.scavs[i]
		if s.Health <= 0 {
			continue
		}
		if s.cooldown > 0 {
			s.cooldown--
		}
		target, ok := fld.nearestPlayer(s, players)
		if ok {
			dx := target.X.Sub(s.PosX)
			dy := target.Y.Sub(s.PosY)
			if absUnits(dx) <= attackRadius && absUnits(dy) <= attackRadius {
				if s.cooldown == 0 {
					attacks = append(attacks, Attack{Slot: target.Slot, Damage: scavDamage})
					s.cooldown = attackCooldown
				}
			} else {
				fld.step(s, signStep(dx), signStep(dy))
			}
		} else {
			// Wander: a random cardinal/diagonal nudge.
			fld.step(s, fld.randAxis(), fld.randAxis())
		}
	}
	return attacks
}

// ResolveShot damages the nearest scav along a ray; returns the scav id, whether
// it died, and whether anything was hit.
func (fld *Field) ResolveShot(ox, oy, dx, dy, maxRange fixedp.Fixed) (uint32, bool, bool) {
	best := -1
	var bestDist fixedp.Fixed
	for i := range fld.scavs {
		s := &fld.scavs[i]
		if s.Health <= 0 {
			continue
		}
		if !hit.RayHitsCircle(ox, oy, dx, dy, s.PosX, s.PosY, hit.PlayerRadius, maxRange) {
			continue
		}
		ddx := s.PosX.Sub(ox)
		ddy := s.PosY.Sub(oy)
		d := ddx.Mul(ddx).Add(ddy.Mul(ddy))
		if best == -1 || d < bestDist {
			best, bestDist = i, d
		}
	}
	if best == -1 {
		return 0, false, false
	}
	s := &fld.scavs[best]
	s.Health -= 25
	return s.ID, s.Health <= 0, true
}

func (fld *Field) nearestPlayer(s *Scav, players []PlayerPos) (PlayerPos, bool) {
	best := PlayerPos{}
	found := false
	var bestD int64
	for _, p := range players {
		if !p.Alive {
			continue
		}
		dx := int64(p.X.ToInt() - s.PosX.ToInt())
		dy := int64(p.Y.ToInt() - s.PosY.ToInt())
		d := dx*dx + dy*dy
		if d > int64(aggroRadius)*int64(aggroRadius) {
			continue
		}
		if !found || d < bestD {
			best, bestD, found = p, d, true
		}
	}
	return best, found
}

// step moves a scav by a signed direction, axis-separated and wall-aware.
func (fld *Field) step(s *Scav, sx, sy fixedp.Fixed) {
	candX := s.PosX.Add(sx.Mul(moveStep)).ClampTo(zero, arena)
	if !sim.PointInWall(candX, s.PosY) {
		s.PosX = candX
	}
	candY := s.PosY.Add(sy.Mul(moveStep)).ClampTo(zero, arena)
	if !sim.PointInWall(s.PosX, candY) {
		s.PosY = candY
	}
}

func (fld *Field) randAxis() fixedp.Fixed {
	return signFromU32(fld.rng.NextU32())
}

func signFromU32(v uint32) fixedp.Fixed {
	switch v % 3 {
	case 0:
		return fixedp.FromInt(-1)
	case 1:
		return fixedp.Fixed(0)
	default:
		return fixedp.FromInt(1)
	}
}

func signStep(d fixedp.Fixed) fixedp.Fixed {
	if d > 0 {
		return fixedp.FromInt(1)
	}
	if d < 0 {
		return fixedp.FromInt(-1)
	}
	return fixedp.Fixed(0)
}

func absUnits(d fixedp.Fixed) int32 {
	v := d.ToInt()
	if v < 0 {
		return -v
	}
	return v
}
```

- [ ] **Step 4: Run the tests to verify they pass**

Run: `cd server && go test ./internal/scav/`
Expected: PASS (4 tests).

- [ ] **Step 5: Commit**

```bash
git add server/internal/scav/
git commit -m "Add AI scav package: wander, chase, attack, take fire"
```

## Task 2: ScavState protocol message (Go)

**Files:**
- Modify: `protocol/PROTOCOL.md`, `server/internal/protocol/protocol.go`, `protocol_test.go`

- [ ] **Step 1: Document and test**

Append to `protocol/PROTOCOL.md`:
```markdown

## ScavState (0x25) — server -> client

`[type:u8=0x25][count:u8]` followed by `count` × `[id:u32][pos_x:i32]
[pos_y:i32][health:i32]` — the living AI scavs.
```

Add to `server/internal/protocol/protocol_test.go`:
```go
func TestEncodeDecodeScavState(t *testing.T) {
	ss := ScavState{Scavs: []ScavEntry{
		{ID: 1, PosX: 100, PosY: -50, Health: 50},
		{ID: 4, PosX: 7, PosY: 8, Health: 25},
	}}
	got, err := DecodeScavState(EncodeScavState(ss))
	if err != nil || len(got.Scavs) != 2 || got.Scavs[1] != ss.Scavs[1] {
		t.Fatalf("scav-state round-trip: %+v err=%v", got, err)
	}
}
```

- [ ] **Step 2: Run to verify failure, then implement**

Run `cd server && go test ./internal/protocol/` (FAIL: undefined). Add constant
`TypeScavState uint8 = 0x25` and append to `protocol.go`:
```go
// --- ScavState ---

// ScavEntry is one living AI scav.
type ScavEntry struct {
	ID     uint32
	PosX   int32
	PosY   int32
	Health int32
}

// ScavState lists the living scavs.
type ScavState struct {
	Scavs []ScavEntry
}

func EncodeScavState(s ScavState) []byte {
	b := make([]byte, 2+16*len(s.Scavs))
	b[0] = TypeScavState
	b[1] = uint8(len(s.Scavs))
	off := 2
	for _, e := range s.Scavs {
		binary.LittleEndian.PutUint32(b[off:], e.ID)
		binary.LittleEndian.PutUint32(b[off+4:], uint32(e.PosX))
		binary.LittleEndian.PutUint32(b[off+8:], uint32(e.PosY))
		binary.LittleEndian.PutUint32(b[off+12:], uint32(e.Health))
		off += 16
	}
	return b
}

func DecodeScavState(b []byte) (ScavState, error) {
	if len(b) < 2 || b[0] != TypeScavState {
		return ScavState{}, errBadMessage
	}
	count := int(b[1])
	if len(b) != 2+16*count {
		return ScavState{}, errBadMessage
	}
	s := ScavState{Scavs: make([]ScavEntry, count)}
	off := 2
	for i := 0; i < count; i++ {
		s.Scavs[i] = ScavEntry{
			ID:     binary.LittleEndian.Uint32(b[off:]),
			PosX:   int32(binary.LittleEndian.Uint32(b[off+4:])),
			PosY:   int32(binary.LittleEndian.Uint32(b[off+8:])),
			Health: int32(binary.LittleEndian.Uint32(b[off+12:])),
		}
		off += 16
	}
	return s, nil
}
```
Run the test — PASS. Commit:
```bash
git add protocol/PROTOCOL.md server/internal/protocol/
git commit -m "Add ScavState protocol message"
```

## Task 3: Wire scavs into the server

**Files:**
- Modify: `server/internal/game/loop.go` (add `DamagePlayer`, `PlayerPositions`)
- Modify: `server/internal/hub/hub.go` (hold a scav field; `TickScavs`, `ScavList`, scav shot resolution)
- Modify: `server/internal/game/shoot.go` or hub (shots vs scavs)
- Modify: `server/internal/wsapi/wsapi.go` (broadcast ScavState; shots hit scavs)
- Modify: `server/cmd/exfil-server/main.go` (run the scav ticker)
- Create/Modify: `server/internal/hub/scav_test.go`

- [ ] **Step 1: Add loop helpers (TDD)**

Add to `server/internal/game/loop_test.go`:
```go
func TestLoopDamagePlayer(t *testing.T) {
	loop := NewLoop()
	loop.AddPlayer(0)
	loop.DamagePlayer(0, 30)
	if loop.World().Players[0].Health != 70 {
		t.Fatalf("want 70 hp, got %d", loop.World().Players[0].Health)
	}
	loop.DamagePlayer(0, 1000)
	if loop.World().Players[0].Health != 0 {
		t.Fatal("health must clamp at 0")
	}
}
```
Run (FAIL), then add to `loop.go`:
```go
// DamagePlayer subtracts health from a player, clamped at zero.
func (l *Loop) DamagePlayer(slot int, dmg int32) {
	l.mu.Lock()
	defer l.mu.Unlock()
	p := &l.world.Players[slot]
	p.Health -= dmg
	if p.Health < 0 {
		p.Health = 0
	}
}
```
Run — PASS. Commit `git add server/internal/game/ && git commit -m "Add Loop.DamagePlayer"`.

- [ ] **Step 2: Wire scavs into the hub (TDD)**

Create `server/internal/hub/scav_test.go`:
```go
package hub

import (
	"testing"

	"github.com/NeilP211/exfil/server/internal/game"
)

func TestHubTickScavsDamagesAdjacentPlayer(t *testing.T) {
	h := NewHub(game.NewLoop())
	c, _ := h.Join()
	h.Loop().SetPosForTest(c.Slot, 50, 50)
	h.SeedScavForTest(51, 50) // a scav one unit away
	startHealth := h.Loop().World().Players[c.Slot].Health
	for i := 0; i < 64; i++ {
		h.TickScavs()
	}
	if h.Loop().World().Players[c.Slot].Health >= startHealth {
		t.Fatal("an adjacent scav should have damaged the player")
	}
}

func TestHubScavListReflectsField(t *testing.T) {
	h := NewHub(game.NewLoop())
	h.SeedScavForTest(30, 30)
	if len(h.ScavList()) != 1 {
		t.Fatalf("want 1 scav, got %d", len(h.ScavList()))
	}
}
```
Run (FAIL). Then in `hub.go`: add a `scavs *scav.Field` field; initialise it in
`NewHub` with `scav.NewField(defaultScavSpawns(), 0x5CA0)` (a few spawns around
the map, e.g. `(30,30),(70,30),(30,70),(70,70)`); import `scav`. Add:
```go
// TickScavs advances the scav AI one tick against the live world and applies
// scav melee damage to players.
func (h *Hub) TickScavs() {
	w := h.loop.World()
	var players []scav.PlayerPos
	for slot := 0; slot < sim.MaxPlayers; slot++ {
		p := w.Players[slot]
		if p.Occupied {
			players = append(players, scav.PlayerPos{
				Slot: slot, X: p.PosX, Y: p.PosY, Alive: p.Health > 0,
			})
		}
	}
	h.mu.Lock()
	attacks := h.scavs.Update(players)
	h.mu.Unlock()
	for _, a := range attacks {
		h.loop.DamagePlayer(a.Slot, a.Damage)
	}
}

// ScavList returns the living scavs (for broadcasting).
func (h *Hub) ScavList() []scav.Scav {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.scavs.Alive()
}

// ResolveScavShot damages the nearest scav along a shot's ray.
func (h *Hub) ResolveScavShot(s protocol.Shoot) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.scavs.ResolveShot(fixedp.Fixed(0).Add(0), fixedp.Fixed(0), fixedp.Fixed(s.AimX), fixedp.Fixed(s.AimY), fixedp.FromInt(60))
}

// SeedScavForTest replaces the scav field with one scav at (x,y). Test only.
func (h *Hub) SeedScavForTest(x, y int32) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.scavs = scav.NewField([]scav.Spawn{{PosX: fixedp.FromInt(x), PosY: fixedp.FromInt(y)}}, 1)
}
```
Note: the shooter's origin for a scav shot is the player's rewound position; for
simplicity have `ResolveScavShot` take the shooter slot and read its current
position. Replace the `ResolveScavShot` body with one that accepts the shooter:
```go
func (h *Hub) ResolveScavShot(shooterSlot int, s protocol.Shoot) {
	w := h.loop.World()
	sp := w.Players[shooterSlot]
	h.mu.Lock()
	defer h.mu.Unlock()
	h.scavs.ResolveShot(sp.PosX, sp.PosY, fixedp.Fixed(s.AimX), fixedp.Fixed(s.AimY), fixedp.FromInt(60))
}
```
and add the `defaultScavSpawns()` helper. Import `fixedp`, `protocol`, `scav`,
`sim` as needed. Run the tests — PASS.

- [ ] **Step 3: Broadcast ScavState and resolve scav shots in wsapi**

In `server/internal/wsapi/wsapi.go`:
- In the writer loop, after sending loot/inventory state, also send scavs:
```go
			scavMsg := protocol.EncodeScavState(scavStateOf(h))
			if err := conn.Write(ctx, websocket.MessageBinary, scavMsg); err != nil {
				conn.Close(websocket.StatusInternalError, "write failed")
				return
			}
```
- In the `TypeShoot` case, after the player `ResolveShot`, also resolve against
  scavs: `h.ResolveScavShot(client.Slot, sh)`.
- Add the helper:
```go
func scavStateOf(h *hub.Hub) protocol.ScavState {
	var ss protocol.ScavState
	for _, s := range h.ScavList() {
		ss.Scavs = append(ss.Scavs, protocol.ScavEntry{
			ID: s.ID, PosX: int32(s.PosX), PosY: int32(s.PosY), Health: s.Health,
		})
	}
	return ss
}
```
`s.PosX`/`s.PosY` are `fixedp.Fixed`; `scav.Scav` must expose them (they are
exported fields). `int32(s.PosX)` converts to the raw wire value.

- [ ] **Step 4: Run the scav AI ticker in the server entrypoint**

In `server/cmd/exfil-server/main.go`, after `go func(){ ... driver.Run ... }()`,
add a 64Hz scav ticker:
```go
	go func() {
		t := time.NewTicker(time.Second / 64)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				h.TickScavs()
			}
		}
	}()
```

- [ ] **Step 5: Verify and commit**

Run: `cd server && go vet ./... && go test -race ./...`
Expected: all packages pass, no races.
```bash
git add server/
git commit -m "Wire AI scavs into the server: ticking, damage, shots, broadcast"
```

## Task 4: Render scavs + extraction zones + aim + tracers (frontend)

**Files:**
- Modify: `web/src/protocol.ts`, `web/src/protocol.test.ts`
- Modify: `web/src/connection.ts`
- Modify: `web/src/renderer.ts`, `web/src/renderer.test.ts`
- Modify: `web/src/Match.tsx`

- [ ] **Step 1: Decode ScavState (TS, tested)**

Add to `protocol.ts`: `TYPE_SCAV_STATE = 0x25`, an `interface ScavEntry { id; posX; posY; health }`, and `decodeScavState(frame): ScavEntry[]` (mirror the Go layout: `[0x25][count][id u32, posX i32, posY i32, health i32]×count`, 16 bytes each). Add a round-trip-style decode test in `protocol.test.ts` against a hand-built byte array. Route `TYPE_SCAV_STATE` in `GameConnection` to a new `onScavs(scavs)` handler.

- [ ] **Step 2: Extend the renderer (tested where pure)**

In `renderer.ts`: add `EXTRACTION_ZONES` (from `server/internal/gamemap` — north `[44,2,56,8]`, south `[44,92,56,98]`) and draw them as translucent green rectangles labelled "EXTRACT". Add to `RenderState`: `scavs: {x,y,alive}[]`, `aim: {x,y} | null` (mouse world pos), and `tracers: {fromX,fromY,toX,toY,age}[]`. Draw scavs as orange dots, a crosshair at `aim`, a faint line from the local player to `aim`, and tracers as fading lines. Keep `worldToScreen` tests; no new pure helper strictly required, but if you add one (e.g. zone-center), test it.

- [ ] **Step 3: Wire into Match.tsx**

- Store scavs from `onScavs`; include them in the `RenderState` (convert raw Q16.16 /65536).
- Track the mouse world position each frame and pass it as `aim`.
- On shoot, push a tracer from the player to the aim point with a short lifetime; age/expire tracers in the render loop.
- Add an objective banner when the local player is inside an open extraction zone ("Standing in EXTRACT — hold position").

- [ ] **Step 4: Verify and commit**

Run: `cd web && npm test && npm run build`
Expected: tests pass, build clean.
```bash
git add web/
git commit -m "Render scavs, extraction zones, crosshair/aim line, and shot tracers"
```

## Task 5: On-screen objective and controls HUD

**Files:**
- Create: `web/src/components/Hud.tsx`
- Modify: `web/src/Match.tsx`, `web/src/styles.css`

- [ ] **Step 1: Build the HUD**

`web/src/components/Hud.tsx` — a small always-visible panel during a match:
```typescript
/** Hud shows the objective and controls so a new player knows what to do. */
export function Hud() {
  return (
    <div className="hud">
      <div className="hud-objective">Grab loot · kill scavs · reach a green EXTRACT zone to get out alive</div>
      <div className="hud-controls">WASD move · click shoot · E grab loot</div>
    </div>
  );
}
```
Add `.hud` styles to `styles.css` (bottom-centre, monospace, semi-transparent).
Render `<Hud />` in `Match.tsx` during the playing state.

- [ ] **Step 2: Verify, commit, and finish**

Run: `cd web && npm run build && npm test`, `cd server && go test -race ./...`,
`cargo test --workspace`, `cargo clippy --workspace -- -D warnings` — all clean.
```bash
git add web/
git commit -m "Add on-screen objective and controls HUD"
git push origin main
```

## Milestone check

- `cd server && go test -race ./...`, `cargo test --workspace`, `cargo clippy
  --workspace -- -D warnings`, `cd web && npm run build && npm test` — all clean.
- Solo, a player can now: see the objective and controls on screen, see green
  extraction zones to head for, see a crosshair and aim line, see tracers when
  shooting, and fight orange AI scavs that chase and attack (and die to fire).

## Self-review notes

- Scavs are server-side only (not in the deterministic `WorldState`), so the
  cross-language sim contract and conformance corpora are untouched.
- New `Hub`/`Loop` methods take their mutexes; `TickScavs` collects player
  positions, updates under lock, then applies damage via `DamagePlayer`
  (which locks the loop) outside the scav lock — no nested lock across the two
  mutexes in a way that could deadlock (hub-scav lock released before loop
  lock). Suite runs under `-race`.
- The frontend changes are additive rendering + a HUD; pure helpers get Vitest
  tests, drawing is build-verified.
