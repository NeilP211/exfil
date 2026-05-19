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

// InventoryCapacity is the per-match inventory slot count.
const InventoryCapacity = 12
