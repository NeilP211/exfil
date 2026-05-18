package game

import (
	"testing"
	"time"
)

func TestDriverRunsForDurationWithoutDropping(t *testing.T) {
	loop := NewLoop()
	loop.AddPlayer(0)
	d := NewDriver(loop)
	// Run ~0.5s of wall-clock; expect ~32 ticks, zero drops.
	stats := d.RunFor(500 * time.Millisecond)
	if stats.Drops != 0 {
		t.Fatalf("want 0 dropped ticks got %d", stats.Drops)
	}
	if stats.Ticks < 28 || stats.Ticks > 36 {
		t.Fatalf("want ~32 ticks got %d", stats.Ticks)
	}
}
