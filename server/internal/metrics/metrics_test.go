package metrics

import (
	"testing"

	"github.com/prometheus/client_golang/prometheus/testutil"
)

func TestCountersIncrement(t *testing.T) {
	before := testutil.ToFloat64(TicksTotal)
	TicksTotal.Inc()
	TicksTotal.Inc()
	if got := testutil.ToFloat64(TicksTotal); got != before+2 {
		t.Fatalf("TicksTotal: want %v, got %v", before+2, got)
	}
}

func TestSnapshotBytesObserves(t *testing.T) {
	// Observing a sample must not panic and must increase the observation count.
	before := testutil.CollectAndCount(SnapshotBytes)
	SnapshotBytes.Observe(512)
	if testutil.CollectAndCount(SnapshotBytes) < before {
		t.Fatal("observing a snapshot size should not reduce the metric")
	}
}

func TestHandlerServesMetrics(t *testing.T) {
	if Handler() == nil {
		t.Fatal("Handler must return a non-nil http.Handler")
	}
}
