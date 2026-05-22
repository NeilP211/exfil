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
