// Package wsapi exposes the game hub over WebSocket using the binary protocol.
package wsapi

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"time"

	"nhooyr.io/websocket"

	"github.com/NeilP211/exfil/server/internal/delta"
	"github.com/NeilP211/exfil/server/internal/hub"
	"github.com/NeilP211/exfil/server/internal/protocol"
	"github.com/NeilP211/exfil/server/internal/sim"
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

	enc := delta.NewEncoder()

	w0 := h.Loop().World()
	welcome := protocol.EncodeWelcome(uint8(client.Slot), w0.Tick)
	if err := conn.Write(ctx, websocket.MessageBinary, welcome); err != nil {
		return
	}

	var ackMu sync.Mutex
	var pendingAck uint32
	var haveAck bool

	// Reader goroutine: decode inbound Input and SnapshotAck messages.
	readErr := make(chan error, 1)
	go func() {
		for {
			_, m, err := conn.Read(ctx)
			if err != nil {
				readErr <- err
				return
			}
			switch protocol.MessageTypeOf(m) {
			case protocol.TypeInput:
				if in, err := protocol.DecodeInput(m); err == nil {
					h.SubmitInput(client, in)
				}
			case protocol.TypeSnapshotAck:
				if tick, err := protocol.DecodeSnapshotAck(m); err == nil {
					ackMu.Lock()
					pendingAck = tick
					haveAck = true
					ackMu.Unlock()
				}
			case protocol.TypeShoot:
				if sh, err := protocol.DecodeShoot(m); err == nil {
					if hit, ok := h.ResolveShot(client, sh); ok {
						_ = conn.Write(ctx, websocket.MessageBinary,
							protocol.EncodeHit(hit))
					}
				}
			}
		}
	}()

	// Writer loop: push delta snapshots at snapshotInterval.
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
			ackMu.Lock()
			if haveAck {
				enc.Ack(pendingAck)
				haveAck = false
			}
			ackMu.Unlock()
			snap := h.SnapshotFor(client)
			world := snapshotToWorld(snap)
			d := enc.Encode(&world, snap.AckSeq)
			if err := conn.Write(ctx, websocket.MessageBinary,
				protocol.EncodeDeltaSnapshot(d)); err != nil {
				conn.Close(websocket.StatusInternalError, "write failed")
				return
			}
		}
	}
}

// snapshotToWorld rebuilds a sim.WorldState from a hub snapshot so the delta
// encoder can diff it. Only occupied players are present.
func snapshotToWorld(s protocol.Snapshot) sim.WorldState {
	w := sim.NewWorld()
	w.Tick = s.Tick
	for _, p := range s.Players {
		w.Players[p.Slot] = sim.PlayerState{
			Occupied: true,
			PosX:     sim.FixedFromWire(p.PosX),
			PosY:     sim.FixedFromWire(p.PosY),
			Health:   p.Health,
		}
	}
	return w
}
