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
