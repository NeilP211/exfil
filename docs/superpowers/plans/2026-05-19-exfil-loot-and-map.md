# Exfil — Plan 3 of 5: Loot System & Game Map

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Give the game a world worth fighting over — server-authoritative loot with validated pickup and per-match inventories, and one designed map with walls (real collision), timed extraction zones, and loot-spawn zones.

**Architecture:** Loot lives in server-side game state (`loot` package), deliberately *not* in the deterministic `sim::WorldState`, so the cross-language simulation contract is untouched by item state. The map's **walls**, however, are part of the simulation — Phase 12 bumps the simulation contract to `SIM_VERSION = 2`, adds wall collision to both the Rust and Go simulations, and regenerates the conformance corpus. Extraction zones and loot-spawn points are non-physics map metadata held server-side.

**Tech Stack:** Rust (`exfil-sim`, `exfil-protocol`), Go (`server`), custom binary protocol extensions.

**Scope:** Phases 11–12 of 17. Builds on Plan 2. Plan 4 (match lifecycle + Postgres persistence + matchmaker), Plan 5 (frontend client + anti-cheat + verification harness + deploy) follow. This revises the original 4-plan split into 5 evenly-sized plans.

**Conventions (all tasks):** Commit directly to `main`, descriptive messages, no `Co-Authored-By` trailer, never `--no-verify`; GPG-signing failure → `git -c commit.gpgsign=false commit ...`. TDD: failing test first, confirm fail, implement, confirm pass, commit. After each phase: `cargo test --workspace`, `cargo clippy --workspace -- -D warnings`, `cd server && go vet ./... && go test -race ./...` all clean, then `git push origin main`.

---

## Phase 11: Loot System

Items spawn on the map under server authority; picking one up requires the server to confirm the player is close enough and has inventory space.

### Task 11.1: Item types

**Files:**
- Create: `server/internal/loot/item.go`
- Create: `server/internal/loot/item_test.go`

- [ ] **Step 1: Write the failing test**

`server/internal/loot/item_test.go`:
```go
package loot

import "testing"

func TestItemTypeNames(t *testing.T) {
	cases := map[ItemType]string{
		Ammo:     "ammo",
		Medkit:   "medkit",
		Valuable: "valuable",
	}
	for it, want := range cases {
		if got := it.String(); got != want {
			t.Errorf("%d: got %q want %q", it, got, want)
		}
	}
}

func TestItemTypeValidity(t *testing.T) {
	if !Ammo.Valid() || !Valuable.Valid() {
		t.Fatal("known item types must be valid")
	}
	if ItemType(0).Valid() || ItemType(99).Valid() {
		t.Fatal("unknown item types must be invalid")
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `cd server && go test ./internal/loot/`
Expected: FAIL — `undefined: ItemType`.

- [ ] **Step 3: Implement item types**

`server/internal/loot/item.go`:
```go
// Package loot holds server-authoritative item state: loot on the ground and
// per-match player inventories. Loot is deliberately not part of the
// deterministic simulation, so the cross-language sim contract is unaffected.
package loot

// ItemType identifies a kind of lootable item.
type ItemType uint8

const (
	Ammo     ItemType = 1
	Medkit   ItemType = 2
	Valuable ItemType = 3
)

// Valid reports whether t is a known item type.
func (t ItemType) Valid() bool {
	return t == Ammo || t == Medkit || t == Valuable
}

// String returns the lower-case name of the item type.
func (t ItemType) String() string {
	switch t {
	case Ammo:
		return "ammo"
	case Medkit:
		return "medkit"
	case Valuable:
		return "valuable"
	default:
		return "unknown"
	}
}
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `cd server && go test ./internal/loot/`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add server/internal/loot/item.go server/internal/loot/item_test.go
git commit -m "Add loot item types"
```

### Task 11.2: Loot field — ground items and validated pickup

**Files:**
- Create: `server/internal/loot/field.go`
- Create: `server/internal/loot/field_test.go`

- [ ] **Step 1: Write the failing tests**

`server/internal/loot/field_test.go`:
```go
package loot

import (
	"testing"

	"github.com/NeilP211/exfil/server/internal/fixedp"
)

func f(n int32) fixedp.Fixed { return fixedp.FromInt(n) }

func sampleField() *LootField {
	return NewLootField([]Spawn{
		{Type: Ammo, PosX: f(10), PosY: f(10)},
		{Type: Medkit, PosX: f(80), PosY: f(80)},
	})
}

func TestNewLootFieldAssignsDistinctIDs(t *testing.T) {
	lf := sampleField()
	active := lf.Active()
	if len(active) != 2 {
		t.Fatalf("want 2 active items, got %d", len(active))
	}
	if active[0].ID == active[1].ID {
		t.Fatal("loot items must have distinct IDs")
	}
}

func TestPickupSucceedsWhenClose(t *testing.T) {
	lf := sampleField()
	id := lf.Active()[0].ID // the Ammo at (10,10)
	item, ok := lf.TryPickup(f(11), f(10), id)
	if !ok || item.Type != Ammo {
		t.Fatalf("close pickup should succeed, got ok=%v item=%+v", ok, item)
	}
	if len(lf.Active()) != 1 {
		t.Fatal("a picked-up item must leave the active set")
	}
}

func TestPickupFailsWhenTooFar(t *testing.T) {
	lf := sampleField()
	id := lf.Active()[0].ID
	if _, ok := lf.TryPickup(f(50), f(50), id); ok {
		t.Fatal("pickup from across the map must fail")
	}
	if len(lf.Active()) != 2 {
		t.Fatal("a failed pickup must not remove the item")
	}
}

func TestPickupFailsForTakenOrUnknownItem(t *testing.T) {
	lf := sampleField()
	id := lf.Active()[0].ID
	lf.TryPickup(f(10), f(10), id) // take it
	if _, ok := lf.TryPickup(f(10), f(10), id); ok {
		t.Fatal("an already-taken item cannot be picked up again")
	}
	if _, ok := lf.TryPickup(f(10), f(10), 99999); ok {
		t.Fatal("an unknown item id cannot be picked up")
	}
}
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `cd server && go test ./internal/loot/ -run Pickup`
Expected: FAIL — `undefined: NewLootField`.

