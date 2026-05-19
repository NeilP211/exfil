package harness

import (
	"context"
	"testing"
	"time"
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
