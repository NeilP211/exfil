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