- [ ] **Step 3: Implement the loot field**

`server/internal/loot/field.go`:
```go
package loot

import "github.com/NeilP211/exfil/server/internal/fixedp"

// PickupRadius is how close (whole units) a player must be to take an item.
const PickupRadius = 3

// Spawn describes where a loot item starts and what it is.
type Spawn struct {
	Type ItemType
	PosX fixedp.Fixed
	PosY fixedp.Fixed
}

// Item is one loot item on the ground.
type Item struct {
	ID    uint32
	Type  ItemType
	PosX  fixedp.Fixed
	PosY  fixedp.Fixed
	Taken bool
}

// LootField is all the loot for one match.
type LootField struct {
	items []Item
}

// NewLootField creates a loot field from spawn points, assigning each item a
// distinct, stable ID (1-based).
func NewLootField(spawns []Spawn) *LootField {
	lf := &LootField{items: make([]Item, len(spawns))}
	for i, s := range spawns {
		lf.items[i] = Item{
			ID:   uint32(i + 1),
			Type: s.Type,
			PosX: s.PosX,
			PosY: s.PosY,
		}
	}
	return lf
}

// Active returns every loot item still on the ground.
func (lf *LootField) Active() []Item {
	out := make([]Item, 0, len(lf.items))
	for _, it := range lf.items {
		if !it.Taken {
			out = append(out, it)
		}
	}
	return out
}

// TryPickup validates that item `id` exists, is untaken, and is within
// PickupRadius of (px,py). On success it marks the item taken and returns it.
func (lf *LootField) TryPickup(px, py fixedp.Fixed, id uint32) (Item, bool) {
	for i := range lf.items {
		it := &lf.items[i]
		if it.ID != id || it.Taken {
			continue
		}
		dx := int64(px.ToInt() - it.PosX.ToInt())
		dy := int64(py.ToInt() - it.PosY.ToInt())
		if dx*dx+dy*dy > int64(PickupRadius)*int64(PickupRadius) {
			return Item{}, false
		}
		it.Taken = true
		return *it, true
	}
	return Item{}, false
}
```

- [ ] **Step 4: Run the tests to verify they pass**

Run: `cd server && go test ./internal/loot/`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add server/internal/loot/field.go server/internal/loot/field_test.go
git commit -m "Add loot field with proximity-validated pickup"
```

### Task 11.3: Per-player match inventory

**Files:**
- Create: `server/internal/loot/inventory.go`
- Create: `server/internal/loot/inventory_test.go`

- [ ] **Step 1: Write the failing tests**

`server/internal/loot/inventory_test.go`:
```go
package loot

import "testing"

func TestInventoryAddsUntilFull(t *testing.T) {
	inv := NewInventory(2)
	if !inv.TryAdd(Ammo) || !inv.TryAdd(Medkit) {
		t.Fatal("adding within capacity must succeed")
	}
	if inv.TryAdd(Valuable) {
		t.Fatal("adding past capacity must fail")
	}
	if len(inv.Items()) != 2 {
		t.Fatalf("want 2 items, got %d", len(inv.Items()))
	}
}

func TestInventoryHasSpace(t *testing.T) {
	inv := NewInventory(1)
	if !inv.HasSpace() {
		t.Fatal("a fresh inventory should have space")
	}
	inv.TryAdd(Ammo)
	if inv.HasSpace() {
		t.Fatal("a full inventory should report no space")
	}
}
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `cd server && go test ./internal/loot/ -run Inventory`
Expected: FAIL — `undefined: NewInventory`.

- [ ] **Step 3: Implement the inventory**

`server/internal/loot/inventory.go`:
```go
package loot

// Inventory is one player's loot held during a single match.
type Inventory struct {
	capacity int
	items    []ItemType
}

// NewInventory creates an empty inventory with the given slot capacity.
func NewInventory(capacity int) *Inventory {
	return &Inventory{capacity: capacity}
}

// HasSpace reports whether another item would fit.
func (inv *Inventory) HasSpace() bool {
	return len(inv.items) < inv.capacity
}

// TryAdd appends an item if there is space, reporting success.
func (inv *Inventory) TryAdd(t ItemType) bool {
	if !inv.HasSpace() {
		return false
	}
	inv.items = append(inv.items, t)
	return true
}

// Items returns a copy of the held items.
func (inv *Inventory) Items() []ItemType {
	out := make([]ItemType, len(inv.items))
	copy(out, inv.items)
	return out
}
```

- [ ] **Step 4: Run the tests to verify they pass**

Run: `cd server && go test ./internal/loot/`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add server/internal/loot/inventory.go server/internal/loot/inventory_test.go
git commit -m "Add per-player match inventory"
```

### Task 11.4: Loot protocol messages (Go)

**Files:**
- Modify: `protocol/PROTOCOL.md`
- Modify: `server/internal/protocol/protocol.go`, `protocol_test.go`

- [ ] **Step 1: Document the messages**

Append to `protocol/PROTOCOL.md`:
```markdown

## Pickup (0x13) — client -> server

`[type:u8=0x13][seq:u32][item_id:u32]` — a request to pick up the loot item
with the given id.

## LootState (0x23) — server -> client

`[type:u8=0x23][count:u8]` followed by `count` items, each
`[id:u32][item_type:u8][pos_x:i32][pos_y:i32]` — the loot still on the ground.

## InventoryState (0x24) — server -> client

