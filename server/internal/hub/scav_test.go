package hub

import (
	"testing"

	"github.com/NeilP211/exfil/server/internal/game"
	"github.com/NeilP211/exfil/server/internal/protocol"
	"github.com/NeilP211/exfil/server/internal/scav"
)

func TestHubTickScavsDamagesAdjacentPlayer(t *testing.T) {
	h := NewHub(game.NewLoop())
	c, _ := h.Join()
	h.spawnGrace[c.Slot] = 0 // skip spawn protection: this test is about melee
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

// A freshly-joined player gets a few seconds of spawn protection: even an
// adjacent scav that would otherwise melee instantly cannot touch them yet.
func TestHubSpawnProtection(t *testing.T) {
	h := NewHub(game.NewLoop())
	c, _ := h.Join()
	h.Loop().SetPosForTest(c.Slot, 50, 50)
	h.SeedScavForTest(51, 50) // adjacent scav
	startHealth := h.Loop().World().Players[c.Slot].Health
	for i := 0; i < spawnGraceTicks; i++ {
		h.TickScavs()
	}
	if h.Loop().World().Players[c.Slot].Health < startHealth {
		t.Fatal("spawn protection should keep a just-joined player safe from scavs")
	}
}

func TestHubScavListReflectsField(t *testing.T) {
	h := NewHub(game.NewLoop())
	h.SeedScavForTest(30, 30)
	if len(h.ScavList()) != 1 {
		t.Fatalf("want 1 scav, got %d", len(h.ScavList()))
	}
}

// A downed player must not damage scavs: the player-vs-player resolver already
// ignores dead shooters, and the scav path has to apply the same rule.
func TestHubDeadPlayerCannotShootScavs(t *testing.T) {
	shoot := func(health int32) int32 {
		h := NewHub(game.NewLoop())
		c, _ := h.Join()
		h.Loop().SetPosForTest(c.Slot, 100, 100)
		h.Loop().SetHealthForTest(c.Slot, health)
		h.SeedScavForTest(110, 100) // lined up along +x with a clear line
		h.ResolveScavShot(c.Slot, protocol.Shoot{AimX: 65536})
		return h.ScavList()[0].Health
	}
	if shoot(100) >= scav.ScavMaxHealth {
		t.Fatal("test setup: a live player's lined-up shot should damage the scav")
	}
	if got := shoot(0); got != scav.ScavMaxHealth {
		t.Fatalf("a downed player damaged a scav (scav health %d)", got)
	}
}
