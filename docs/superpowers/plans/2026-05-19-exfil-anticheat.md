# Exfil — Plan 5 of 6: Anti-Cheat

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax.

**Goal:** Harden the authoritative server against malicious clients — sanitise inputs, rate-limit inputs and shots per connection, and reject geometrically or temporally impossible shots.

**Architecture:** A new `anticheat` package provides a token-bucket rate limiter, input sanitisation (forcing move axes into the `{-1,0,+1}` the simulation contract assumes), and shot validation (a shot's view tick may not be in the future). The WebSocket layer gives each connection its own input and shot rate limiters and runs every inbound message through these checks before it reaches the game loop. The authoritative simulation already makes raw speed cheating impossible — it computes movement itself — so anti-cheat here is about message-rate abuse, malformed inputs, and impossible shot timing.

**Tech Stack:** Go (`server`).

**Scope:** Phase 15 of 17 (taken before Phase 14 — it is server-side and independent of the frontend). Plan 6 (frontend client, verification harness + observability, deploy) finishes the project.

**Conventions (all tasks):** Commit directly to `main`, descriptive messages, no `Co-Authored-By` trailer, never `--no-verify`; GPG-signing failure → `git -c commit.gpgsign=false commit ...`. TDD: failing test first, confirm fail, implement, confirm pass, commit. After the phase: `cd server && go vet ./... && go test -race ./...` and `cargo test --workspace` clean, then `git push origin main`.

---

## Phase 15: Anti-Cheat

### Task 15.1: Token-bucket rate limiter

**Files:**
- Create: `server/internal/anticheat/bucket.go`
- Create: `server/internal/anticheat/bucket_test.go`

- [ ] **Step 1: Write the failing tests**

`server/internal/anticheat/bucket_test.go`:
```go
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
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `cd server && go test ./internal/anticheat/`
Expected: FAIL — `undefined: NewBucket`.

- [ ] **Step 3: Implement the token bucket**

`server/internal/anticheat/bucket.go`:
```go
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
```

- [ ] **Step 4: Run the tests to verify they pass**

Run: `cd server && go test ./internal/anticheat/`
Expected: PASS (3 tests).

- [ ] **Step 5: Commit**

```bash
git add server/internal/anticheat/bucket.go server/internal/anticheat/bucket_test.go
git commit -m "Add token-bucket rate limiter"
```

### Task 15.2: Input sanitisation

**Files:**
- Create: `server/internal/anticheat/sanitize.go`
- Create: `server/internal/anticheat/sanitize_test.go`

- [ ] **Step 1: Write the failing tests**

`server/internal/anticheat/sanitize_test.go`:
```go
package anticheat

import (
	"testing"

	"github.com/NeilP211/exfil/server/internal/protocol"
)

func TestSanitizeClampsMoveAxesToSign(t *testing.T) {
	cases := []struct {
		in, want int8
	}{
		{0, 0}, {1, 1}, {-1, -1}, {127, 1}, {-128, -1}, {50, 1}, {-7, -1},
	}
	for _, c := range cases {
		got := SanitizeInput(protocol.Input{MoveX: c.in, MoveY: c.in})
		if got.MoveX != c.want || got.MoveY != c.want {
			t.Errorf("axis %d: want %d, got x=%d y=%d", c.in, c.want, got.MoveX, got.MoveY)
		}
	}
}

func TestSanitizePreservesSeq(t *testing.T) {
	got := SanitizeInput(protocol.Input{Seq: 4242, MoveX: 99, MoveY: 0})
	if got.Seq != 4242 {
		t.Fatalf("sanitisation must preserve the sequence number, got %d", got.Seq)
	}
}
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `cd server && go test ./internal/anticheat/ -run Sanitize`
Expected: FAIL — `undefined: SanitizeInput`.

- [ ] **Step 3: Implement sanitisation**

`server/internal/anticheat/sanitize.go`:
```go
package anticheat

import "github.com/NeilP211/exfil/server/internal/protocol"

// sign reduces any int8 to -1, 0, or +1.
func sign(v int8) int8 {
	switch {
	case v > 0:
		return 1
	case v < 0:
		return -1
	default:
		return 0
	}
}

// SanitizeInput forces an input's move axes into the {-1, 0, +1} range the
// simulation contract requires, defending against a client that sends
// out-of-range axis values. The sequence number is preserved.
func SanitizeInput(in protocol.Input) protocol.Input {
	return protocol.Input{
		Seq:   in.Seq,
		MoveX: sign(in.MoveX),
		MoveY: sign(in.MoveY),
	}
}
```

- [ ] **Step 4: Run the tests to verify they pass**

Run: `cd server && go test ./internal/anticheat/ -run Sanitize`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add server/internal/anticheat/sanitize.go server/internal/anticheat/sanitize_test.go
git commit -m "Add input sanitisation"
```

### Task 15.3: Shot validation

**Files:**
- Create: `server/internal/anticheat/shot.go`
- Create: `server/internal/anticheat/shot_test.go`

- [ ] **Step 1: Write the failing tests**

`server/internal/anticheat/shot_test.go`:
```go
package anticheat

import (
	"testing"

	"github.com/NeilP211/exfil/server/internal/protocol"
)

func TestShotWithFutureViewTickIsRejected(t *testing.T) {
	// A client must not be able to rewind the world to a tick that has not
	// happened yet.
	if ValidShot(protocol.Shoot{ViewTick: 200}, 100) {
		t.Fatal("a shot whose view tick is in the future must be rejected")
	}
}

func TestShotAtCurrentTickIsValid(t *testing.T) {
	if !ValidShot(protocol.Shoot{ViewTick: 100}, 100) {
		t.Fatal("a shot at the current tick must be valid")
	}
}

func TestRecentPastShotIsValid(t *testing.T) {
	// Lag compensation legitimately rewinds into the recent past.
	if !ValidShot(protocol.Shoot{ViewTick: 70}, 100) {
		t.Fatal("a shot a few ticks in the past must be valid")
	}
}
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `cd server && go test ./internal/anticheat/ -run Shot`
Expected: FAIL — `undefined: ValidShot`.

- [ ] **Step 3: Implement shot validation**

`server/internal/anticheat/shot.go`:
```go
package anticheat

import "github.com/NeilP211/exfil/server/internal/protocol"

// ValidShot reports whether a shot's view tick is temporally plausible: it may
// not be in the future (a client cannot rewind the world to a tick that has
// not happened). A view tick in the past is always fine — the server's ring
// buffer clamps an over-old tick to its oldest retained world, so an ancient
// view tick only costs the shooter accuracy, it cannot be abused.
func ValidShot(s protocol.Shoot, currentTick uint32) bool {
	return s.ViewTick <= currentTick
}
```

- [ ] **Step 4: Run the tests to verify they pass**

Run: `cd server && go test ./internal/anticheat/`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add server/internal/anticheat/shot.go server/internal/anticheat/shot_test.go
git commit -m "Add shot view-tick validation"
```

### Task 15.4: Wire anti-cheat into the WebSocket server

**Files:**
- Modify: `server/internal/wsapi/wsapi.go`
- Create: `server/internal/wsapi/anticheat_test.go`

- [ ] **Step 1: Write the failing test**

`server/internal/wsapi/anticheat_test.go`:
```go
package wsapi

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"nhooyr.io/websocket"

	"github.com/NeilP211/exfil/server/internal/game"
	"github.com/NeilP211/exfil/server/internal/hub"
	"github.com/NeilP211/exfil/server/internal/protocol"
)

