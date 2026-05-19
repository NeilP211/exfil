package interest

import (
	"testing"

	"github.com/NeilP211/exfil/server/internal/fixedp"
	"github.com/NeilP211/exfil/server/internal/sim"
)

func TestViewerAlwaysVisibleToItself(t *testing.T) {
	w := sim.NewWorld()
	w.Spawn(0)
	vis := Visible(&w, 0)
	if !vis[0] {
		t.Fatal("viewer must always see itself")
	}
}

func TestNearbyPlayerIsVisible(t *testing.T) {
	w := sim.NewWorld()
	w.Spawn(0)
	w.Spawn(1)
	w.Players[0].PosX = fixedp.FromInt(50)
	w.Players[0].PosY = fixedp.FromInt(50)
	w.Players[1].PosX = fixedp.FromInt(52)
	w.Players[1].PosY = fixedp.FromInt(50)
	if !Visible(&w, 0)[1] {
		t.Fatal("a player 2 units away should be visible")
	}
}

func TestDistantPlayerIsHidden(t *testing.T) {
	w := sim.NewWorld()
	w.Spawn(0)
	w.Spawn(1)
	w.Players[0].PosX = fixedp.FromInt(5)
	w.Players[0].PosY = fixedp.FromInt(5)
	w.Players[1].PosX = fixedp.FromInt(95)
	w.Players[1].PosY = fixedp.FromInt(95)
	if Visible(&w, 0)[1] {
		t.Fatal("a player across the map should be hidden")
	}
}
