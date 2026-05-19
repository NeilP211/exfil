// Package wsapi exposes the game hub over WebSocket using the binary protocol.
package wsapi

import (
	"context"
	"errors"
	"net/http"
	"time"

	"nhooyr.io/websocket"

	"github.com/NeilP211/exfil/server/internal/hub"
	"github.com/NeilP211/exfil/server/internal/protocol"
)

// snapshotInterval is how often the server pushes a snapshot to each client.
const snapshotInterval = time.Second / 20

// NewHandler returns an http.Handler that serves the game over WebSocket.
func NewHandler(h *hub.Hub) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		serve(r.Context(), conn, h)
	})
}

func serve(ctx context.Context, conn *websocket.Conn, h *hub.Hub) {
	// Handshake: expect Hello, reply Welcome.
	_, msg, err := conn.Read(ctx)
	if err != nil || protocol.MessageTypeOf(msg) != protocol.TypeHello {
		conn.Close(websocket.StatusProtocolError, "expected hello")
		return
	}
	if _, err := protocol.DecodeHello(msg); err != nil {
		conn.Close(websocket.StatusProtocolError, "bad hello")
		return
	}

	client, err := h.Join()
	if err != nil {
		conn.Close(websocket.StatusTryAgainLater, "game full")
		return
	}
	defer h.Leave(client)

	w0 := h.Loop().World()
	welcome := protocol.EncodeWelcome(uint8(client.Slot), w0.Tick)
	if err := conn.Write(ctx, websocket.MessageBinary, welcome); err != nil {
		return
	}

	// Reader goroutine: decode inbound Input messages into the hub.
	readErr := make(chan error, 1)
	go func() {
		for {
			_, m, err := conn.Read(ctx)
			if err != nil {
				readErr <- err
				return
			}
			if protocol.MessageTypeOf(m) == protocol.TypeInput {
				if in, err := protocol.DecodeInput(m); err == nil {
					h.SubmitInput(client, in)
				}
			}
		}
	}()

	// Writer loop: push snapshots at snapshotInterval.
	ticker := time.NewTicker(snapshotInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case err := <-readErr:
			if err != nil && !errors.Is(err, context.Canceled) {
				conn.Close(websocket.StatusNormalClosure, "")
			}
			return
		case <-ticker.C:
			snap := protocol.EncodeSnapshot(h.SnapshotFor(client))
			if err := conn.Write(ctx, websocket.MessageBinary, snap); err != nil {
				conn.Close(websocket.StatusInternalError, "write failed")
				return
			}
		}
	}
}