// TestInputFloodIsRateLimited fires far more inputs than a legitimate client
// would; the server must stay healthy and keep serving the connection.
func TestInputFloodIsRateLimited(t *testing.T) {
	h := hub.NewHub(game.NewLoop())
	srv := httptest.NewServer(NewHandler(h))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close(websocket.StatusNormalClosure, "")

	if err := conn.Write(ctx, websocket.MessageBinary, protocol.EncodeHello()); err != nil {
		t.Fatalf("hello: %v", err)
	}
	if _, _, err := conn.Read(ctx); err != nil { // welcome
		t.Fatalf("welcome: %v", err)
	}

	// Flood 2000 inputs as fast as possible.
	for i := 1; i <= 2000; i++ {
		in := protocol.EncodeInput(protocol.Input{Seq: uint32(i), MoveX: 1})
		if err := conn.Write(ctx, websocket.MessageBinary, in); err != nil {
			t.Fatalf("flood write %d: %v", i, err)
		}
	}
	// The server must still be alive and sending snapshots.
	if _, _, err := conn.Read(ctx); err != nil {
		t.Fatalf("server stopped serving after an input flood: %v", err)
	}
}
```

- [ ] **Step 2: Run the test to verify it passes against the current server**

Run: `cd server && go test ./internal/wsapi/ -run InputFlood`
Expected: PASS — this test characterises behaviour that must continue to hold;
it confirms the server survives a flood. (It will still pass after the change;
the rate limiter is what *makes* a real flood harmless. Keep the test.)

- [ ] **Step 3: Add per-connection rate limiting and sanitisation**

In `server/internal/wsapi/wsapi.go`:

Add the import `"github.com/NeilP211/exfil/server/internal/anticheat"` (and
`"time"` is already imported).

In `serve`, after `enc := delta.NewEncoder()`, create the per-connection
limiters:
```go
	now := time.Now()
	// A legitimate client sends ~64 inputs/s; allow generous headroom.
	inputBucket := anticheat.NewBucket(192, 192, now)
	// A weapon fires a few times a second at most.
	shotBucket := anticheat.NewBucket(8, 8, now)
