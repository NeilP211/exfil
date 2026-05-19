package anticheat

import "github.com/NeilP211/exfil/server/internal/protocol"

// sign reduces any int8 to -1, 0, or +1.
func sign(v int8) int8 {
	switch {
	case v > 0:
		return 1
	case v < 0:
		return -1
	default:
		return 0
	}
}

// SanitizeInput forces an input's move axes into the {-1, 0, +1} range the
// simulation contract requires, defending against a client that sends
// out-of-range axis values. The sequence number is preserved.
func SanitizeInput(in protocol.Input) protocol.Input {
	return protocol.Input{
		Seq:   in.Seq,
		MoveX: sign(in.MoveX),
		MoveY: sign(in.MoveY),
	}
}
