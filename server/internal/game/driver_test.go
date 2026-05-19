package game

import (
	"context"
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

func TestDriverRunStopsOnContextCancel(t *testing.T) {
	loop := NewLoop()
	loop.AddPlayer(0)
	d := NewDriver(loop)
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	done := make(chan DriverStats, 1)
	go func() { done <- d.Run(ctx) }()
	select {
	case stats := <-done:
		if stats.Ticks < 8 || stats.Ticks > 20 {
			t.Fatalf("want ~13 ticks in 200ms got %d", stats.Ticks)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not stop after context cancellation")
	}
}
