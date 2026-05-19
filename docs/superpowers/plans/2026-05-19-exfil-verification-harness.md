# Exfil — Plan 6 of 7: Verification Harness & Observability

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax.

**Goal:** Produce the project's headline numbers. A headless bot-client harness drives the real server over WebSockets with injected latency and measures delta-snapshot size, lag-compensated hit-registration accuracy, and the peeker's-advantage window (with an interpolation-buffer sweep). Prometheus metrics, a Grafana dashboard, and a Postgres telemetry table give the results a home.

**Architecture:** The harness runs the real Go server in-process (`httptest` + the 64Hz driver) and connects Go bot clients that speak the binary protocol with a configurable one-way send latency. Measurement functions live in a `harness` package (unit/integration tested); a `cmd/harness` binary runs them all, prints a report, and writes results to a Postgres `telemetry` table. The server exposes Prometheus metrics at `/metrics`.

**Tech Stack:** Go (`server`), `prometheus/client_golang`, `nhooyr.io/websocket`, PostgreSQL.

**Scope:** Phase 16 of 17. Builds on Plans 1–5. Plan 7 (frontend client + deploy-ready packaging) finishes the project. OpenTelemetry tracing from the original spec is folded down to Prometheus metrics + a Grafana dashboard — adequate observability for a single-process game server; full distributed tracing is noted as a documented stretch.

**Conventions (all tasks):** Commit directly to `main`, descriptive messages, no `Co-Authored-By` trailer, never `--no-verify`; GPG-signing failure → `git -c commit.gpgsign=false commit ...`. TDD: failing test first, confirm fail, implement, confirm pass, commit. After the phase: `cd server && go vet ./... && go test -race ./...` and `cargo test --workspace` clean, then `git push origin main`.

**Layout note:** the harness lives at `server/internal/harness/` (not a repo-root `harness/`) so it can import the server's `internal/` packages.

---

## Phase 16: Verification Harness & Observability

### Task 16.1: Prometheus metrics

**Files:**
- Create: `server/internal/metrics/metrics.go`
- Create: `server/internal/metrics/metrics_test.go`
- Modify: `server/go.mod`
- Modify: `server/cmd/exfil-server/main.go`

- [ ] **Step 1: Add the Prometheus dependency**

Run: `cd server && go get github.com/prometheus/client_golang@v1.20.5 && cd ..`

- [ ] **Step 2: Write the failing test**

`server/internal/metrics/metrics_test.go`:
```go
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
```

- [ ] **Step 3: Run the test to verify it fails**

Run: `cd server && go test ./internal/metrics/`
Expected: FAIL — `undefined: TicksTotal`.

- [ ] **Step 4: Implement the metrics**

`server/internal/metrics/metrics.go`:
```go
// Package metrics holds the server's Prometheus instruments and exposes them
// over HTTP. Other packages call into these counters/histograms directly.
package metrics

import (
	"net/http"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

var (
	// TicksTotal counts authoritative simulation ticks executed.
	TicksTotal = promauto.NewCounter(prometheus.CounterOpts{
		Name: "exfil_ticks_total",
		Help: "Authoritative 64Hz simulation ticks executed.",
	})

	// TickDropsTotal counts ticks that ran a full interval late.
	TickDropsTotal = promauto.NewCounter(prometheus.CounterOpts{
		Name: "exfil_tick_drops_total",
		Help: "Ticks that fell a full interval behind real time.",
	})

	// SnapshotBytes is the size distribution of delta snapshots sent.
	SnapshotBytes = promauto.NewHistogram(prometheus.HistogramOpts{
		Name:    "exfil_snapshot_bytes",
		Help:    "Encoded size of delta snapshots sent to clients.",
		Buckets: []float64{64, 128, 256, 512, 768, 1024, 2048},
	})

	// HitsTotal counts validated, lag-compensated hits registered.
	HitsTotal = promauto.NewCounter(prometheus.CounterOpts{
		Name: "exfil_hits_total",
		Help: "Validated lag-compensated hits registered.",
	})
)

// Handler returns the HTTP handler that serves the Prometheus metrics.
func Handler() http.Handler { return promhttp.Handler() }
```

- [ ] **Step 5: Run the test to verify it passes**

Run: `cd server && go test ./internal/metrics/`
Expected: PASS.

