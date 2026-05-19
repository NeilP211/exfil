// Package anticheat hardens the authoritative server against malicious
// clients: per-connection rate limiting, input sanitisation, and shot
// validation.
package anticheat

import "time"

// Bucket is a token-bucket rate limiter. Time is passed in explicitly so the
// limiter is deterministic and testable.
type Bucket struct {
	capacity     float64
	tokens       float64
	refillPerSec float64
	last         time.Time
}

// NewBucket creates a full bucket holding `capacity` tokens that refills at
// `refillPerSec` tokens per second.
func NewBucket(capacity, refillPerSec float64, now time.Time) *Bucket {
	return &Bucket{
		capacity:     capacity,
		tokens:       capacity,
		refillPerSec: refillPerSec,
		last:         now,
	}
}

// Allow refills the bucket for the elapsed time and, if a token is available,
// consumes one and returns true. Otherwise it returns false.
func (b *Bucket) Allow(now time.Time) bool {
	elapsed := now.Sub(b.last).Seconds()
	if elapsed > 0 {
		b.tokens += elapsed * b.refillPerSec
		if b.tokens > b.capacity {
			b.tokens = b.capacity
		}
		b.last = now
	}
	if b.tokens >= 1 {
		b.tokens--
		return true
	}
	return false
}
