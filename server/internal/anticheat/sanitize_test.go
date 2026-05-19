package anticheat

import (
	"testing"

	"github.com/NeilP211/exfil/server/internal/protocol"
)

func TestSanitizeClampsMoveAxesToSign(t *testing.T) {
	cases := []struct {
		in, want int8
	}{
		{0, 0}, {1, 1}, {-1, -1}, {127, 1}, {-128, -1}, {50, 1}, {-7, -1},
	}
	for _, c := range cases {
		got := SanitizeInput(protocol.Input{MoveX: c.in, MoveY: c.in})
		if got.MoveX != c.want || got.MoveY != c.want {
			t.Errorf("axis %d: want %d, got x=%d y=%d", c.in, c.want, got.MoveX, got.MoveY)
		}
	}
}

func TestSanitizePreservesSeq(t *testing.T) {
	got := SanitizeInput(protocol.Input{Seq: 4242, MoveX: 99, MoveY: 0})
	if got.Seq != 4242 {
		t.Fatalf("sanitisation must preserve the sequence number, got %d", got.Seq)
	}
}
