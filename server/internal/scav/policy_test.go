package scav

import (
	"math"
	"testing"
)

// The RL-driven scav should close distance on a player over time (hunt), not
// loiter or flee. Same room band with doorways at y~100, so a clear-ish path.
func TestRLScavHuntsPlayer(t *testing.T) {
	if rlPolicy == nil {
		t.Skip("policy not loaded")
	}
	fld := NewField([]Spawn{{PosX: f(50), PosY: f(100)}}, 1)
	player := []PlayerPos{{Slot: 0, X: f(150), Y: f(100), Alive: true}}
	dist := func() float64 {
		s := fld.Alive()[0]
		dx := float64(s.PosX.ToInt() - 150)
		dy := float64(s.PosY.ToInt() - 100)
		return math.Hypot(dx, dy)
	}
	start := dist()
	for i := 0; i < 1500; i++ {
		fld.Update(player)
	}
	end := dist()
	if end >= start*0.5 {
		t.Fatalf("RL scav did not hunt: start=%.0f end=%.0f (expected to close at least half)", start, end)
	}
}

func TestRLPolicyLoadsAndActs(t *testing.T) {
	if rlPolicy == nil {
		t.Fatal("embedded policy.json failed to load")
	}
	if rlPolicy.ObsDim != 25 || rlPolicy.NActions != 18 {
		t.Fatalf("unexpected policy shape: obs=%d actions=%d", rlPolicy.ObsDim, rlPolicy.NActions)
	}
	obs := make([]float64, rlPolicy.ObsDim)
	a := rlPolicy.action(obs)
	if a < 0 || a >= rlPolicy.NActions {
		t.Fatalf("action out of range: %d", a)
	}
	mx, my, _ := decodeAction(a)
	if mx < -1 || mx > 1 || my < -1 || my > 1 {
		t.Fatalf("decoded move out of range: (%d,%d)", mx, my)
	}
}

// The fix: an RL scav must not lock onto a player it has never seen (no
// tracking through walls). Scav in the centre room, player in the north room
// behind the y[63,68] wall, so there is no line of sight.
func TestRLScavNeedsLoSToSpot(t *testing.T) {
	if rlPolicy == nil {
		t.Skip("policy not loaded")
	}
	fld := NewField([]Spawn{{PosX: f(80), PosY: f(75)}}, 1)
	player := []PlayerPos{{Slot: 0, X: f(95), Y: f(40), Alive: true}}
	if lineOfSight(f(80), f(75), f(95), f(40)) {
		t.Skip("test setup expects no line of sight")
	}
	for i := 0; i < 40; i++ {
		fld.Update(player)
	}
	if fld.scavs[0].targetSlot != -1 {
		t.Fatal("scav locked onto a player it never had line of sight to (wallhack)")
	}
}

func TestObserveShape(t *testing.T) {
	fld := NewField([]Spawn{{PosX: f(100), PosY: f(100)}}, 1)
	s := &fld.scavs[0]
	target := PlayerPos{Slot: 0, X: f(120), Y: f(100), Alive: true}
	obs := fld.observe(s, target, true)
	if len(obs) != 25 {
		t.Fatalf("observation should be 25-d, got %d", len(obs))
	}
	// The full RL path should produce a valid action from a real observation.
	a := rlPolicy.action(obs)
	if a < 0 || a >= 18 {
		t.Fatalf("action out of range: %d", a)
	}
}
