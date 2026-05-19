package harness

import (
	"context"
	"testing"
	"time"
)

func TestPeekersAdvantageGrowsWithLatencyAndInterp(t *testing.T) {
	url, _ := newServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	// Measure the effective one-way latency, then report the peeker's-
	// advantage window across a sweep of interpolation-buffer depths.
	sweep, err := MeasurePeekersAdvantage(ctx, url, 100*time.Millisecond, []int{0, 2, 4, 6, 8})
	if err != nil {
		t.Fatalf("measure: %v", err)
	}
	if len(sweep) != 5 {
		t.Fatalf("expected 5 sweep points, got %d", len(sweep))
	}
	// The window must be positive and must grow as the interpolation buffer
	// deepens — that monotonic relationship is the headline result.
	for i, pt := range sweep {
		if pt.WindowMs <= 0 {
			t.Fatalf("interp=%d: window must be positive, got %.2f", pt.InterpTicks, pt.WindowMs)
		}
		if i > 0 && pt.WindowMs <= sweep[i-1].WindowMs {
			t.Fatalf("window must grow with interp depth: %v", sweep)
		}
		t.Logf("interp=%d ticks -> peeker's-advantage window %.1f ms", pt.InterpTicks, pt.WindowMs)
	}
}