`[type:u8=0x24][count:u8]` followed by `count` × `[item_type:u8]` — the item
types the receiving player currently holds.
```

- [ ] **Step 2: Write the failing tests**

Add to `server/internal/protocol/protocol_test.go`:
```go
func TestEncodeDecodePickup(t *testing.T) {
	got, err := DecodePickup(EncodePickup(Pickup{Seq: 12, ItemID: 7}))
	if err != nil || got.Seq != 12 || got.ItemID != 7 {
		t.Fatalf("pickup round-trip: %+v err=%v", got, err)
	}
}

func TestEncodeDecodeLootState(t *testing.T) {
	ls := LootState{Items: []LootEntry{
		{ID: 1, Type: 2, PosX: 100, PosY: -50},
		{ID: 9, Type: 1, PosX: 7, PosY: 8},
	}}
	got, err := DecodeLootState(EncodeLootState(ls))
	if err != nil || len(got.Items) != 2 || got.Items[1] != ls.Items[1] {
		t.Fatalf("loot-state round-trip: %+v err=%v", got, err)
	}
}

func TestEncodeDecodeInventoryState(t *testing.T) {
	is := InventoryState{Items: []uint8{1, 3, 3, 2}}
	got, err := DecodeInventoryState(EncodeInventoryState(is))
	if err != nil || len(got.Items) != 4 || got.Items[2] != 3 {
		t.Fatalf("inventory-state round-trip: %+v err=%v", got, err)
	}
}
```

- [ ] **Step 3: Run the tests to verify they fail**

Run: `cd server && go test ./internal/protocol/`
Expected: FAIL — `undefined: DecodePickup`.

- [ ] **Step 4: Implement the Go side**

In `server/internal/protocol/protocol.go` add type constants:
```go
	TypePickup         uint8 = 0x13
	TypeLootState      uint8 = 0x23
	TypeInventoryState uint8 = 0x24
```
Append to the file:
```go
// --- Pickup ---

// Pickup is a client's request to take a loot item.
type Pickup struct {
	Seq    uint32
	ItemID uint32
}

func EncodePickup(p Pickup) []byte {
	b := make([]byte, 9)
	b[0] = TypePickup
	binary.LittleEndian.PutUint32(b[1:], p.Seq)
	binary.LittleEndian.PutUint32(b[5:], p.ItemID)
	return b
}

func DecodePickup(b []byte) (Pickup, error) {
	if len(b) != 9 || b[0] != TypePickup {
		return Pickup{}, errBadMessage
	}
	return Pickup{
		Seq:    binary.LittleEndian.Uint32(b[1:]),
		ItemID: binary.LittleEndian.Uint32(b[5:]),
	}, nil
}

// --- LootState ---

// LootEntry is one loot item on the ground.
type LootEntry struct {
	ID   uint32
	Type uint8
	PosX int32
	PosY int32
}

// LootState lists all loot still on the ground.
type LootState struct {
	Items []LootEntry
}

func EncodeLootState(s LootState) []byte {
	b := make([]byte, 2+13*len(s.Items))
	b[0] = TypeLootState
	b[1] = uint8(len(s.Items))
	off := 2
	for _, it := range s.Items {
		binary.LittleEndian.PutUint32(b[off:], it.ID)
		b[off+4] = it.Type
		binary.LittleEndian.PutUint32(b[off+5:], uint32(it.PosX))
		binary.LittleEndian.PutUint32(b[off+9:], uint32(it.PosY))
		off += 13
	}
	return b
}

func DecodeLootState(b []byte) (LootState, error) {
	if len(b) < 2 || b[0] != TypeLootState {
		return LootState{}, errBadMessage
	}
	count := int(b[1])
	if len(b) != 2+13*count {
		return LootState{}, errBadMessage
	}
	s := LootState{Items: make([]LootEntry, count)}
	off := 2
	for i := 0; i < count; i++ {
		s.Items[i] = LootEntry{
			ID:   binary.LittleEndian.Uint32(b[off:]),
			Type: b[off+4],
			PosX: int32(binary.LittleEndian.Uint32(b[off+5:])),
			PosY: int32(binary.LittleEndian.Uint32(b[off+9:])),
		}
		off += 13
	}
	return s, nil
}

// --- InventoryState ---

// InventoryState lists the item types a player holds.
type InventoryState struct {
	Items []uint8
}

func EncodeInventoryState(s InventoryState) []byte {
	b := make([]byte, 2+len(s.Items))
	b[0] = TypeInventoryState
	b[1] = uint8(len(s.Items))
	copy(b[2:], s.Items)
	return b
}

func DecodeInventoryState(b []byte) (InventoryState, error) {
	if len(b) < 2 || b[0] != TypeInventoryState {
		return InventoryState{}, errBadMessage
	}
	count := int(b[1])
	if len(b) != 2+count {
		return InventoryState{}, errBadMessage
	}
	return InventoryState{Items: append([]uint8(nil), b[2:]...)}, nil
}
```

- [ ] **Step 5: Run the tests to verify they pass**

Run: `cd server && go test ./internal/protocol/`
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add protocol/PROTOCOL.md server/internal/protocol/
git commit -m "Add loot protocol messages (Go)"
```

### Task 11.5: Loot protocol messages (Rust)

**Files:**
- Modify: `protocol-rs/src/lib.rs`

- [ ] **Step 1: Write the failing tests**