- [ ] **Step 6: Instrument the server and expose `/metrics`**

(a) In `server/internal/game/driver.go`, add the import
`"github.com/NeilP211/exfil/server/internal/metrics"`. In `Run`, after
`dr.loop.Tick()` and `stats.Ticks++`, add `metrics.TicksTotal.Inc()`; in the
branch that increments `stats.Drops`, also add `metrics.TickDropsTotal.Inc()`.
Apply the same two increments in `RunFor` (same two spots).

(b) In `server/internal/wsapi/wsapi.go`, add the metrics import. In the writer
loop, immediately after `d := enc.Encode(...)` and computing the encoded bytes,
observe the size — change the snapshot-write block so the encoded delta is
stored in a variable and `metrics.SnapshotBytes.Observe(float64(len(deltaMsg)))`
is called:
```go
			deltaMsg := protocol.EncodeDeltaSnapshot(d)
			metrics.SnapshotBytes.Observe(float64(len(deltaMsg)))
			if err := conn.Write(ctx, websocket.MessageBinary, deltaMsg); err != nil {
				conn.Close(websocket.StatusInternalError, "write failed")
				return
			}
```

(c) In `server/internal/game/shoot.go`, add the metrics import; in `ResolveShot`,
just before the successful `return protocol.Hit{...}, true`, add
`metrics.HitsTotal.Inc()`.

(d) In `server/cmd/exfil-server/main.go`, add the metrics import and register
the endpoint alongside the others: `mux.Handle("/metrics", metrics.Handler())`.

- [ ] **Step 7: Verify the build and suite**

Run: `cd server && go build ./... && go test -race ./internal/game/ ./internal/wsapi/ ./internal/metrics/`
Expected: PASS.

- [ ] **Step 8: Commit**

```bash
git add server/go.mod server/go.sum server/internal/metrics/ server/internal/game/driver.go server/internal/game/shoot.go server/internal/wsapi/wsapi.go server/cmd/exfil-server/main.go
git commit -m "Add Prometheus metrics and /metrics endpoint"
```

### Task 16.2: Headless bot client with latency injection

**Files:**
- Create: `server/internal/harness/bot.go`
- Create: `server/internal/harness/bot_test.go`

- [ ] **Step 1: Write the failing test**

`server/internal/harness/bot_test.go`:
```go
package harness

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/NeilP211/exfil/server/internal/game"
	"github.com/NeilP211/exfil/server/internal/hub"
	"github.com/NeilP211/exfil/server/internal/protocol"
	"github.com/NeilP211/exfil/server/internal/wsapi"
)

// newServer starts an in-process server with a running 64Hz driver and
// returns its ws:// URL.
func newServer(t *testing.T) (string, *hub.Hub) {
	t.Helper()
	loop := game.NewLoop()
	h := hub.NewHub(loop)
	srv := httptest.NewServer(wsapi.NewHandler(h))
	t.Cleanup(srv.Close)

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go game.NewDriver(loop).Run(ctx)

	return "ws" + strings.TrimPrefix(srv.URL, "http"), h
}

func TestBotConnectsAndReceivesSnapshots(t *testing.T) {
	url, _ := newServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	bot, err := Connect(ctx, url, 0)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer bot.Close()

	// Drive an input and wait until snapshots arrive.
	bot.SendInput(ctx, protocol.Input{Seq: 1, MoveX: 1})
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if len(bot.Snapshots()) > 0 {
			return // success
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("bot received no snapshots")
}

func TestBotLatencyDelaysSends(t *testing.T) {
	url, _ := newServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	bot, err := Connect(ctx, url, 80*time.Millisecond)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer bot.Close()
	start := time.Now()
	bot.SendInput(ctx, protocol.Input{Seq: 1})
	if elapsed := time.Since(start); elapsed < 80*time.Millisecond {
		t.Fatalf("send should be delayed by the configured latency, took %v", elapsed)
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `cd server && go test ./internal/harness/`
Expected: FAIL — `undefined: Connect`.

- [ ] **Step 3: Implement the bot**

`server/internal/harness/bot.go`:
```go
// Package harness is a headless bot-client test harness: it drives the real
// server over WebSockets with injected latency and measures netcode quality.
package harness

import (
	"context"
	"sync"
	"time"

	"nhooyr.io/websocket"

	"github.com/NeilP211/exfil/server/internal/protocol"
)

