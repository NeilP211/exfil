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

	_, msg, err = conn.Read(ctx)
	if err != nil {
		t.Fatalf("read snapshot: %v", err)
	}
	snap, err := protocol.DecodeSnapshot(msg)
	if err != nil {
		t.Fatalf("decode snapshot: %v", err)
	}
	if len(snap.Players) != 1 || snap.Players[0].Slot != slot {
		t.Fatalf("snapshot did not include our player: %+v", snap)
	}
}
