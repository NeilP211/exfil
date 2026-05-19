package wsapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"nhooyr.io/websocket"

	"github.com/NeilP211/exfil/server/internal/game"
	"github.com/NeilP211/exfil/server/internal/hub"
	"github.com/NeilP211/exfil/server/internal/protocol"
)

// TestAcceptsCrossOriginConnection verifies the server accepts a handshake
// from a browser whose Origin differs from the server host — the normal
// deployed case (client and server on separate origins).
func TestAcceptsCrossOriginConnection(t *testing.T) {
	h := hub.NewHub(game.NewLoop())
	srv := httptest.NewServer(NewHandler(h))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	url := "ws" + strings.TrimPrefix(srv.URL, "http")
	conn, _, err := websocket.Dial(ctx, url, &websocket.DialOptions{
		HTTPHeader: http.Header{"Origin": {"https://exfil-web.pages.dev"}},
	})
	if err != nil {
		t.Fatalf("a cross-origin handshake must be accepted: %v", err)
	}
	defer conn.Close(websocket.StatusNormalClosure, "")

	if err := conn.Write(ctx, websocket.MessageBinary, protocol.EncodeHello()); err != nil {
		t.Fatalf("write hello: %v", err)
	}
	_, msg, err := conn.Read(ctx)
	if err != nil {
		t.Fatalf("read welcome: %v", err)
	}
	if protocol.MessageTypeOf(msg) != protocol.TypeWelcome {
		t.Fatalf("want a Welcome reply, got message type %#x", protocol.MessageTypeOf(msg))
	}
}

func TestHandshakeAndSnapshotFlow(t *testing.T) {
	h := hub.NewHub(game.NewLoop())
	srv := httptest.NewServer(NewHandler(h))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	url := "ws" + strings.TrimPrefix(srv.URL, "http")
	conn, _, err := websocket.Dial(ctx, url, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close(websocket.StatusNormalClosure, "")

	// Send Hello, expect Welcome.
	if err := conn.Write(ctx, websocket.MessageBinary, protocol.EncodeHello()); err != nil {
		t.Fatalf("write hello: %v", err)
	}
	_, msg, err := conn.Read(ctx)
	if err != nil {
		t.Fatalf("read welcome: %v", err)
	}
	slot, _, err := protocol.DecodeWelcome(msg)
	if err != nil {
		t.Fatalf("decode welcome: %v", err)
	}

	// Send an Input, then advance the loop, then expect a Snapshot.
	if err := conn.Write(ctx, websocket.MessageBinary,
		protocol.EncodeInput(protocol.Input{Seq: 1, MoveX: 1})); err != nil {
		t.Fatalf("write input: %v", err)
	}
	h.Loop().Tick()

	var d protocol.DeltaSnapshot
	for {
		_, msg, err = conn.Read(ctx)
		if err != nil {
			t.Fatalf("read delta snapshot: %v", err)
		}
		if protocol.MessageTypeOf(msg) != protocol.TypeDeltaSnapshot {
			continue // skip LootState, InventoryState, etc.
		}
		d, err = protocol.DecodeDeltaSnapshot(msg)
		if err != nil {
			t.Fatalf("decode delta snapshot: %v", err)
		}
		break
	}
	if d.BaselineTick != 0xFFFFFFFF {
		t.Fatalf("first snapshot should use the empty baseline, got %d", d.BaselineTick)
	}
	found := false
	for _, p := range d.Changed {
		if p.Slot == slot {
			found = true
		}
	}
	if !found {
		t.Fatalf("delta snapshot did not include our player: %+v", d)
	}

	// Ack the snapshot; a later delta must use it as the baseline.
	if err := conn.Write(ctx, websocket.MessageBinary,
		protocol.EncodeSnapshotAck(d.Tick)); err != nil {
		t.Fatalf("write snapshot-ack: %v", err)
	}
	h.Loop().Tick()
	// The server sends deltas on a fixed cadence independent of these reads,
	// so read until the ack has taken effect and a delta baselined on the
	// acked tick arrives. Before that, deltas still use the empty baseline.
	sawBaseline := false
	for !sawBaseline {
		_, msg, err = conn.Read(ctx)
		if err != nil {
			t.Fatalf("read post-ack delta: %v", err)
		}
		if protocol.MessageTypeOf(msg) != protocol.TypeDeltaSnapshot {
			continue // skip LootState, InventoryState, etc.
		}
		d2, err := protocol.DecodeDeltaSnapshot(msg)
		if err != nil {
			t.Fatalf("decode post-ack delta: %v", err)
		}
		switch d2.BaselineTick {
		case d.Tick:
			sawBaseline = true
		case 0xFFFFFFFF:
			// ack not processed yet — keep reading
		default:
			t.Fatalf("unexpected baseline tick %d (want %d or empty)", d2.BaselineTick, d.Tick)
		}
	}
}
