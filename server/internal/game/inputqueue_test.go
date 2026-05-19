package game

import (
	"testing"

	"github.com/NeilP211/exfil/server/internal/sim"
)

func TestQueueReturnsLatestThenHolds(t *testing.T) {
	q := NewInputQueue()
	q.Push(5, sim.PlayerInput{MoveX: 1})
	q.Push(6, sim.PlayerInput{MoveX: -1})

	got := q.TakeForTick()
	if got.MoveX != -1 {
		t.Fatalf("want latest input MoveX=-1 got %d", got.MoveX)
	}
	// With nothing new, the queue repeats the last applied input.
	held := q.TakeForTick()
	if held.MoveX != -1 {
		t.Fatalf("want held MoveX=-1 got %d", held.MoveX)
	}
}

func TestQueueDropsStaleSequenceNumbers(t *testing.T) {
	q := NewInputQueue()
	q.Push(10, sim.PlayerInput{MoveX: 1})
	q.Push(3, sim.PlayerInput{MoveX: -1}) // stale, ignored
	if q.TakeForTick().MoveX != 1 {
		t.Fatal("stale input was not dropped")
	}
}

func TestQueueAcceptsSequenceWrapAround(t *testing.T) {
	q := NewInputQueue()
	q.Push(0xFFFFFFFF, sim.PlayerInput{MoveX: 1})
	q.Push(0, sim.PlayerInput{MoveX: -1}) // wraps forward — must be accepted
	if q.TakeForTick().MoveX != -1 {
		t.Fatal("input after sequence wrap-around was wrongly dropped")
	}
}