Add to the `#[cfg(test)] mod tests` block in `protocol-rs/src/lib.rs`:
```rust
    #[test]
    fn pickup_round_trip() {
        let p = Pickup { seq: 12, item_id: 7 };
        assert_eq!(decode_pickup(&encode_pickup(p)).unwrap(), p);
    }

    #[test]
    fn loot_state_round_trip() {
        let ls = LootState {
            items: vec![
                LootEntry { id: 1, item_type: 2, pos_x: 100, pos_y: -50 },
                LootEntry { id: 9, item_type: 1, pos_x: 7, pos_y: 8 },
            ],
        };
        assert_eq!(decode_loot_state(&encode_loot_state(&ls)).unwrap(), ls);
    }

    #[test]
    fn inventory_state_round_trip() {
        let is = InventoryState { items: vec![1, 3, 3, 2] };
        assert_eq!(decode_inventory_state(&encode_inventory_state(&is)).unwrap(), is);
    }
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `cargo test -p exfil-protocol`
Expected: FAIL — `cannot find type Pickup`.

- [ ] **Step 3: Implement the Rust side**

In `protocol-rs/src/lib.rs` add constants:
```rust
pub const TYPE_PICKUP: u8 = 0x13;
pub const TYPE_LOOT_STATE: u8 = 0x23;
pub const TYPE_INVENTORY_STATE: u8 = 0x24;
```
Add above the `#[cfg(test)]` module:
```rust
// --- Pickup ---

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub struct Pickup {
    pub seq: u32,
    pub item_id: u32,
}

pub fn encode_pickup(p: Pickup) -> Vec<u8> {
    let mut b = vec![TYPE_PICKUP];
    b.extend_from_slice(&p.seq.to_le_bytes());
    b.extend_from_slice(&p.item_id.to_le_bytes());
    b
}

pub fn decode_pickup(b: &[u8]) -> Result<Pickup, DecodeError> {
    if b.len() != 9 || b[0] != TYPE_PICKUP {
        return Err(DecodeError);
    }
    Ok(Pickup { seq: rd_u32(b, 1), item_id: rd_u32(b, 5) })
}

// --- LootState ---

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub struct LootEntry {
    pub id: u32,
    pub item_type: u8,
    pub pos_x: i32,
    pub pos_y: i32,
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub struct LootState {
    pub items: Vec<LootEntry>,
}

pub fn encode_loot_state(s: &LootState) -> Vec<u8> {
    let mut b = vec![TYPE_LOOT_STATE, s.items.len() as u8];
    for it in &s.items {
        b.extend_from_slice(&it.id.to_le_bytes());
        b.push(it.item_type);
        b.extend_from_slice(&it.pos_x.to_le_bytes());
        b.extend_from_slice(&it.pos_y.to_le_bytes());
    }
    b
}

pub fn decode_loot_state(b: &[u8]) -> Result<LootState, DecodeError> {
    if b.len() < 2 || b[0] != TYPE_LOOT_STATE {
        return Err(DecodeError);
    }
    let count = b[1] as usize;
    if b.len() != 2 + 13 * count {
        return Err(DecodeError);
    }
    let mut items = Vec::with_capacity(count);
    for i in 0..count {
        let off = 2 + 13 * i;
        items.push(LootEntry {
            id: rd_u32(b, off),
            item_type: b[off + 4],
            pos_x: rd_u32(b, off + 5) as i32,
            pos_y: rd_u32(b, off + 9) as i32,
        });
    }
    Ok(LootState { items })
}

// --- InventoryState ---

#[derive(Clone, Debug, PartialEq, Eq)]
pub struct InventoryState {
    pub items: Vec<u8>,
}

pub fn encode_inventory_state(s: &InventoryState) -> Vec<u8> {
    let mut b = vec![TYPE_INVENTORY_STATE, s.items.len() as u8];
    b.extend_from_slice(&s.items);
    b
}

pub fn decode_inventory_state(b: &[u8]) -> Result<InventoryState, DecodeError> {
    if b.len() < 2 || b[0] != TYPE_INVENTORY_STATE {
        return Err(DecodeError);
    }
    let count = b[1] as usize;
    if b.len() != 2 + count {
        return Err(DecodeError);
    }
    Ok(InventoryState { items: b[2..].to_vec() })
}
```

- [ ] **Step 4: Run the tests to verify they pass**

Run: `cargo test -p exfil-protocol`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add protocol-rs/src/lib.rs
git commit -m "Add loot protocol messages (Rust)"
```

### Task 11.6: Wire loot into the hub and WebSocket server

**Files:**
- Modify: `server/internal/hub/hub.go`, `hub_test.go`
- Modify: `server/internal/wsapi/wsapi.go`

- [ ] **Step 1: Write the failing hub test**

Add to `server/internal/hub/hub_test.go`:
```go
func TestHubPickupAddsToInventory(t *testing.T) {
	h := NewHub(game.NewLoop())
	c, _ := h.Join()
	h.Loop().SetPosForTest(c.Slot, 10, 10)

	// The hub seeds a loot field; place a known item next to the player.
	id := h.SeedLootForTest(loot.Ammo, 10, 10)

	got, ok := h.TryPickup(c, id)
	if !ok || got != loot.Ammo {
		t.Fatalf("pickup should succeed with the ammo, got ok=%v item=%v", ok, got)
	}
	inv := h.InventoryFor(c)
	if len(inv) != 1 || inv[0] != loot.Ammo {
		t.Fatalf("inventory should hold the ammo, got %v", inv)
	}
	// The item is gone from the ground.
	for _, it := range h.LootItems() {
		if it.ID == id {
			t.Fatal("picked-up item should no longer be on the ground")
		}
	}
}

func TestHubPickupFailsWhenFarAway(t *testing.T) {
	h := NewHub(game.NewLoop())
	c, _ := h.Join()
	h.Loop().SetPosForTest(c.Slot, 10, 10)
	id := h.SeedLootForTest(loot.Medkit, 90, 90)
	if _, ok := h.TryPickup(c, id); ok {
		t.Fatal("pickup of a distant item must fail")
	}
}
```
Add `"github.com/NeilP211/exfil/server/internal/loot"` to the hub test imports.

- [ ] **Step 2: Run the tests to verify they fail**

Run: `cd server && go test ./internal/hub/ -run Pickup`
Expected: FAIL — `undefined: SeedLootForTest`.

- [ ] **Step 3: Add loot state to the Hub**

In `server/internal/hub/hub.go`:

Add the import `"github.com/NeilP211/exfil/server/internal/loot"`.

Add fields to the `Hub` struct and initialise them in `NewHub`. The struct gains:
```go
	field       *loot.LootField
	inventories [sim.MaxPlayers]*loot.Inventory
