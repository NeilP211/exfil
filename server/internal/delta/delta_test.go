package delta

import (
	"testing"

	"github.com/NeilP211/exfil/server/internal/sim"
)

const noBaseline = 0xFFFFFFFF

func TestDiffApplyRoundTrip(t *testing.T) {
	base := sim.NewWorld()
	base.Spawn(0)
	base.Spawn(1)

	cur := base
	cur.Tick = base.Tick + 1
	cur.Players[0].PosX += 500
	cur.Players[1] = sim.PlayerState{}
	cur.Spawn(2)

	d := Diff(&base, &cur, base.Tick)
	got := Apply(&base, d)
	if got != cur {
		t.Fatalf("round-trip mismatch:\n got %+v\nwant %+v", got, cur)
	}
}

func TestDiffOmitsUnchangedPlayers(t *testing.T) {
	base := sim.NewWorld()
	base.Spawn(0)
	base.Spawn(1)
	cur := base
	cur.Tick++
	cur.Players[0].PosX += 100

	d := Diff(&base, &cur, base.Tick)
	if len(d.Changed) != 1 || d.Changed[0].Slot != 0 {
		t.Fatalf("want only player 0 changed, got %+v", d.Changed)
	}
	if len(d.Removed) != 0 {
		t.Fatalf("want no removals, got %+v", d.Removed)
	}
}

func TestApplyAgainstEmptyBaselineIsFullSnapshot(t *testing.T) {
	empty := sim.NewWorld()
	cur := sim.NewWorld()
	cur.Spawn(4)
	cur.Tick = 7

	d := Diff(&empty, &cur, noBaseline)
	got := Apply(&empty, d)
	if got != cur {
		t.Fatalf("full-snapshot delta mismatch: got %+v want %+v", got, cur)
	}
}

