// Command gen-protocol-corpus prints the protocol conformance corpus as JSON.
// The Go codec is the source of truth; the Rust codec is tested against it.
package main

import (
	"encoding/hex"
	"encoding/json"
	"os"

	"github.com/NeilP211/exfil/server/internal/protocol"
)

func main() {
	snap := protocol.Snapshot{
		Tick:   99,
		AckSeq: 7,
		Players: []protocol.SnapPlayer{
			{Slot: 0, PosX: 100, PosY: -200, Health: 100},
		},
	}
	corpus := map[string]any{
		"version": protocol.ProtocolVersion,
		"hello":   map[string]any{"hex": hex.EncodeToString(protocol.EncodeHello())},
		"welcome": map[string]any{
			"slot": 2, "tick": 99,
			"hex": hex.EncodeToString(protocol.EncodeWelcome(2, 99)),
		},
		"input": map[string]any{
			"seq": 4242, "move_x": 1, "move_y": -1,
			"hex": hex.EncodeToString(protocol.EncodeInput(
				protocol.Input{Seq: 4242, MoveX: 1, MoveY: -1})),
		},
		"snapshot": map[string]any{
			"tick": 99, "ack_seq": 7, "players": snap.Players,
			"hex": hex.EncodeToString(protocol.EncodeSnapshot(snap)),
		},
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(corpus); err != nil {
		panic(err)
	}
}
