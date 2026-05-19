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
