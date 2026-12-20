package harness

import (
	"context"
	"time"

	"github.com/NeilP211/exfil/server/internal/fixedp"
	"github.com/NeilP211/exfil/server/internal/game"
	"github.com/NeilP211/exfil/server/internal/hit"
	"github.com/NeilP211/exfil/server/internal/hub"
	"github.com/NeilP211/exfil/server/internal/protocol"
)

// HitRegResult summarises hit-registration accuracy.
type HitRegResult struct {
	Shots    int
	Accuracy float64 // fraction of shots where the server agreed with ground truth
}

// MeasureHitReg connects a shooter and a target bot, fires `shots` shots with
// varied aim, and compares each server hit decision against the geometric
// ground truth (computed independently from the same authoritative world).
// `ping` is the simulated one-way latency: the ViewTick used for each shot is
// lagged by ping/tickDuration to exercise lag-compensated shot validation.
//
// Shot resolution is performed directly via hub.ResolveShot so results are not
// affected by the anticheat rate limiter (which is designed for untrusted
// network clients, not measurement bots).
func MeasureHitReg(ctx context.Context, url string, h *hub.Hub, ping time.Duration, shots int) (HitRegResult, error) {
	// Connect both bots to occupy slots and let the server set up their state.
	shooter, err := Connect(ctx, url, 0)
	if err != nil {
		return HitRegResult{}, err
	}
	defer shooter.Close()
	target, err := Connect(ctx, url, 0)
	if err != nil {
		return HitRegResult{}, err
	}
	defer target.Close()

	// Place the two players: shooter at (10,10), target 10 units down +x.
	h.Loop().SetPosForTest(int(shooter.Slot()), 10, 10)
	h.Loop().SetPosForTest(int(target.Slot()), 20, 10)
	h.Loop().Tick()

	// lagTicks is how many ticks behind the shooter's view is (simulates ping).
	const tickDur = time.Second / 64
	lagTicks := uint32(ping / tickDur)

	agree := 0
	for i := 0; i < shots; i++ {
		// Sweep aim from straight-on to increasingly off-axis.
		aimY := int32(i%9 - 4) // -4..+4 -> mostly hits, edges miss
		currentTick := h.Loop().World().Tick

		// Simulate a lagged view: the shot references a past tick.
		viewTick := currentTick
		if viewTick > lagTicks {
			viewTick -= lagTicks
		}

		truth := groundTruth(h.Loop(), int(shooter.Slot()), int(target.Slot()), viewTick, aimY)

		// Resolve the shot via the authoritative game loop (same path as the
		// server's wsapi handler, sans the anticheat wrapper).
		s := protocol.Shoot{
			Seq: uint32(i + 1), ViewTick: viewTick,
			AimX: 65536, AimY: aimY * 65536,
		}
		_, got := h.Loop().ResolveShot(int(shooter.Slot()), s)
		if got == truth {
			agree++
		}
		// Heal the target so each shot is independent.
		h.Loop().SetHealthForTest(int(target.Slot()), 100)

		if ctx.Err() != nil {
			break
		}
	}
	return HitRegResult{Shots: shots, Accuracy: float64(agree) / float64(shots)}, nil
}

// groundTruth reports whether a shot aimed along (1, aimY) should hit the
// target under the same lag-compensated geometry: the target rewound to the
// view tick, the shot leaving from the shooter's current position.
func groundTruth(loop *game.Loop, shooter, target int, viewTick uint32, aimY int32) bool {
	sp := loop.World().Players[shooter]
	tp := loop.RewindTo(viewTick).Players[target]
	return hit.RayHitsCircle(sp.PosX, sp.PosY,
		fixedp.FromInt(1), fixedp.Fixed(aimY*65536),
		tp.PosX, tp.PosY, hit.PlayerRadius, fixedp.FromInt(60))
}

// waitForHit reports whether a new hit arrived for the shooter within timeout.
func waitForHit(bot *Bot, before int, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if len(bot.Hits()) > before {
			return true
		}
		time.Sleep(5 * time.Millisecond)
	}
	return false
}
