package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"time"

	"github.com/NeilP211/exfil/server/internal/game"
	"github.com/NeilP211/exfil/server/internal/hub"
	"github.com/NeilP211/exfil/server/internal/metrics"
	"github.com/NeilP211/exfil/server/internal/wsapi"
)

func main() {
	addr := os.Getenv("EXFIL_ADDR")
	if addr == "" {
		addr = ":8080"
	}

	loop := game.NewLoop()
	h := hub.NewHub(loop)
	driver := game.NewDriver(loop)

	// Drive the authoritative 64Hz tick loop in the background.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	go driver.Run(ctx)

	// Tick the server-side AI scavs and extraction holds at 64Hz against the
	// live world.
	go func() {
		t := time.NewTicker(time.Second / 64)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				h.TickScavs()
				h.TickExtraction()
			}
		}
	}()

	mux := http.NewServeMux()
	mux.Handle("/ws", wsapi.NewHandler(h))
	mux.Handle("/metrics", metrics.Handler())
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	srv := &http.Server{Addr: addr, Handler: mux}
	go func() {
		<-ctx.Done()
		shutCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutCtx)
	}()

	log.Printf("exfil-server: listening on %s (64Hz tick)", addr)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server error: %v", err)
	}
	log.Println("exfil-server: stopped")
}
