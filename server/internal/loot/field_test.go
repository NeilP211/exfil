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
