package game

import (
	"context"
	"time"

	"github.com/NeilP211/exfil/server/internal/metrics"
)

// TickInterval is the wall-clock duration of one 64Hz tick.
const TickInterval = time.Second / TickHz

// DriverStats summarises a driver run.
type DriverStats struct {
	Ticks int
	Drops int // ticks that ran late by more than one full interval
}

// Driver advances a Loop in real time at TickHz using a fixed accumulator.
type Driver struct{ loop *Loop }

func NewDriver(loop *Loop) *Driver { return &Driver{loop: loop} }

// Run advances the loop at TickHz until ctx is cancelled.
func (dr *Driver) Run(ctx context.Context) DriverStats {
	var stats DriverStats
	next := time.Now().Add(TickInterval)
	for ctx.Err() == nil {
		now := time.Now()
		if now.Before(next) {
			select {
			case <-ctx.Done():
				return stats
			case <-time.After(next.Sub(now)):
			}
			now = time.Now()
		}
		dr.loop.Tick()
		stats.Ticks++
		metrics.TicksTotal.Inc()
		if now.Sub(next) > TickInterval {
			stats.Drops++
			metrics.TickDropsTotal.Inc()
			next = now.Add(TickInterval)
		} else {
			next = next.Add(TickInterval)
		}
	}
	return stats
}

// RunFor advances the loop for approximately d of wall-clock time.
func (dr *Driver) RunFor(d time.Duration) DriverStats {
	var stats DriverStats
	start := time.Now()
	next := start.Add(TickInterval)
	for time.Since(start) < d {
		now := time.Now()
		if now.Before(next) {
			time.Sleep(next.Sub(now))
			now = time.Now()
		}
		dr.loop.Tick()
		stats.Ticks++
		metrics.TicksTotal.Inc()
		// If we fell a full interval behind, count a drop and resync.
		if now.Sub(next) > TickInterval {
			stats.Drops++
			metrics.TickDropsTotal.Inc()
			next = now.Add(TickInterval)
		} else {
			next = next.Add(TickInterval)
		}
	}
	return stats
}
