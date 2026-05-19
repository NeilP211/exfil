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
