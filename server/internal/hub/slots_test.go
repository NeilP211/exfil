package hub

import (
	"testing"

	"github.com/NeilP211/exfil/server/internal/sim"
)

func TestAcquireGivesDistinctSlots(t *testing.T) {
	a := NewSlots()
	seen := map[int]bool{}
	for i := 0; i < sim.MaxPlayers; i++ {
		s, ok := a.Acquire()
		if !ok || seen[s] {
			t.Fatalf("acquire %d: slot=%d ok=%v", i, s, ok)
		}
		seen[s] = true
	}
	if _, ok := a.Acquire(); ok {
		t.Fatal("acquire past capacity should fail")
	}
}

func TestReleaseMakesSlotReusable(t *testing.T) {
	a := NewSlots()
	for i := 0; i < sim.MaxPlayers; i++ {
		a.Acquire()
	}
	a.Release(3)
	s, ok := a.Acquire()
	if !ok || s != 3 {
		t.Fatalf("want reused slot 3 got %d ok=%v", s, ok)
	}
}
