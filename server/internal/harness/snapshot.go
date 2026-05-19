package harness

import (
	"context"
	"sort"
	"time"

	"github.com/NeilP211/exfil/server/internal/protocol"
)

// SnapshotSizeResult summarises measured delta-snapshot sizes.
type SnapshotSizeResult struct {
	Samples int
	P50     int
	P95     int
	Max     int
}

// MeasureSnapshotSizes connects `numBots` bots, has them move for `duration`,
// and reports the size distribution of the delta snapshots they receive.
func MeasureSnapshotSizes(ctx context.Context, url string, numBots int, duration time.Duration) (SnapshotSizeResult, error) {
	bots := make([]*Bot, 0, numBots)
	for i := 0; i < numBots; i++ {
		b, err := Connect(ctx, url, 0)
		if err != nil {
			return SnapshotSizeResult{}, err
		}
		defer b.Close()
		bots = append(bots, b)
	}

	// Each bot wanders so snapshots carry real change.
	deadline := time.Now().Add(duration)
	seq := uint32(0)
	for time.Now().Before(deadline) {
		seq++
		for i, b := range bots {
			mx := int8((int(seq)+i)%3 - 1)
			my := int8((int(seq)+i*2)%3 - 1)
			_ = b.SendInput(ctx, protocol.Input{Seq: seq, MoveX: mx, MoveY: my})
		}
		select {
		case <-ctx.Done():
			return SnapshotSizeResult{}, ctx.Err()
		case <-time.After(15 * time.Millisecond):
		}
	}

	var sizes []int
	for _, b := range bots {
		for _, s := range b.Snapshots() {
			sizes = append(sizes, s.Bytes)
		}
	}
	sort.Ints(sizes)
	return SnapshotSizeResult{
		Samples: len(sizes),
		P50:     percentile(sizes, 50),
		P95:     percentile(sizes, 95),
		Max:     maxInt(sizes),
	}, nil
}

// percentile returns the p-th percentile of a sorted slice (0 if empty).
func percentile(sorted []int, p int) int {
	if len(sorted) == 0 {
		return 0
	}
	idx := p * (len(sorted) - 1) / 100
	return sorted[idx]
}

func maxInt(s []int) int {
	m := 0
	for _, v := range s {
		if v > m {
			m = v
		}
	}
	return m
}