```
In `NewHub`, after `slots: NewSlots()`, also build the loot field and inventories. Replace the `NewHub` body with:
```go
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
```
Add `"github.com/NeilP211/exfil/server/internal/fixedp"` to the hub imports.

Add `InventoryCapacity` to the loot package — append to `server/internal/loot/inventory.go`:
```go

// InventoryCapacity is the per-match inventory slot count.
const InventoryCapacity = 12
```

Add these methods to `hub.go`:
```go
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
```
Note: `Hub.World()` access here uses `h.loop.World()`, which itself locks the loop's mutex — that is a different mutex from `h.mu`, and the lock order (hub then loop) is consistent with `Join`/`Leave`, so there is no deadlock.

- [ ] **Step 4: Run the tests to verify they pass**

Run: `cd server && go test -race ./internal/hub/`
Expected: PASS.

- [ ] **Step 5: Handle Pickup messages and broadcast loot state in wsapi**

In `server/internal/wsapi/wsapi.go`:

In the reader goroutine's message `switch`, add a case:
```go
			case protocol.TypePickup:
				if pk, err := protocol.DecodePickup(m); err == nil {
					h.TryPickup(client, pk.ItemID)
				}
```

In the writer loop's `case <-ticker.C:`, after the delta snapshot is written, also send loot and inventory state:
```go
			lootMsg := protocol.EncodeLootState(lootStateOf(h))
			if err := conn.Write(ctx, websocket.MessageBinary, lootMsg); err != nil {
				conn.Close(websocket.StatusInternalError, "write failed")
				return
			}
			invMsg := protocol.EncodeInventoryState(inventoryStateOf(h, client))
			if err := conn.Write(ctx, websocket.MessageBinary, invMsg); err != nil {
				conn.Close(websocket.StatusInternalError, "write failed")
				return
			}
```

Add these helpers at the end of `wsapi.go`:
```go
// lootStateOf builds the ground-loot message from the hub.
func lootStateOf(h *hub.Hub) protocol.LootState {
	var ls protocol.LootState
	for _, it := range h.LootItems() {
		ls.Items = append(ls.Items, protocol.LootEntry{
			ID:   it.ID,
			Type: uint8(it.Type),
			PosX: int32(it.PosX),
			PosY: int32(it.PosY),
		})
	}
	return ls
}

// inventoryStateOf builds a client's inventory message from the hub.
func inventoryStateOf(h *hub.Hub, c *hub.Client) protocol.InventoryState {
	var is protocol.InventoryState
	for _, t := range h.InventoryFor(c) {
		is.Items = append(is.Items, uint8(t))
	}
	return is
}
```

- [ ] **Step 6: Run the suite to verify nothing regressed**

Run: `cd server && go test -race ./...`
Expected: PASS — all packages.

- [ ] **Step 7: Run the full suite and commit**

Run: `cargo test --workspace`, `cargo clippy --workspace -- -D warnings`, `cd server && go vet ./...` — clean.

```bash
git add server/internal/hub/ server/internal/wsapi/wsapi.go server/internal/loot/inventory.go
git commit -m "Wire loot pickup and loot/inventory broadcast into the server"
git push origin main
```

---

## Phase 12: The Game Map

One designed map with real walls (collision in the deterministic simulation), timed extraction zones, and loot-spawn zones. Adding walls changes the simulation, so the simulation contract is bumped to version 2.

### Task 12.1: Simulation contract v2 — define the walls

**Files:**
- Modify: `protocol/SIMULATION.md`

- [ ] **Step 1: Bump the contract and document the walls**

In `protocol/SIMULATION.md`, change `SIM_VERSION = 1` to `SIM_VERSION = 2`, and
append a new section:
```markdown

## Map walls (SIM_VERSION 2)

The arena contains a fixed set of axis-aligned wall rectangles. A player may
not occupy a point strictly inside a wall. Walls, in whole units as
`[min_x, min_y, max_x, max_y]`:

1. `[20, 20, 25, 60]`  — left vertical cover
2. `[75, 40, 80, 80]`  — right vertical cover
3. `[35, 30, 65, 35]`  — upper horizontal cover
4. `[40, 68, 60, 72]`  — lower horizontal cover

The arena centre `(50, 50)` — the player spawn point — is clear of all walls.

### Collision (replaces the clamp step of movement)

After computing the movement delta for a tick, position is updated
axis-separately so players slide along walls:

1. `cand_x = clamp(pos.x + dx, 0, ARENA)`. If `(cand_x, pos.y)` is inside any
   wall, discard it: `cand_x = pos.x`.
2. `cand_y = clamp(pos.y + dy, 0, ARENA)`. If `(cand_x, cand_y)` is inside any
   wall, discard it: `cand_y = pos.y`.
3. `pos = (cand_x, cand_y)`.

A point is "inside" a wall when `min_x <= x <= max_x` and
`min_y <= y <= max_y` (closed interval, all in fixed-point).
```

- [ ] **Step 2: Commit**

```bash
git add protocol/SIMULATION.md
git commit -m "Bump simulation contract to v2: define map walls"
```

### Task 12.2: Wall collision in the Rust simulation

**Files:**
- Create: `sim/src/map.rs`
- Modify: `sim/src/lib.rs`
- Modify: `sim/src/step.rs`

- [ ] **Step 1: Write the failing map test**

`sim/src/map.rs`:
```rust
//! The static map: wall rectangles. See protocol/SIMULATION.md (SIM_VERSION 2).

#[cfg(test)]
mod tests {
    use super::*;
    use crate::fixed::Fixed;

    #[test]
    fn spawn_point_is_clear() {
        assert!(!point_in_wall(Fixed::from_int(50), Fixed::from_int(50)));
    }

    #[test]
    fn wall_interior_is_blocked() {
        // Inside wall 1 [20,20,25,60].
        assert!(point_in_wall(Fixed::from_int(22), Fixed::from_int(40)));
    }

