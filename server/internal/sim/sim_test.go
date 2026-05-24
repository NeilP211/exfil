package sim

import (
	"testing"

	"github.com/NeilP211/exfil/server/internal/fixedp"
)

func idle() [MaxPlayers]PlayerInput { return [MaxPlayers]PlayerInput{} }

func TestStepIncrementsTick(t *testing.T) {
	w := NewWorld()
	in := idle()
	Step(&w, &in)
	if w.Tick != 1 {
		t.Fatalf("tick: want 1 got %d", w.Tick)
	}
}

func TestMovingRightIncreasesX(t *testing.T) {
	w := NewWorld()
	w.Spawn(0)
	start := w.Players[0].PosX
	in := idle()
	in[0].MoveX = 1
	Step(&w, &in)
	if w.Players[0].PosX <= start {
		t.Fatal("player did not move right")
	}
}

func TestDeadPlayerDoesNotMove(t *testing.T) {
	w := NewWorld()
	w.Spawn(0)
	w.Players[0].Health = 0
	start := w.Players[0].PosX
	in := idle()
	in[0].MoveX = 1
	for i := 0; i < 16; i++ {
		Step(&w, &in)
	}
	if w.Players[0].PosX != start {
		t.Fatal("a downed player must not move")
	}
}

func TestMovementClampedToArena(t *testing.T) {
	w := NewWorld()
	w.Spawn(0)
	w.Players[0].PosX = fixedp.FromInt(199)
	in := idle()
	in[0].MoveX = 1
	for i := 0; i < 600; i++ {
		Step(&w, &in)
	}
	if w.Players[0].PosX > fixedp.FromInt(200) {
		t.Fatal("position not clamped")
	}
}
