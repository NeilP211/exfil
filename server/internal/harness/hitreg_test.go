package harness

import (
	"context"
	"testing"
	"time"

	"github.com/NeilP211/exfil/server/internal/game"
	"github.com/NeilP211/exfil/server/internal/protocol"
	"github.com/NeilP211/exfil/server/internal/sim"
)

func TestHitRegAccuracyAcrossPings(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	for _, ping := range []time.Duration{50 * time.Millisecond, 100 * time.Millisecond, 150 * time.Millisecond} {
		url, h := newServer(t)
		res, err := MeasureHitReg(ctx, url, h, ping, 200)
		if err != nil {
			t.Fatalf("ping %v: measure: %v", ping, err)
		}
		if res.Shots < 200 {
			t.Fatalf("ping %v: expected 200 shots, got %d", ping, res.Shots)
		}
		// The server uses the same lag-compensated geometry the harness uses
		// for ground truth, so its decisions must agree near-perfectly.
		if res.Accuracy < 0.99 {
			t.Fatalf("ping %v: hit-reg accuracy %.3f below 0.99", ping, res.Accuracy)
		}
		t.Logf("ping %v: hit-reg accuracy %.4f over %d shots", ping, res.Accuracy, res.Shots)
	}
}

// The server rewinds targets to the view tick but fires from the shooter's
// current position, so the ground truth must too: once the shooter has moved
// since the view tick, a rewound shooter position disagrees with the server.
func TestGroundTruthMatchesServerAfterShooterMoves(t *testing.T) {
	loop := game.NewLoop()
	loop.AddPlayer(0)
	loop.AddPlayer(1)
	loop.SetPosForTest(0, 10, 10)
	loop.SetPosForTest(1, 20, 10)
	loop.Tick()
	viewTick := loop.World().Tick
	for i := 0; i < 20; i++ {
		loop.SubmitInput(0, uint32(i+1), sim.PlayerInput{MoveY: 1})
		loop.Tick()
	}
	for aimY := int32(-4); aimY <= 4; aimY++ {
		truth := groundTruth(loop, 0, 1, viewTick, aimY)
		_, got := loop.ResolveShot(0, protocol.Shoot{ViewTick: viewTick, AimX: 65536, AimY: aimY * 65536})
		loop.SetHealthForTest(1, 100)
		if got != truth {
			t.Fatalf("aimY %d: server hit=%v, ground truth=%v", aimY, got, truth)
		}
	}
}
