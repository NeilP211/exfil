package sim

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/NeilP211/exfil/server/internal/fixedp"
)

type simTrace struct {
	Seed   uint64      `json:"seed"`
	Ticks  int         `json:"ticks"`
	Spawns [][2]int32  `json:"spawns"`
	Frames [][][2]int8 `json:"frames"`
	Hashes []uint64    `json:"hashes"`
}

// TestGoSimMatchesRustTrace replays the Rust-generated corpus through the Go
// simulation and asserts identical per-tick world hashes. The corpus spawns
// players adjacent to walls, so this also proves cross-language wall-collision
// agreement.
func TestGoSimMatchesRustTrace(t *testing.T) {
	p := filepath.Join("..", "..", "..", "protocol", "corpus", "sim_trace.json")
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read sim trace: %v", err)
	}
	var tr simTrace
	if err := json.Unmarshal(raw, &tr); err != nil {
		t.Fatalf("parse trace: %v", err)
	}

	w := NewWorld()
	for s, sp := range tr.Spawns {
		w.Players[s] = PlayerState{
			Occupied: true,
			PosX:     fixedp.FromInt(sp[0]),
			PosY:     fixedp.FromInt(sp[1]),
			Health:   100,
		}
	}
	for i, frame := range tr.Frames {
		var inputs [MaxPlayers]PlayerInput
		for s := 0; s < MaxPlayers; s++ {
			inputs[s] = PlayerInput{MoveX: frame[s][0], MoveY: frame[s][1]}
		}
		Step(&w, &inputs)
		if got := HashWorld(&w); got != tr.Hashes[i] {
			t.Fatalf("tick %d: Go hash %d != Rust hash %d", i, got, tr.Hashes[i])
		}
	}
}