```

In the reader goroutine's message `switch`, change the `TypeInput` and
`TypeShoot` cases to apply the checks:
```go
			case protocol.TypeInput:
				if !inputBucket.Allow(time.Now()) {
					break // rate-limited: drop this input
				}
				if in, err := protocol.DecodeInput(m); err == nil {
					h.SubmitInput(client, anticheat.SanitizeInput(in))
				}
			case protocol.TypeShoot:
				if !shotBucket.Allow(time.Now()) {
					break // rate-limited: drop this shot
				}
				if sh, err := protocol.DecodeShoot(m); err == nil {
					currentTick := h.Loop().World().Tick
					if !anticheat.ValidShot(sh, currentTick) {
						break // implausible view tick: drop
					}
					if hit, ok := h.ResolveShot(client, sh); ok {
						_ = conn.Write(ctx, websocket.MessageBinary,
							protocol.EncodeHit(hit))
					}
				}
```
(The `TypeSnapshotAck` and `TypePickup` cases are unchanged.)

- [ ] **Step 4: Run the test and the suite to verify they pass**

Run: `cd server && go test -race ./internal/wsapi/`
Expected: PASS — the flood test and the existing handshake/delta tests.

- [ ] **Step 5: Run the full suite and commit**

Run: `cd server && go vet ./... && go test -race ./...` and `cargo test --workspace` — all clean.

```bash
git add server/internal/wsapi/
git commit -m "Wire anti-cheat: rate-limit and sanitise client messages"
git push origin main
```

---

## Milestone check (end of Plan 5)

Run and confirm all pass:
- `cd server && go vet ./... && go test -race ./...`
- `cargo test --workspace` and `cargo clippy --workspace -- -D warnings`

Then `git push origin main`.

The result: the authoritative server sanitises every input into the range its
own simulation contract assumes, rate-limits inputs and shots per connection so
a flooding client cannot degrade the match, and rejects shots whose view tick
is in the future. Plan 6 (frontend client, verification harness + observability,
deploy-ready packaging) finishes the project.

## Self-review notes

- **Spec coverage (Phase 15):** "rejects impossible movement" — the
  authoritative simulation already computes movement itself (a client cannot
  exceed `MOVE_SPEED` regardless of input), and `SanitizeInput` additionally
  forces axis values into the contract's `{-1,0,+1}` range (15.2); "validates
  all shots geometrically" — already done by `hit.RayHitsCircle` in Plan 2,
  now augmented with temporal validation `ValidShot` (15.3); "rate-limits
  inputs per tick" — the token bucket (15.1) wired per connection (15.4),
  covering both inputs and shots.
- **Determinism / testability:** the rate limiter takes time as an explicit
  parameter, so its tests are deterministic; production code passes
  `time.Now()`.
- **Concurrency:** the limiters live on the connection's reader goroutine
  stack and are touched only there — no sharing, no new locking. The suite
  runs under `-race`.
- **Type consistency:** `Bucket`, `SanitizeInput`, `ValidShot` are used
  consistently; `SanitizeInput`/`ValidShot` operate on the existing
  `protocol.Input` / `protocol.Shoot` types.
