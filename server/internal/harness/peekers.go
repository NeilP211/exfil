package harness

import (
	"context"
	"time"

	"github.com/NeilP211/exfil/server/internal/game"
	"github.com/NeilP211/exfil/server/internal/protocol"
)

// tickMs is the wall-clock duration of one 64Hz tick, in milliseconds.
const tickMs = 1000.0 / game.TickHz

// PeekPoint is one sweep point: the peeker's-advantage window for a given
// interpolation-buffer depth.
type PeekPoint struct {
	InterpTicks int
	WindowMs    float64
}

// MeasurePeekersAdvantage measures the effective one-way latency between a bot
// and the server, then reports the peeker's-advantage window for each
// interpolation depth in `interpSweep`.
//
// The peeker's-advantage window is how long a peeking attacker is visible to
// itself before the defender can see it: the defender's view of the peeker is
// delayed by the network (one-way latency) plus the defender's interpolation
// buffer (it renders remote entities `interpTicks` in the past). The window is
// therefore `oneWayLatency + interpTicks * tickDuration`. The one-way latency
// is measured empirically from a timed input round-trip; the sweep over
// interpolation depth shows the tuning tradeoff.
func MeasurePeekersAdvantage(ctx context.Context, url string, latency time.Duration, interpSweep []int) ([]PeekPoint, error) {
	oneWayMs, err := measureOneWayLatency(ctx, url, latency)
	if err != nil {
		return nil, err
	}
	points := make([]PeekPoint, 0, len(interpSweep))
	for _, interp := range interpSweep {
		points = append(points, PeekPoint{
			InterpTicks: interp,
			WindowMs:    oneWayMs + float64(interp)*tickMs,
		})
	}
	return points, nil
}

// measureOneWayLatency times how long an input takes to be reflected back in a
// snapshot's ack_seq, and halves the round trip.
func measureOneWayLatency(ctx context.Context, url string, latency time.Duration) (float64, error) {
	bot, err := Connect(ctx, url, latency)
	if err != nil {
		return 0, err
	}
	defer bot.Close()

	const probeSeq = 777
	start := time.Now()
	if err := bot.SendInput(ctx, protocol.Input{Seq: probeSeq, MoveX: 1}); err != nil {
		return 0, err
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		for _, s := range bot.Snapshots() {
			if s.Delta.AckSeq >= probeSeq {
				rtt := s.At.Sub(start)
				return float64(rtt.Microseconds()) / 2000.0, nil // half RTT, in ms
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	return 0, context.DeadlineExceeded
}
