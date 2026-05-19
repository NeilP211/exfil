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
