package delta

import (
	"testing"

	"github.com/NeilP211/exfil/server/internal/protocol"
	"github.com/NeilP211/exfil/server/internal/sim"
)

func TestEncoderBoundsUnackedMemory(t *testing.T) {
	// A client that never acks must not grow the encoder's memory without
	// bound: the retained-worlds map stays capped at maxSentWindow.
	e := NewEncoder()
	for tk := uint32(1); tk <= maxSentWindow*4; tk++ {
		w := sim.NewWorld()
		w.Spawn(0)
		w.Tick = tk
		e.Encode(&w, 0) // never call Ack
	}
	if uint32(len(e.sent)) > maxSentWindow {
		t.Fatalf("sent map grew to %d, exceeding cap %d", len(e.sent), maxSentWindow)
	}
}

func TestEncoderFirstSnapshotUsesEmptyBaseline(t *testing.T) {
	e := NewEncoder()
	w := sim.NewWorld()
	w.Spawn(0)
	w.Tick = 1

	d := e.Encode(&w, 3)
	if d.BaselineTick != 0xFFFFFFFF {
		t.Fatalf("first snapshot must use the empty baseline, got %d", d.BaselineTick)
	}
	if len(d.Changed) != 1 {
		t.Fatalf("want player 0 in first snapshot, got %+v", d.Changed)
	}
	if d.AckSeq != 3 {
		t.Fatalf("want ackSeq 3, got %d", d.AckSeq)
	}
}

func TestEncoderUsesAckedBaseline(t *testing.T) {
	e := NewEncoder()
	w1 := sim.NewWorld()
	w1.Spawn(0)
	w1.Tick = 1
	e.Encode(&w1, 0)

	e.Ack(1)

	w2 := w1
	w2.Tick = 2
	w2.Players[0].PosX += 500
	d := e.Encode(&w2, 0)
	if d.BaselineTick != 1 {
		t.Fatalf("want baseline tick 1, got %d", d.BaselineTick)
	}
	if len(d.Changed) != 1 || d.Changed[0].Slot != 0 {
		t.Fatalf("want only player 0 changed, got %+v", d.Changed)
	}
}

func TestEncoderDeltaIsSmallerThanFull(t *testing.T) {
	e := NewEncoder()
	w := sim.NewWorld()
	for s := 0; s < sim.MaxPlayers; s++ {
		w.Spawn(s)
	}
	w.Tick = 1
	e.Encode(&w, 0)
	e.Ack(1)

	w.Tick = 2
	w.Players[0].PosX += 100
	d := e.Encode(&w, 0)
	deltaBytes := len(protocol.EncodeDeltaSnapshot(d))
	fullBytes := len(protocol.EncodeSnapshot(protocol.Snapshot{
		Tick: w.Tick, Players: make([]protocol.SnapPlayer, sim.MaxPlayers),
	}))
	if deltaBytes >= fullBytes {
		t.Fatalf("delta (%d B) should be smaller than full (%d B)", deltaBytes, fullBytes)
	}
}
