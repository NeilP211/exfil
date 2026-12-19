package hub

import (
	"testing"

	"github.com/NeilP211/exfil/server/internal/game"
	"github.com/NeilP211/exfil/server/internal/loot"
	"github.com/NeilP211/exfil/server/internal/protocol"
	"github.com/NeilP211/exfil/server/internal/sim"
)

func TestJoinAssignsSlotAndSpawns(t *testing.T) {
	h := NewHub(game.NewLoop())
	c, err := h.Join()
	if err != nil {
		t.Fatalf("join: %v", err)
	}
	if c.Slot < 0 || c.Slot >= sim.MaxPlayers {
		t.Fatalf("bad slot %d", c.Slot)
	}
	w := h.Loop().World()
	if !w.Players[c.Slot].Occupied {
		t.Fatal("join did not spawn the player")
	}
}

func TestLeaveFreesSlot(t *testing.T) {
	h := NewHub(game.NewLoop())
	c, _ := h.Join()
	h.Leave(c)
	w := h.Loop().World()
	if w.Players[c.Slot].Occupied {
		t.Fatal("leave did not despawn the player")
	}
}

func TestSnapshotForExcludesDistantPlayers(t *testing.T) {
	h := NewHub(game.NewLoop())
	a, _ := h.Join() // slot 0
	b, _ := h.Join() // slot 1
	_ = b

	h.Loop().SetPosForTest(a.Slot, 5, 5)
	h.Loop().SetPosForTest(b.Slot, 95, 95)

	snap := h.SnapshotFor(a)
	for _, p := range snap.Players {
		if int(p.Slot) == b.Slot {
			t.Fatal("distant player should be filtered out of the snapshot")
		}
	}
}

func TestHubResolveShotAppliesDamage(t *testing.T) {
	h := NewHub(game.NewLoop())
	a, _ := h.Join()
	b, _ := h.Join()
	h.Loop().SetPosForTest(a.Slot, 10, 10)
	h.Loop().SetPosForTest(b.Slot, 20, 10)
	h.Loop().Tick()

	hit, ok := h.ResolveShot(a, protocol.Shoot{
		ViewTick: h.Loop().World().Tick, AimX: 65536, AimY: 0,
	})
	if !ok {
		t.Fatal("expected the lined-up shot to hit")
	}
	if hit.Target != uint8(b.Slot) || hit.TargetHealth != 75 {
		t.Fatalf("unexpected hit result: %+v", hit)
	}
}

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

// A downed player must not loot: movement and shooting already stop at zero
// health, and the client still sends E/F pickups during the death overlay.
func TestHubPickupFailsWhenDowned(t *testing.T) {
	h := NewHub(game.NewLoop())
	c, _ := h.Join()
	h.Loop().SetPosForTest(c.Slot, 10, 10)
	id := h.SeedLootForTest(loot.Ammo, 10, 10)
	h.Loop().SetHealthForTest(c.Slot, 0)
	if _, ok := h.TryPickup(c, id); ok {
		t.Fatal("a downed player must not be able to pick up loot")
	}
	if len(h.LootItems()) != 1 {
		t.Fatal("the item should still be on the ground")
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

func TestSnapshotForListsOccupiedPlayers(t *testing.T) {
	h := NewHub(game.NewLoop())
	c, _ := h.Join()
	h.SubmitInput(c, protocol.Input{Seq: 9, MoveX: 1})
	h.Loop().Tick()
	snap := h.SnapshotFor(c)
	if snap.AckSeq != 9 {
		t.Fatalf("want ack 9 got %d", snap.AckSeq)
	}
	if len(snap.Players) != 1 || snap.Players[0].Slot != uint8(c.Slot) {
		t.Fatalf("snapshot players wrong: %+v", snap.Players)
	}
}