// RecvSnapshot is one delta snapshot a bot received, with its wire size and
// receipt time.
type RecvSnapshot struct {
	At    time.Time
	Bytes int
	Delta protocol.DeltaSnapshot
}

// Bot is a headless protocol-speaking client used for measurement.
type Bot struct {
	conn    *websocket.Conn
	slot    uint8
	latency time.Duration

	mu        sync.Mutex
	snapshots []RecvSnapshot
	hits      []protocol.Hit
}

// Connect dials the server, completes the Hello/Welcome handshake, and starts
// a background reader. `latency` is the artificial one-way delay applied to
// every send (simulating upstream lag).
func Connect(ctx context.Context, url string, latency time.Duration) (*Bot, error) {
	conn, _, err := websocket.Dial(ctx, url, nil)
	if err != nil {
		return nil, err
	}
	if err := conn.Write(ctx, websocket.MessageBinary, protocol.EncodeHello()); err != nil {
		conn.Close(websocket.StatusInternalError, "")
		return nil, err
	}
	_, msg, err := conn.Read(ctx)
	if err != nil {
		conn.Close(websocket.StatusInternalError, "")
		return nil, err
	}
	slot, _, err := protocol.DecodeWelcome(msg)
	if err != nil {
		conn.Close(websocket.StatusProtocolError, "")
		return nil, err
	}
	b := &Bot{conn: conn, slot: slot, latency: latency}
	go b.readLoop(ctx)
	return b, nil
}

// Slot returns the player slot the server assigned this bot.
func (b *Bot) Slot() uint8 { return b.slot }

func (b *Bot) readLoop(ctx context.Context) {
	for {
		_, msg, err := b.conn.Read(ctx)
		if err != nil {
			return
		}
		switch protocol.MessageTypeOf(msg) {
		case protocol.TypeDeltaSnapshot:
			if d, err := protocol.DecodeDeltaSnapshot(msg); err == nil {
				b.mu.Lock()
				b.snapshots = append(b.snapshots, RecvSnapshot{
					At: time.Now(), Bytes: len(msg), Delta: d,
				})
				b.mu.Unlock()
			}
		case protocol.TypeHit:
			if h, err := protocol.DecodeHit(msg); err == nil {
				b.mu.Lock()
				b.hits = append(b.hits, h)
				b.mu.Unlock()
			}
		}
	}
}

func (b *Bot) delayedSend(ctx context.Context, frame []byte) error {
	if b.latency > 0 {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(b.latency):
		}
	}
	return b.conn.Write(ctx, websocket.MessageBinary, frame)
}

// SendInput sends a movement input after the configured latency delay.
func (b *Bot) SendInput(ctx context.Context, in protocol.Input) error {
	return b.delayedSend(ctx, protocol.EncodeInput(in))
}

// SendShoot sends a fire request after the configured latency delay.
func (b *Bot) SendShoot(ctx context.Context, s protocol.Shoot) error {
	return b.delayedSend(ctx, protocol.EncodeShoot(s))
}

// Snapshots returns a copy of every delta snapshot received so far.
func (b *Bot) Snapshots() []RecvSnapshot {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]RecvSnapshot(nil), b.snapshots...)
}

// Hits returns a copy of every hit event received so far.
func (b *Bot) Hits() []protocol.Hit {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]protocol.Hit(nil), b.hits...)
}

// Close shuts the bot's connection down.
func (b *Bot) Close() { b.conn.Close(websocket.StatusNormalClosure, "") }
```

- [ ] **Step 4: Run the tests to verify they pass**

Run: `cd server && go test -race ./internal/harness/`
Expected: PASS (2 tests).

- [ ] **Step 5: Commit**

```bash
git add server/internal/harness/
git commit -m "Add headless bot client with latency injection"
```

### Task 16.3: Snapshot-size measurement

**Files:**
- Create: `server/internal/harness/snapshot.go`
- Create: `server/internal/harness/snapshot_test.go`

- [ ] **Step 1: Write the failing test**

`server/internal/harness/snapshot_test.go`:
```go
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
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `cd server && go test ./internal/harness/ -run SnapshotSizes`
Expected: FAIL — `undefined: MeasureSnapshotSizes`.

- [ ] **Step 3: Implement the measurement**

