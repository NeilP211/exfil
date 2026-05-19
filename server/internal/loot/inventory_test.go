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