    #[test]
    fn open_ground_is_clear() {
        assert!(!point_in_wall(Fixed::from_int(10), Fixed::from_int(90)));
    }
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `cargo test -p exfil-sim map`
Expected: FAIL — `cannot find function point_in_wall`.

- [ ] **Step 3: Implement the map**

Prepend to `sim/src/map.rs`:
```rust
use crate::fixed::Fixed;

/// An axis-aligned wall rectangle, in Q16.16 fixed-point.
pub struct Wall {
    pub min_x: Fixed,
    pub min_y: Fixed,
    pub max_x: Fixed,
    pub max_y: Fixed,
}

const fn wall(min_x: i32, min_y: i32, max_x: i32, max_y: i32) -> Wall {
    Wall {
        min_x: Fixed::from_int(min_x),
        min_y: Fixed::from_int(min_y),
        max_x: Fixed::from_int(max_x),
        max_y: Fixed::from_int(max_y),
    }
}

/// The map's walls. See protocol/SIMULATION.md (SIM_VERSION 2).
pub const WALLS: [Wall; 4] = [
    wall(20, 20, 25, 60),
    wall(75, 40, 80, 80),
    wall(35, 30, 65, 35),
    wall(40, 68, 60, 72),
];

/// Whether the point (x, y) lies inside any wall (closed interval).
pub fn point_in_wall(x: Fixed, y: Fixed) -> bool {
    WALLS.iter().any(|w| {
        x >= w.min_x && x <= w.max_x && y >= w.min_y && y <= w.max_y
    })
}
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `cargo test -p exfil-sim map`
Expected: PASS (3 tests).

- [ ] **Step 5: Wire the module in and write the failing collision test**

Add `pub mod map;` to `sim/src/lib.rs`.

Add to the `tests` module in `sim/src/step.rs`:
```rust
    #[test]
    fn player_cannot_walk_into_a_wall() {
        let mut w = WorldState::new();
        w.spawn(0);
        // Put the player just left of wall 1 [20,20,25,60] and push right.
        w.players[0].pos_x = Fixed::from_int(19);
        w.players[0].pos_y = Fixed::from_int(40);
        let mut inputs = idle();
        inputs[0].move_x = 1;
        for _ in 0..600 {
            step(&mut w, &inputs);
        }
        // The player is stopped before entering the wall.
        assert!(w.players[0].pos_x < Fixed::from_int(20));
    }

