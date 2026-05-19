package anticheat

import (
	"testing"
	"time"
)

func TestBucketAllowsUpToCapacityImmediately(t *testing.T) {
	t0 := time.Unix(0, 0)
	b := NewBucket(5, 5, t0)
	for i := 0; i < 5; i++ {
		if !b.Allow(t0) {
			t.Fatalf("token %d within capacity should be allowed", i)
		}
	}
	if b.Allow(t0) {
		t.Fatal("the 6th token in the same instant must be denied")
	}
}

func TestBucketRefillsOverTime(t *testing.T) {
	t0 := time.Unix(0, 0)
	b := NewBucket(5, 5, t0) // 5 tokens/sec
	for i := 0; i < 5; i++ {
		b.Allow(t0)
	}
	// After 0.4s, 2 tokens (5/sec * 0.4) have refilled.
	t1 := t0.Add(400 * time.Millisecond)
	if !b.Allow(t1) || !b.Allow(t1) {
		t.Fatal("two refilled tokens should be available after 0.4s")
	}
	if b.Allow(t1) {
		t.Fatal("only two tokens should have refilled")
	}
}

func TestBucketRefillCapsAtCapacity(t *testing.T) {
	t0 := time.Unix(0, 0)
	b := NewBucket(3, 10, t0)
	for i := 0; i < 3; i++ {
		b.Allow(t0)
	}
	// A long wait must not let the bucket exceed its capacity.
	far := t0.Add(1 * time.Hour)
	for i := 0; i < 3; i++ {
		if !b.Allow(far) {
			t.Fatalf("token %d should be available after a long refill", i)
		}
	}
	if b.Allow(far) {
		t.Fatal("the bucket must not refill beyond its capacity")
	}
}
