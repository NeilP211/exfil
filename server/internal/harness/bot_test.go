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