    #[test]
    fn player_slides_along_a_wall() {
        let mut w = WorldState::new();
        w.spawn(0);
        // Against wall 1's left face, moving up-right: x blocked, y free.
        w.players[0].pos_x = Fixed::from_int(19);
        w.players[0].pos_y = Fixed::from_int(25);
        let mut inputs = idle();
        inputs[0].move_x = 1;
        inputs[0].move_y = 1;
        let start_y = w.players[0].pos_y;
        step(&mut w, &inputs);
        assert!(w.players[0].pos_y > start_y); // slid along y
        assert!(w.players[0].pos_x < Fixed::from_int(20)); // x still blocked
    }
```

- [ ] **Step 6: Run the collision tests to verify they fail**

Run: `cargo test -p exfil-sim step`
Expected: FAIL — the player walks through the wall (collision not yet added).

- [ ] **Step 7: Add wall collision to `step`**

In `sim/src/step.rs`, replace the position-update lines inside the per-slot
loop. The current code is:
```rust
        let p = &mut world.players[slot];
        p.pos_x = p.pos_x.add(dx).clamp_to(ARENA_ZERO, ARENA);
        p.pos_y = p.pos_y.add(dy).clamp_to(ARENA_ZERO, ARENA);
```
Replace it with axis-separated collision:
```rust
        let p = &mut world.players[slot];
        let cand_x = p.pos_x.add(dx).clamp_to(ARENA_ZERO, ARENA);
        if !crate::map::point_in_wall(cand_x, p.pos_y) {
            p.pos_x = cand_x;
        }
        let cand_y = p.pos_y.add(dy).clamp_to(ARENA_ZERO, ARENA);
        if !crate::map::point_in_wall(p.pos_x, cand_y) {
            p.pos_y = cand_y;
        }
```

- [ ] **Step 8: Run the tests to verify they pass**

Run: `cargo test -p exfil-sim`
Expected: PASS — map tests, both new collision tests, and the existing step
and determinism tests still pass.

- [ ] **Step 9: Commit**

```bash
git add sim/src/map.rs sim/src/lib.rs sim/src/step.rs
git commit -m "Add wall collision to the Rust simulation (SIM_VERSION 2)"
```

### Task 12.3: Wall collision in the Go simulation

**Files:**
- Create: `server/internal/sim/gamemap.go`
- Create: `server/internal/sim/gamemap_test.go`
- Modify: `server/internal/sim/sim.go`

- [ ] **Step 1: Write the failing map test**

`server/internal/sim/gamemap_test.go`:
```go
package sim

import (
	"testing"

	"github.com/NeilP211/exfil/server/internal/fixedp"
)

func TestSpawnPointIsClear(t *testing.T) {
	if PointInWall(fixedp.FromInt(50), fixedp.FromInt(50)) {
		t.Fatal("spawn point must be clear of walls")
	}
}

func TestWallInteriorIsBlocked(t *testing.T) {
	if !PointInWall(fixedp.FromInt(22), fixedp.FromInt(40)) {
		t.Fatal("a point inside wall 1 must be blocked")
	}
}

func TestOpenGroundIsClear(t *testing.T) {
	if PointInWall(fixedp.FromInt(10), fixedp.FromInt(90)) {
		t.Fatal("open ground must be clear")
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `cd server && go test ./internal/sim/ -run Wall`
Expected: FAIL — `undefined: PointInWall`.

- [ ] **Step 3: Implement the Go map**

`server/internal/sim/gamemap.go`:
```go
package sim

import "github.com/NeilP211/exfil/server/internal/fixedp"

// Wall is an axis-aligned wall rectangle. MUST match sim/src/map.rs.
type Wall struct {
	MinX, MinY, MaxX, MaxY fixedp.Fixed
}

func wall(minX, minY, maxX, maxY int32) Wall {
	return Wall{
		MinX: fixedp.FromInt(minX),
		MinY: fixedp.FromInt(minY),
		MaxX: fixedp.FromInt(maxX),
		MaxY: fixedp.FromInt(maxY),
	}
}

// Walls is the map's walls. See protocol/SIMULATION.md (SIM_VERSION 2).
var Walls = [4]Wall{
	wall(20, 20, 25, 60),
	wall(75, 40, 80, 80),
	wall(35, 30, 65, 35),
	wall(40, 68, 60, 72),
}

// PointInWall reports whether (x,y) lies inside any wall (closed interval).
func PointInWall(x, y fixedp.Fixed) bool {
	for _, w := range Walls {
		if x >= w.MinX && x <= w.MaxX && y >= w.MinY && y <= w.MaxY {
			return true
		}
	}
	return false
}
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `cd server && go test ./internal/sim/ -run Wall`
Expected: PASS.

- [ ] **Step 5: Add wall collision to the Go `Step`**

In `server/internal/sim/sim.go`, in the per-slot loop of `Step`, replace the
position-update lines. The current code is:
```go
		p := &w.Players[slot]
		p.PosX = p.PosX.Add(axis(in.MoveX)).ClampTo(arenaZero, arena)
		p.PosY = p.PosY.Add(axis(in.MoveY)).ClampTo(arenaZero, arena)
```
Replace it with:
```go
		p := &w.Players[slot]
		candX := p.PosX.Add(axis(in.MoveX)).ClampTo(arenaZero, arena)
		if !PointInWall(candX, p.PosY) {
			p.PosX = candX
		}
		candY := p.PosY.Add(axis(in.MoveY)).ClampTo(arenaZero, arena)
		if !PointInWall(p.PosX, candY) {
			p.PosY = candY
		}
```

- [ ] **Step 6: Run the sim tests to verify they pass**

Run: `cd server && go test ./internal/sim/`
Expected: PASS — map tests and existing sim tests. (The cross-language
conformance test will currently FAIL because the corpus is stale; Task 12.4
regenerates it.)

- [ ] **Step 7: Commit**

```bash
git add server/internal/sim/gamemap.go server/internal/sim/gamemap_test.go server/internal/sim/sim.go
git commit -m "Add wall collision to the Go simulation (SIM_VERSION 2)"
```

### Task 12.4: Regenerate the simulation conformance corpus

The simulation changed (walls), so the v1 corpus is stale and the Go-vs-Rust
conformance test fails against it. Regenerate it from the v2 Rust sim and
confirm the Go sim reproduces it.

**Files:**
- Modify: `protocol/corpus/sim_trace.json` (regenerated)

- [ ] **Step 1: Confirm the conformance test currently fails on the stale corpus**

Run: `cd server && go test ./internal/sim/ -run RustTrace`
Expected: FAIL — Go (v2) hashes no longer match the v1 corpus.

- [ ] **Step 2: Regenerate the corpus from the v2 Rust simulation**

Run (from the repo root):
`cargo run -p exfil-sim --bin gen_corpus > protocol/corpus/sim_trace.json`

- [ ] **Step 3: Confirm both implementations agree on the v2 corpus**

Run: `cd server && go test ./internal/sim/ -run RustTrace`
Expected: PASS — the Go v2 simulation reproduces the regenerated Rust trace
exactly, proving the wall collision is bit-identical across both languages.

Also run `cargo test -p exfil-sim --test determinism` — the replay test must
still pass.

- [ ] **Step 4: Commit**

```bash
git add protocol/corpus/sim_trace.json
git commit -m "Regenerate simulation conformance corpus for SIM_VERSION 2"
```

### Task 12.5: Map metadata — extraction zones and loot spawns

Extraction zones and loot-spawn points are not physics, so they live in a
server-side `gamemap` package rather than in the simulation.

**Files:**
- Create: `server/internal/gamemap/gamemap.go`
- Create: `server/internal/gamemap/gamemap_test.go`
- Modify: `server/internal/hub/hub.go`

- [ ] **Step 1: Write the failing tests**

`server/internal/gamemap/gamemap_test.go`:
```go
package gamemap

import (
	"testing"

	"github.com/NeilP211/exfil/server/internal/fixedp"
)

func TestExtractionZonesExist(t *testing.T) {
	if len(ExtractionZones()) < 2 {
		t.Fatal("the map needs at least two extraction zones")
	}
}

func TestExtractionZoneContains(t *testing.T) {
	z := ExtractionZones()[0]
	cx := fixedp.Fixed((int32(z.MinX) + int32(z.MaxX)) / 2)
	cy := fixedp.Fixed((int32(z.MinY) + int32(z.MaxY)) / 2)
	if !z.Contains(cx, cy) {
		t.Fatal("zone must contain its own centre")
	}
	if z.Contains(fixedp.FromInt(-5), fixedp.FromInt(-5)) {
		t.Fatal("zone must not contain a far-away point")
	}
}

func TestExtractionZoneTimedAvailability(t *testing.T) {
	z := ExtractionZones()[0]
	if z.IsOpen(z.OpenTick - 1) {
		t.Fatal("zone must be closed before its open tick")
	}
	if !z.IsOpen(z.OpenTick) {
		t.Fatal("zone must be open at its open tick")
	}
	if z.IsOpen(z.CloseTick + 1) {
		t.Fatal("zone must be closed after its close tick")
	}
}

func TestLootSpawnsExist(t *testing.T) {
	if len(LootSpawns()) < 3 {
		t.Fatal("the map needs at least three loot spawns")
	}
}
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `cd server && go test ./internal/gamemap/`
Expected: FAIL — `undefined: ExtractionZones`.

- [ ] **Step 3: Implement the map metadata**

`server/internal/gamemap/gamemap.go`:
```go
// Package gamemap holds non-physics map metadata: extraction zones and loot
// spawn points. Wall geometry lives in the simulation (server/internal/sim).
package gamemap

import (
	"github.com/NeilP211/exfil/server/internal/fixedp"
	"github.com/NeilP211/exfil/server/internal/loot"
)

// ExtractionZone is a rectangular region a player can extract from while the
// zone is open. Ticks are 64Hz authoritative ticks.
type ExtractionZone struct {
	Name                   string
	MinX, MinY, MaxX, MaxY fixedp.Fixed
	OpenTick, CloseTick    uint32
}

// Contains reports whether (x,y) lies within the zone (closed interval).
func (z ExtractionZone) Contains(x, y fixedp.Fixed) bool {
	return x >= z.MinX && x <= z.MaxX && y >= z.MinY && y <= z.MaxY
}

// IsOpen reports whether the zone accepts extractions at the given tick.
func (z ExtractionZone) IsOpen(tick uint32) bool {
	return tick >= z.OpenTick && tick <= z.CloseTick
}

func zone(name string, minX, minY, maxX, maxY int32, open, close uint32) ExtractionZone {
	return ExtractionZone{
		Name:      name,
		MinX:      fixedp.FromInt(minX),
		MinY:      fixedp.FromInt(minY),
		MaxX:      fixedp.FromInt(maxX),
		MaxY:      fixedp.FromInt(maxY),
		OpenTick:  open,
		CloseTick: close,
	}
}

// ExtractionZones returns the map's extraction zones. The two zones open at
// staggered times so players must commit to a route. (64Hz: 19200 ≈ 5 min.)
func ExtractionZones() []ExtractionZone {
	return []ExtractionZone{
		zone("north", 44, 2, 56, 8, 3840, 19200),  // opens ~1 min in
		zone("south", 44, 92, 56, 98, 0, 11520),    // open from the start
	}
}

// LootSpawns returns where loot starts on the map. High-value loot sits in
// the exposed centre; safer loot hugs the edges.
func LootSpawns() []loot.Spawn {
	return []loot.Spawn{
		{Type: loot.Ammo, PosX: fixedp.FromInt(12), PosY: fixedp.FromInt(50)},
		{Type: loot.Ammo, PosX: fixedp.FromInt(88), PosY: fixedp.FromInt(50)},
		{Type: loot.Medkit, PosX: fixedp.FromInt(50), PosY: fixedp.FromInt(85)},
		{Type: loot.Valuable, PosX: fixedp.FromInt(50), PosY: fixedp.FromInt(50)},
		{Type: loot.Valuable, PosX: fixedp.FromInt(30), PosY: fixedp.FromInt(50)},
	}
}
```

- [ ] **Step 4: Run the tests to verify they pass**

Run: `cd server && go test ./internal/gamemap/`
Expected: PASS (4 tests).

- [ ] **Step 5: Use the map's loot spawns in the hub**

In `server/internal/hub/hub.go`, replace the `defaultLootSpawns` function and
its use. Change the `field:` initialiser in `NewHub` from
`loot.NewLootField(defaultLootSpawns())` to
`loot.NewLootField(gamemap.LootSpawns())`, delete the `defaultLootSpawns`
function entirely, and add the import
`"github.com/NeilP211/exfil/server/internal/gamemap"`. The `fixedp` import in
`hub.go` is still needed by `SeedLootForTest`, so keep it.

- [ ] **Step 6: Run the suite to verify nothing regressed**

Run: `cd server && go test -race ./...`
Expected: PASS — all packages.

- [ ] **Step 7: Run the full suite and commit**

Run: `cargo test --workspace`, `cargo clippy --workspace -- -D warnings`,
`cd server && go vet ./...` — clean.

```bash
git add server/internal/gamemap/ server/internal/hub/hub.go
git commit -m "Add extraction zones and loot-spawn map metadata"
git push origin main
```

---

## Milestone check (end of Plan 3)

Run and confirm all pass:
- `cargo test --workspace`, `cargo clippy --workspace -- -D warnings`
- `cd server && go vet ./... && go test -race ./...`
- The simulation conformance test (`TestGoSimMatchesRustTrace`) passes against
  the regenerated v2 corpus — Go and Rust agree on wall collision.

Then `git push origin main`.

The result: server-authoritative loot with validated pickup and per-match
inventories, and a designed map with real wall collision (cross-language
deterministic), timed extraction zones, and loot-spawn zones. Plan 4 (match
lifecycle, Postgres persistence, matchmaker + Redis) builds on this.

## Self-review notes

- **Spec coverage (Phases 11-12):** loot system — item types, ground loot with
  proximity-validated pickup, per-match inventory, protocol, server wiring
  (11.1-11.6); one designed map — walls with cross-language deterministic
  collision (12.1-12.4), extraction zones with timed availability and
  loot-spawn zones (12.5).
- **Cross-language determinism:** Phase 12 changes the simulation, so it bumps
  the contract to `SIM_VERSION = 2`, mirrors the wall list and collision in
  both Rust and Go, and regenerates the conformance corpus (12.4) — the
  Go-vs-Rust hash test then re-proves agreement. Loot (Phase 11) is server-only
  and never touches the simulation.
- **Concurrency:** all new `Hub` loot methods take `h.mu`; `TryPickup` calls
  `h.loop.World()` (the loop's own mutex) under `h.mu`, the same hub-then-loop
  lock order as `Join`/`Leave`, so there is no deadlock. The suite runs under
  `-race`.
- **Type consistency:** `ItemType`, `loot.Spawn`/`loot.Item`, `LootField`,
  `Inventory`, the `Pickup`/`LootState`/`InventoryState` messages,
  `Wall`/`PointInWall`, and `gamemap.ExtractionZone` are used consistently.
  `defaultLootSpawns` (Task 11.6) is deliberately a temporary placeholder that
  Task 12.5 replaces with `gamemap.LootSpawns()`.
