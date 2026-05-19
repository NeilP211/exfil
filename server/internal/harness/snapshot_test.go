package harness

import (
	"context"
	"testing"
	"time"
)

func TestSnapshotSizesStayUnderOneKB(t *testing.T) {
	url, _ := newServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	res, err := MeasureSnapshotSizes(ctx, url, 6, 3*time.Second)
	if err != nil {
		t.Fatalf("measure: %v", err)
	}
	if res.Samples < 10 {
		t.Fatalf("expected many snapshot samples, got %d", res.Samples)
	}
	if res.P95 >= 1024 {
		t.Fatalf("P95 delta snapshot must be under 1KB, got %d bytes", res.P95)
	}
	t.Logf("snapshot bytes: P50=%d P95=%d max=%d over %d samples",
		res.P50, res.P95, res.Max, res.Samples)
}