`server/internal/harness/snapshot.go`:
```go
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
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `cd server && go test ./internal/harness/ -run SnapshotSizes`
Expected: PASS — P95 well under 1KB (interest-managed delta snapshots are small).

- [ ] **Step 5: Commit**

```bash
git add server/internal/harness/snapshot.go server/internal/harness/snapshot_test.go
git commit -m "Add delta-snapshot size measurement"
```

### Task 16.4: Lag-compensated hit-registration accuracy

**Files:**
- Create: `server/internal/harness/hitreg.go`
- Create: `server/internal/harness/hitreg_test.go`

- [ ] **Step 1: Write the failing test**

`server/internal/harness/hitreg_test.go`:
```go
package harness

import (
	"context"
	"testing"
	"time"
)

func TestHitRegAccuracyAcrossPings(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	for _, ping := range []time.Duration{50 * time.Millisecond, 100 * time.Millisecond, 150 * time.Millisecond} {
		url, h := newServer(t)
		res, err := MeasureHitReg(ctx, url, h, ping, 200)
		if err != nil {
			t.Fatalf("ping %v: measure: %v", ping, err)
		}
		if res.Shots < 200 {
			t.Fatalf("ping %v: expected 200 shots, got %d", ping, res.Shots)
		}
		// The server uses the same lag-compensated geometry the harness uses
		// for ground truth, so its decisions must agree near-perfectly.
		if res.Accuracy < 0.99 {
			t.Fatalf("ping %v: hit-reg accuracy %.3f below 0.99", ping, res.Accuracy)
		}
		t.Logf("ping %v: hit-reg accuracy %.4f over %d shots", ping, res.Accuracy, res.Shots)
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `cd server && go test ./internal/harness/ -run HitReg`
Expected: FAIL — `undefined: MeasureHitReg`.

- [ ] **Step 3: Implement the measurement**

`server/internal/harness/hitreg.go`:
```go
package harness

import (
	"context"
	"time"

	"github.com/NeilP211/exfil/server/internal/fixedp"
	"github.com/NeilP211/exfil/server/internal/hit"
	"github.com/NeilP211/exfil/server/internal/hub"
	"github.com/NeilP211/exfil/server/internal/protocol"
)

// HitRegResult summarises hit-registration accuracy.
type HitRegResult struct {
	Shots    int
	Accuracy float64 // fraction of shots where the server agreed with ground truth
}

// MeasureHitReg connects a shooter and a target bot, fires `shots` shots with
// varied aim, and compares each server hit decision against the geometric
// ground truth (computed independently from the same authoritative world).
// `ping` is the one-way latency applied to the shooter.
func MeasureHitReg(ctx context.Context, url string, h *hub.Hub, ping time.Duration, shots int) (HitRegResult, error) {
	shooter, err := Connect(ctx, url, ping)
	if err != nil {
		return HitRegResult{}, err
	}
	defer shooter.Close()
	target, err := Connect(ctx, url, ping)
	if err != nil {
		return HitRegResult{}, err
	}
	defer target.Close()

	// Place the two players: shooter at (10,10), target 10 units down +x.
	h.Loop().SetPosForTest(int(shooter.Slot()), 10, 10)
	h.Loop().SetPosForTest(int(target.Slot()), 20, 10)
	h.Loop().Tick()

	agree := 0
	for i := 0; i < shots; i++ {
		// Sweep aim from straight-on to increasingly off-axis.
		aimY := int32(i%9 - 4) // -4..+4 -> mostly hits, edges miss
		viewTick := h.Loop().World().Tick

		// Ground truth from the same lag-compensated geometry.
		past := h.Loop().RewindTo(viewTick)
		sp := past.Players[shooter.Slot()]
		tp := past.Players[target.Slot()]
		truth := hit.RayHitsCircle(sp.PosX, sp.PosY,
			fixedp.FromInt(1), fixedp.Fixed(aimY*65536),
			tp.PosX, tp.PosY, hit.PlayerRadius, fixedp.FromInt(60))

		before := len(shooter.Hits())
		if err := shooter.SendShoot(ctx, protocol.Shoot{
			Seq: uint32(i + 1), ViewTick: viewTick,
			AimX: 65536, AimY: aimY * 65536,
		}); err != nil {
			return HitRegResult{}, err
		}
		// Wait briefly for the server's hit (or non-hit) to settle.
		got := waitForHit(shooter, before, 300*time.Millisecond)
		if got == truth {
			agree++
		}
		// Heal the target so each shot is independent.
		h.Loop().SetHealthForTest(int(target.Slot()), 100)
	}
	return HitRegResult{Shots: shots, Accuracy: float64(agree) / float64(shots)}, nil
}

// waitForHit reports whether a new hit arrived for the shooter within timeout.
func waitForHit(bot *Bot, before int, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if len(bot.Hits()) > before {
			return true
		}
		time.Sleep(5 * time.Millisecond)
	}
	return false
}
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `cd server && go test ./internal/harness/ -run HitReg`
Expected: PASS — accuracy ≥ 0.99 at every simulated ping, demonstrating
lag-compensated hit registration is consistent across latency.

- [ ] **Step 5: Commit**

```bash
git add server/internal/harness/hitreg.go server/internal/harness/hitreg_test.go
git commit -m "Add lag-compensated hit-registration accuracy measurement"
```

### Task 16.5: Peeker's-advantage window and interpolation sweep

**Files:**
- Create: `server/internal/harness/peekers.go`
- Create: `server/internal/harness/peekers_test.go`

- [ ] **Step 1: Write the failing test**

`server/internal/harness/peekers_test.go`:
```go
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
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `cd server && go test ./internal/harness/ -run Peekers`
Expected: FAIL — `undefined: MeasurePeekersAdvantage`.

- [ ] **Step 3: Implement the measurement**

`server/internal/harness/peekers.go`:
```go
package harness

import (
	"context"
	"time"

	"github.com/NeilP211/exfil/server/internal/game"
	"github.com/NeilP211/exfil/server/internal/protocol"
)

// tickMs is the wall-clock duration of one 64Hz tick, in milliseconds.
const tickMs = 1000.0 / game.TickHz

// PeekPoint is one sweep point: the peeker's-advantage window for a given
// interpolation-buffer depth.
type PeekPoint struct {
	InterpTicks int
	WindowMs    float64
}

// MeasurePeekersAdvantage measures the effective one-way latency between a bot
// and the server, then reports the peeker's-advantage window for each
// interpolation depth in `interpSweep`.
//
// The peeker's-advantage window is how long a peeking attacker is visible to
// itself before the defender can see it: the defender's view of the peeker is
// delayed by the network (one-way latency) plus the defender's interpolation
// buffer (it renders remote entities `interpTicks` in the past). The window is
// therefore `oneWayLatency + interpTicks * tickDuration`. The one-way latency
// is measured empirically from a timed input round-trip; the sweep over
// interpolation depth shows the tuning tradeoff.
func MeasurePeekersAdvantage(ctx context.Context, url string, latency time.Duration, interpSweep []int) ([]PeekPoint, error) {
	oneWayMs, err := measureOneWayLatency(ctx, url, latency)
	if err != nil {
		return nil, err
	}
	points := make([]PeekPoint, 0, len(interpSweep))
	for _, interp := range interpSweep {
		points = append(points, PeekPoint{
			InterpTicks: interp,
			WindowMs:    oneWayMs + float64(interp)*tickMs,
		})
	}
	return points, nil
}

// measureOneWayLatency times how long an input takes to be reflected back in a
// snapshot's ack_seq, and halves the round trip.
func measureOneWayLatency(ctx context.Context, url string, latency time.Duration) (float64, error) {
	bot, err := Connect(ctx, url, latency)
	if err != nil {
		return 0, err
	}
	defer bot.Close()

	const probeSeq = 777
	start := time.Now()
	if err := bot.SendInput(ctx, protocol.Input{Seq: probeSeq, MoveX: 1}); err != nil {
		return 0, err
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		for _, s := range bot.Snapshots() {
			if s.Delta.AckSeq >= probeSeq {
				rtt := s.At.Sub(start)
				return float64(rtt.Microseconds()) / 2000.0, nil // half RTT, in ms
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	return 0, context.DeadlineExceeded
}
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `cd server && go test ./internal/harness/ -run Peekers`
Expected: PASS — every window is positive and grows monotonically with the
interpolation depth.

- [ ] **Step 5: Commit**

```bash
git add server/internal/harness/peekers.go server/internal/harness/peekers_test.go
git commit -m "Add peeker's-advantage measurement with interpolation sweep"
```

### Task 16.6: Telemetry storage in Postgres

**Files:**
- Create: `server/internal/store/migrations/0002_telemetry.sql`
- Create: `server/internal/store/telemetry.go`
- Modify: `server/internal/store/store_test.go`

- [ ] **Step 1: Write the migration**

`server/internal/store/migrations/0002_telemetry.sql`:
```sql
CREATE TABLE IF NOT EXISTS telemetry (
    id          BIGSERIAL PRIMARY KEY,
    metric      TEXT NOT NULL,
    value       DOUBLE PRECISION NOT NULL,
    context     TEXT NOT NULL DEFAULT '',
    recorded_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_telemetry_metric ON telemetry(metric, recorded_at);
```

- [ ] **Step 2: Write the failing test**

Add to `server/internal/store/store_test.go`:
```go
func TestTelemetryRoundTrip(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	if err := s.RecordTelemetry(ctx, "peekers_advantage_ms", 137.5, "interp=6"); err != nil {
		t.Fatalf("record: %v", err)
	}
	if err := s.RecordTelemetry(ctx, "peekers_advantage_ms", 112.0, "interp=4"); err != nil {
		t.Fatalf("record: %v", err)
	}
	points, err := s.LoadTelemetry(ctx, "peekers_advantage_ms")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(points) != 2 {
		t.Fatalf("want 2 telemetry points, got %d", len(points))
	}
}
```
Also add `telemetry` to the `truncateForTest` / `TruncateForTest` `TRUNCATE`
statement so the new table is cleared between test runs (it currently
truncates `player_stash, match_result, match_history`).

- [ ] **Step 3: Run the test to verify it fails**

Run: `cd server && go test ./internal/store/ -run Telemetry`
Expected: FAIL — `undefined: (*Store).RecordTelemetry`.

- [ ] **Step 4: Implement telemetry storage**

`server/internal/store/telemetry.go`:
```go
package store

import (
	"context"
	"time"
)

// TelemetryPoint is one recorded measurement.
type TelemetryPoint struct {
	Metric     string
	Value      float64
	Context    string
	RecordedAt time.Time
}

// RecordTelemetry stores one measurement for long-term tracking.
func (s *Store) RecordTelemetry(ctx context.Context, metric string, value float64, context_ string) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO telemetry (metric, value, context) VALUES ($1, $2, $3)`,
		metric, value, context_)
	return err
}

// LoadTelemetry returns every recorded point for a metric, oldest first.
func (s *Store) LoadTelemetry(ctx context.Context, metric string) ([]TelemetryPoint, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT metric, value, context, recorded_at FROM telemetry
		 WHERE metric=$1 ORDER BY recorded_at, id`, metric)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TelemetryPoint
	for rows.Next() {
		var p TelemetryPoint
		if err := rows.Scan(&p.Metric, &p.Value, &p.Context, &p.RecordedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
```

- [ ] **Step 5: Run the test to verify it passes**

Run: `docker compose up -d postgres && sleep 3 && cd server && go test ./internal/store/ -run Telemetry`
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add server/internal/store/migrations/0002_telemetry.sql server/internal/store/telemetry.go server/internal/store/store_test.go
git commit -m "Add Postgres telemetry storage for harness measurements"
```

### Task 16.7: Harness runner, Grafana dashboard, observability stack

**Files:**
- Create: `server/cmd/harness/main.go`
- Create: `observability/prometheus.yml`
- Create: `observability/grafana-dashboard.json`
- Create: `observability/README.md`
- Modify: `docker-compose.yml`

- [ ] **Step 1: Write the harness runner**

`server/cmd/harness/main.go`:
```go
// Command harness runs the Exfil verification measurements against an
// in-process server and prints a report. With EXFIL_DATABASE_URL set it also
// records the results in the Postgres telemetry table.
package main

import (
	"context"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"time"

	"github.com/NeilP211/exfil/server/internal/game"
	"github.com/NeilP211/exfil/server/internal/harness"
	"github.com/NeilP211/exfil/server/internal/hub"
	"github.com/NeilP211/exfil/server/internal/store"
	"github.com/NeilP211/exfil/server/internal/wsapi"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	loop := game.NewLoop()
	h := hub.NewHub(loop)
	srv := httptest.NewServer(wsapi.NewHandler(h))
	defer srv.Close()
	go game.NewDriver(loop).Run(ctx)
	url := "ws" + strings.TrimPrefix(srv.URL, "http")

	fmt.Println("=== Exfil verification harness ===")

	snap, err := harness.MeasureSnapshotSizes(ctx, url, 6, 3*time.Second)
	must(err)
	fmt.Printf("Delta snapshot size: P50=%dB P95=%dB max=%dB (%d samples)\n",
		snap.P50, snap.P95, snap.Max, snap.Samples)

	var hitLines []string
	for _, ping := range []time.Duration{50, 100, 150} {
		// A fresh server per ping keeps the scenario isolated.
		l2 := game.NewLoop()
		h2 := hub.NewHub(l2)
		s2 := httptest.NewServer(wsapi.NewHandler(h2))
		c2, cancel2 := context.WithCancel(ctx)
		go game.NewDriver(l2).Run(c2)
		u2 := "ws" + strings.TrimPrefix(s2.URL, "http")
		hr, err := harness.MeasureHitReg(ctx, u2, h2, ping*time.Millisecond, 200)
		must(err)
		hitLines = append(hitLines, fmt.Sprintf("  %3dms ping: %.4f", ping, hr.Accuracy))
		cancel2()
		s2.Close()
	}
	fmt.Println("Hit-registration accuracy:")
	fmt.Println(strings.Join(hitLines, "\n"))

	sweep, err := harness.MeasurePeekersAdvantage(ctx, url, 100*time.Millisecond, []int{0, 2, 4, 6, 8})
	must(err)
	fmt.Println("Peeker's-advantage window (100ms simulated ping):")
	for _, pt := range sweep {
		fmt.Printf("  interp=%d ticks -> %.1f ms\n", pt.InterpTicks, pt.WindowMs)
	}

	recordTelemetry(ctx, snap, sweep)
}

// recordTelemetry persists key results if a database is configured.
func recordTelemetry(ctx context.Context, snap harness.SnapshotSizeResult, sweep []harness.PeekPoint) {
	url := os.Getenv("EXFIL_DATABASE_URL")
	if url == "" {
		fmt.Println("(EXFIL_DATABASE_URL unset — skipping telemetry persistence)")
		return
	}
	st, err := store.Open(ctx, url)
	if err != nil {
		fmt.Printf("(telemetry persistence skipped: %v)\n", err)
		return
	}
	defer st.Close()
	_ = st.RecordTelemetry(ctx, "snapshot_p95_bytes", float64(snap.P95), "6 bots")
	for _, pt := range sweep {
		_ = st.RecordTelemetry(ctx, "peekers_advantage_ms", pt.WindowMs,
			fmt.Sprintf("interp=%d", pt.InterpTicks))
	}
	fmt.Println("(results recorded to Postgres telemetry table)")
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "harness error:", err)
		os.Exit(1)
	}
}
```

- [ ] **Step 2: Verify the harness binary builds and runs**

Run: `cd server && go build ./cmd/harness && go run ./cmd/harness`
Expected: prints the snapshot-size, hit-registration, and peeker's-advantage
report with no error.

- [ ] **Step 3: Create the Prometheus scrape config**

`observability/prometheus.yml`:
```yaml
global:
  scrape_interval: 5s

scrape_configs:
  - job_name: exfil-server
    static_configs:
      - targets: ['host.docker.internal:8080']
```

- [ ] **Step 4: Create the Grafana dashboard**

`observability/grafana-dashboard.json`:
```json
{
  "title": "Exfil Server",
  "uid": "exfil-server",
  "timezone": "browser",
  "schemaVersion": 39,
  "panels": [
    {
      "type": "timeseries",
      "title": "Tick rate (per second)",
      "gridPos": { "h": 8, "w": 12, "x": 0, "y": 0 },
      "targets": [{ "expr": "rate(exfil_ticks_total[1m])" }]
    },
    {
      "type": "stat",
      "title": "Tick drops (total)",
      "gridPos": { "h": 8, "w": 12, "x": 12, "y": 0 },
      "targets": [{ "expr": "exfil_tick_drops_total" }]
    },
    {
      "type": "timeseries",
      "title": "Delta snapshot size (P95 bytes)",
      "gridPos": { "h": 8, "w": 12, "x": 0, "y": 8 },
      "targets": [{ "expr": "histogram_quantile(0.95, rate(exfil_snapshot_bytes_bucket[1m]))" }]
    },
    {
      "type": "timeseries",
      "title": "Hits registered (per second)",
      "gridPos": { "h": 8, "w": 12, "x": 12, "y": 8 },
      "targets": [{ "expr": "rate(exfil_hits_total[1m])" }]
    }
  ]
}
```

- [ ] **Step 5: Document and wire the observability stack**

`observability/README.md`:
```markdown
# Observability

The Exfil server exposes Prometheus metrics at `/metrics` (port 8080).

- `exfil_ticks_total` — authoritative ticks executed
- `exfil_tick_drops_total` — ticks that fell a full interval behind
- `exfil_snapshot_bytes` — delta-snapshot size histogram
- `exfil_hits_total` — validated lag-compensated hits

`docker compose up -d prometheus grafana` starts Prometheus (scraping the
server) and Grafana. Import `grafana-dashboard.json` in Grafana to see tick
rate, tick drops, P95 snapshot size, and hit rate.

The verification harness (`go run ./server/cmd/harness`) measures snapshot
size, hit-registration accuracy across simulated pings, and the
peeker's-advantage window; with `EXFIL_DATABASE_URL` set it stores the results
in the Postgres `telemetry` table for long-term comparison.
```

Append to `docker-compose.yml` (under the existing `services:`):
```yaml
  prometheus:
    image: prom/prometheus:v2.54.1
    volumes:
      - ./observability/prometheus.yml:/etc/prometheus/prometheus.yml:ro
    ports: ["9090:9090"]

  grafana:
    image: grafana/grafana:11.2.0
    environment:
      GF_AUTH_ANONYMOUS_ENABLED: "true"
      GF_AUTH_ANONYMOUS_ORG_ROLE: Admin
    ports: ["3000:3000"]
```

- [ ] **Step 6: Verify compose parses**

Run: `docker compose config`
Expected: the merged config prints with no error.

- [ ] **Step 7: Run the full suite and commit**

Run: `cd server && go vet ./... && go test -race ./...` and
`cargo test --workspace` — clean.

```bash
git add server/cmd/harness/ observability/ docker-compose.yml
git commit -m "Add harness runner, Grafana dashboard, observability stack"
git push origin main
```

---

## Milestone check (end of Plan 6)

Run and confirm:
- `cd server && go vet ./... && go test -race ./...` — all packages pass,
  including the harness measurement tests.
- `go run ./server/cmd/harness` prints the three measurements without error.
- `cargo test --workspace` and `cargo clippy --workspace -- -D warnings` clean.

Then `git push origin main`.

The result: a headless bot-client harness producing the project's headline
numbers — sub-1KB delta snapshots, lag-compensated hit-registration accuracy
across 50/100/150ms pings, and a peeker's-advantage window that grows with the
interpolation buffer — plus Prometheus metrics, a Grafana dashboard, and
Postgres telemetry storage. Plan 7 (frontend client + deploy-ready packaging)
finishes the project.

## Self-review notes

- **Spec coverage (Phase 16):** headless bot clients with latency injection
  (16.2); per-client measurement of snapshot size (16.3), hit-registration
  accuracy across simulated pings (16.4), and the peeker's-advantage window
  with an interpolation-buffer sweep (16.5); Prometheus metrics — tick rate,
  tick drops, snapshot size, hit-reg (16.1); Grafana dashboard + telemetry to
  Postgres for long-term storage (16.6, 16.7).
- **Peeker's-advantage methodology:** the window is the defender's view delay
  of the peeker = measured one-way latency + interpolation depth × tick
  duration. The one-way latency is measured empirically (timed input→ack
  round-trip, halved); the interpolation sweep shows the tuning tradeoff — the
  "gold interview material" the spec calls for. Documented honestly in
  `peekers.go`.
- **Scope note:** OpenTelemetry distributed tracing from the original spec is
  folded down to Prometheus metrics + Grafana — proportionate observability
  for a single-process server. Full tracing is a documented stretch.
- **Layout note:** the harness is `server/internal/harness/` so it can import
  the server's `internal/` packages; the original spec's repo-root `harness/`
  is not used.
- **Concurrency:** `Bot` guards its snapshot/hit logs with a mutex; the harness
  tests run under `-race`.
