package game

import (
	"testing"

	"github.com/NeilP211/exfil/server/internal/sim"
)

func TestLoopAdvancesExactlyNTicks(t *testing.T) {
	loop := NewLoop()
	loop.AddPlayer(0)
	for i := 0; i < 128; i++ {
		loop.Tick()
	}
	if loop.World().Tick != 128 {
		t.Fatalf("want tick 128 got %d", loop.World().Tick)
	}
}

func TestLoopAppliesQueuedInput(t *testing.T) {
	loop := NewLoop()
	loop.AddPlayer(0)
	start := loop.World().Players[0].PosX
	loop.SubmitInput(0, 1, sim.PlayerInput{MoveX: 1})
	loop.Tick()
	if loop.World().Players[0].PosX <= start {
		t.Fatal("queued input was not applied")
	}
}

func TestLoopRecordsWorldsForRewind(t *testing.T) {
	loop := NewLoop()
	loop.AddPlayer(0)
	for i := 0; i < 20; i++ {
		loop.SubmitInput(0, uint32(i+1), sim.PlayerInput{MoveX: 1})
		loop.Tick()
	}
	past := loop.RewindTo(5)
	now := loop.World()
	if past.Players[0].PosX >= now.Players[0].PosX {
		t.Fatal("rewound world should show the player further back")
	}
	if past.Tick != 5 {
		t.Fatalf("want rewound tick 5, got %d", past.Tick)
	}
}

func TestLoopReplayIsDeterministic(t *testing.T) {
	run := func() uint64 {
		loop := NewLoop()
		for s := 0; s < sim.MaxPlayers; s++ {
			loop.AddPlayer(s)
		}
		for tk := uint32(1); tk <= 500; tk++ {
			for s := 0; s < sim.MaxPlayers; s++ {
				loop.SubmitInput(s, tk, sim.PlayerInput{
					MoveX: int8((int(tk)+s)%3 - 1),
					MoveY: int8((int(tk)+s*2)%3 - 1),
				})
			}
			loop.Tick()
		}
		w := loop.World()
		return sim.HashWorld(&w)
	}
	first := run()
	for i := 0; i < 10; i++ {
		if run() != first {
			t.Fatalf("run %d diverged", i)
		}
	}
}

func TestLoopDamagePlayer(t *testing.T) {
	loop := NewLoop()
	loop.AddPlayer(0)
	loop.DamagePlayer(0, 30)
	if loop.World().Players[0].Health != 70 {
		t.Fatalf("want 70 hp, got %d", loop.World().Players[0].Health)
	}
	loop.DamagePlayer(0, 1000)
	if loop.World().Players[0].Health != 0 {
		t.Fatal("health must clamp at 0")
	}
}
