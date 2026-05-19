// Package harness is a headless bot-client test harness: it drives the real
// server over WebSockets with injected latency and measures netcode quality.
package harness

import (
	"context"
	"sync"
	"time"

	"nhooyr.io/websocket"

	"github.com/NeilP211/exfil/server/internal/protocol"
)

// RecvSnapshot is one delta snapshot a bot received, with its wire size and
// receipt time.
type RecvSnapshot struct {
	At    time.Time
	Bytes int
	Delta protocol.DeltaSnapshot
}

// Bot is a headless protocol-speaking client used for measurement.
type Bot struct {
	conn    *websocket.Conn
	slot    uint8
	latency time.Duration

	mu        sync.Mutex
	snapshots []RecvSnapshot
	hits      []protocol.Hit
}

// Connect dials the server, completes the Hello/Welcome handshake, and starts
// a background reader. `latency` is the artificial one-way delay applied to
// every send (simulating upstream lag).
func Connect(ctx context.Context, url string, latency time.Duration) (*Bot, error) {
	conn, _, err := websocket.Dial(ctx, url, nil)
	if err != nil {
		return nil, err
	}
	if err := conn.Write(ctx, websocket.MessageBinary, protocol.EncodeHello()); err != nil {
		conn.Close(websocket.StatusInternalError, "")
		return nil, err
	}
	_, msg, err := conn.Read(ctx)
	if err != nil {
		conn.Close(websocket.StatusInternalError, "")
		return nil, err
	}
	slot, _, err := protocol.DecodeWelcome(msg)
	if err != nil {
		conn.Close(websocket.StatusProtocolError, "")
		return nil, err
	}
	b := &Bot{conn: conn, slot: slot, latency: latency}
	go b.readLoop(ctx)
	return b, nil
}

// Slot returns the player slot the server assigned this bot.
func (b *Bot) Slot() uint8 { return b.slot }

func (b *Bot) readLoop(ctx context.Context) {
	for {
		_, msg, err := b.conn.Read(ctx)
		if err != nil {
			return
		}
		switch protocol.MessageTypeOf(msg) {
		case protocol.TypeDeltaSnapshot:
			if d, err := protocol.DecodeDeltaSnapshot(msg); err == nil {
				b.mu.Lock()
				b.snapshots = append(b.snapshots, RecvSnapshot{
					At: time.Now(), Bytes: len(msg), Delta: d,
				})
				b.mu.Unlock()
			}
		case protocol.TypeHit:
			if h, err := protocol.DecodeHit(msg); err == nil {
				b.mu.Lock()
				b.hits = append(b.hits, h)
				b.mu.Unlock()
			}
		}
	}
}

func (b *Bot) delayedSend(ctx context.Context, frame []byte) error {
	if b.latency > 0 {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(b.latency):
		}
	}
	return b.conn.Write(ctx, websocket.MessageBinary, frame)
}

// SendInput sends a movement input after the configured latency delay.
func (b *Bot) SendInput(ctx context.Context, in protocol.Input) error {
	return b.delayedSend(ctx, protocol.EncodeInput(in))
}

// SendShoot sends a fire request after the configured latency delay.
func (b *Bot) SendShoot(ctx context.Context, s protocol.Shoot) error {
	return b.delayedSend(ctx, protocol.EncodeShoot(s))
}

// Snapshots returns a copy of every delta snapshot received so far.
func (b *Bot) Snapshots() []RecvSnapshot {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]RecvSnapshot(nil), b.snapshots...)
}

// Hits returns a copy of every hit event received so far.
func (b *Bot) Hits() []protocol.Hit {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]protocol.Hit(nil), b.hits...)
}

// Close shuts the bot's connection down.
func (b *Bot) Close() { b.conn.Close(websocket.StatusNormalClosure, "") }
