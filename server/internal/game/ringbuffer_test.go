package game

import (
	"testing"

	"github.com/NeilP211/exfil/server/internal/sim"
)

func TestRingBufferReturnsRecentWorld(t *testing.T) {
	rb := NewWorldRing()
	for tk := uint32(1); tk <= 10; tk++ {
		w := sim.NewWorld()
		w.Tick = tk
		rb.Push(w)
	}
	w, ok := rb.At(7)
	if !ok || w.Tick != 7 {
		t.Fatalf("want world at tick 7, got tick=%d ok=%v", w.Tick, ok)
	}
}

func TestRingBufferEvictsOldWorlds(t *testing.T) {
	rb := NewWorldRing()
	for tk := uint32(1); tk <= RingCapacity+20; tk++ {
		w := sim.NewWorld()
		w.Tick = tk
		rb.Push(w)
	}
	if _, ok := rb.At(1); ok {
		t.Fatal("tick 1 should have been evicted")
	}
	if _, ok := rb.At(RingCapacity + 20); !ok {
		t.Fatal("the newest tick must still be present")
	}
}

func TestRingBufferClampsToOldestAvailable(t *testing.T) {
	rb := NewWorldRing()
	for tk := uint32(50); tk <= 60; tk++ {
		w := sim.NewWorld()
		w.Tick = tk
		rb.Push(w)
	}
	w := rb.AtOrOldest(1)
	if w.Tick != 50 {
		t.Fatalf("want clamp to oldest tick 50, got %d", w.Tick)
	}
}
