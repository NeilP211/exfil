// Package wsapi exposes the game hub over WebSocket using the binary protocol.
package wsapi

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"time"

	"nhooyr.io/websocket"

	"github.com/NeilP211/exfil/server/internal/anticheat"
	"github.com/NeilP211/exfil/server/internal/delta"
	"github.com/NeilP211/exfil/server/internal/hub"
	"github.com/NeilP211/exfil/server/internal/metrics"
	"github.com/NeilP211/exfil/server/internal/protocol"
	"github.com/NeilP211/exfil/server/internal/sim"
)

// snapshotInterval is how often the server pushes a snapshot to each client.
const snapshotInterval = time.Second / 20

// NewHandler returns an http.Handler that serves the game over WebSocket.
func NewHandler(h *hub.Hub) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Accept connections from any origin: the game client is served from
		// a different origin than the server (e.g. Cloudflare Pages client,
		// Fly.io server), and the server holds no cookie-based auth, so the
		// same-origin handshake check would only block legitimate players.
		conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
			OriginPatterns: []string{"*"},
		})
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

	// Per-connection cursor into the hub's scav-shot log; start at the current
	// head so this client only receives shots fired after it connected.
	_, sentShots := h.ShotsSince(1 << 62)

	now := time.Now()
	// A legitimate client sends ~64 inputs/s; allow generous headroom.
	inputBucket := anticheat.NewBucket(192, 192, now)
	// Anti-cheat shot rate cap. Headroom for the auto rifle's ~11 shots/sec.
	shotBucket := anticheat.NewBucket(16, 16, now)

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
				if !inputBucket.Allow(time.Now()) {
					break // rate-limited: drop this input
				}
				if in, err := protocol.DecodeInput(m); err == nil {
					h.SubmitInput(client, anticheat.SanitizeInput(in))
				}
			case protocol.TypeSnapshotAck:
				if tick, err := protocol.DecodeSnapshotAck(m); err == nil {
					ackMu.Lock()
					pendingAck = tick
					haveAck = true
					ackMu.Unlock()
				}
			case protocol.TypeShoot:
				if !shotBucket.Allow(time.Now()) {
					break // rate-limited: drop this shot
				}
				if sh, err := protocol.DecodeShoot(m); err == nil {
					currentTick := h.Loop().World().Tick
					if !anticheat.ValidShot(sh, currentTick) {
						break // implausible view tick: drop
					}
					if hit, ok := h.ResolveShot(client, sh); ok {
						_ = conn.Write(ctx, websocket.MessageBinary,
							protocol.EncodeHit(hit))
					}
					h.ResolveScavShot(client.Slot, sh)
				}
			case protocol.TypePickup:
				if pk, err := protocol.DecodePickup(m); err == nil {
					h.TryPickup(client, pk.ItemID)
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
			deltaMsg := protocol.EncodeDeltaSnapshot(d)
			metrics.SnapshotBytes.Observe(float64(len(deltaMsg)))
			if err := conn.Write(ctx, websocket.MessageBinary, deltaMsg); err != nil {
				conn.Close(websocket.StatusInternalError, "write failed")
				return
			}
			lootMsg := protocol.EncodeLootState(lootStateOf(h))
			if err := conn.Write(ctx, websocket.MessageBinary, lootMsg); err != nil {
				conn.Close(websocket.StatusInternalError, "write failed")
				return
			}
			invMsg := protocol.EncodeInventoryState(inventoryStateOf(h, client))
			if err := conn.Write(ctx, websocket.MessageBinary, invMsg); err != nil {
				conn.Close(websocket.StatusInternalError, "write failed")
				return
			}
			scavMsg := protocol.EncodeScavState(scavStateOf(h))
			if err := conn.Write(ctx, websocket.MessageBinary, scavMsg); err != nil {
				conn.Close(websocket.StatusInternalError, "write failed")
				return
			}
			exProgress, exDone := h.ExtractionStatusOf(client)
			exMsg := protocol.EncodeExtractionState(protocol.ExtractionState{
				Progress: exProgress, Done: boolToByte(exDone),
			})
			if err := conn.Write(ctx, websocket.MessageBinary, exMsg); err != nil {
				conn.Close(websocket.StatusInternalError, "write failed")
				return
			}
			shots, next := h.ShotsSince(sentShots)
			sentShots = next
			if len(shots) > 0 {
				shotMsg := protocol.EncodeShotEvents(protocol.ShotEvents{Shots: shots})
				if err := conn.Write(ctx, websocket.MessageBinary, shotMsg); err != nil {
					conn.Close(websocket.StatusInternalError, "write failed")
					return
				}
			}
		}
	}
}

func boolToByte(b bool) uint8 {
	if b {
		return 1
	}
	return 0
}

// scavStateOf builds the living-scav message from the hub.
func scavStateOf(h *hub.Hub) protocol.ScavState {
	var ss protocol.ScavState
	for _, s := range h.ScavList() {
		ss.Scavs = append(ss.Scavs, protocol.ScavEntry{
			ID: s.ID, PosX: int32(s.PosX), PosY: int32(s.PosY), Health: s.Health,
			Heading: s.Heading,
		})
	}
	return ss
}

// lootStateOf builds the ground-loot message from the hub.
func lootStateOf(h *hub.Hub) protocol.LootState {
	var ls protocol.LootState
	for _, it := range h.LootItems() {
		ls.Items = append(ls.Items, protocol.LootEntry{
			ID:   it.ID,
			Type: uint8(it.Type),
			PosX: int32(it.PosX),
			PosY: int32(it.PosY),
		})
	}
	return ls
}

// inventoryStateOf builds a client's inventory message from the hub.
func inventoryStateOf(h *hub.Hub, c *hub.Client) protocol.InventoryState {
	var is protocol.InventoryState
	for _, t := range h.InventoryFor(c) {
		is.Items = append(is.Items, uint8(t))
	}
	return is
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
