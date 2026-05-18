// Package protocol implements the Exfil binary wire protocol.
// See protocol/PROTOCOL.md. It MUST match the Rust codec.
package protocol

import (
	"encoding/binary"
	"errors"
)

const ProtocolVersion uint8 = 1

const (
	TypeInvalid  uint8 = 0x00
	TypeHello    uint8 = 0x01
	TypeWelcome  uint8 = 0x02
	TypeInput    uint8 = 0x10
	TypeSnapshot uint8 = 0x20
)

var errBadMessage = errors.New("protocol: malformed message")

// MessageTypeOf returns the type byte of a frame, or TypeInvalid if empty.
func MessageTypeOf(b []byte) uint8 {
	if len(b) == 0 {
		return TypeInvalid
	}
	return b[0]
}

// --- Hello ---

func EncodeHello() []byte { return []byte{TypeHello, ProtocolVersion} }

func DecodeHello(b []byte) (uint8, error) {
	if len(b) != 2 || b[0] != TypeHello {
		return 0, errBadMessage
	}
	return b[1], nil
}

// --- Welcome ---

func EncodeWelcome(slot uint8, tick uint32) []byte {
	b := make([]byte, 6)
	b[0] = TypeWelcome
	b[1] = slot
	binary.LittleEndian.PutUint32(b[2:], tick)
	return b
}

func DecodeWelcome(b []byte) (slot uint8, tick uint32, err error) {
	if len(b) != 6 || b[0] != TypeWelcome {
		return 0, 0, errBadMessage
	}
	return b[1], binary.LittleEndian.Uint32(b[2:]), nil
}

// --- Input ---

// Input is a client input message.
type Input struct {
	Seq   uint32
	MoveX int8
	MoveY int8
}

func EncodeInput(in Input) []byte {
	b := make([]byte, 7)
	b[0] = TypeInput
	binary.LittleEndian.PutUint32(b[1:], in.Seq)
	b[5] = byte(in.MoveX)
	b[6] = byte(in.MoveY)
	return b
}

func DecodeInput(b []byte) (Input, error) {
	if len(b) != 7 || b[0] != TypeInput {
		return Input{}, errBadMessage
	}
	return Input{
		Seq:   binary.LittleEndian.Uint32(b[1:]),
		MoveX: int8(b[5]),
		MoveY: int8(b[6]),
	}, nil
}

// --- Snapshot ---

// SnapPlayer is one player record inside a Snapshot.
type SnapPlayer struct {
	Slot   uint8
	PosX   int32
	PosY   int32
	Health int32
}

// Snapshot is a full server-to-client world snapshot.
type Snapshot struct {
	Tick    uint32
	AckSeq  uint32
	Players []SnapPlayer
}

func EncodeSnapshot(s Snapshot) []byte {
	b := make([]byte, 10+13*len(s.Players))
	b[0] = TypeSnapshot
	binary.LittleEndian.PutUint32(b[1:], s.Tick)
	binary.LittleEndian.PutUint32(b[5:], s.AckSeq)
	b[9] = uint8(len(s.Players))
	off := 10
	for _, p := range s.Players {
		b[off] = p.Slot
		binary.LittleEndian.PutUint32(b[off+1:], uint32(p.PosX))
		binary.LittleEndian.PutUint32(b[off+5:], uint32(p.PosY))
		binary.LittleEndian.PutUint32(b[off+9:], uint32(p.Health))
		off += 13
	}
	return b
}

func DecodeSnapshot(b []byte) (Snapshot, error) {
	if len(b) < 10 || b[0] != TypeSnapshot {
		return Snapshot{}, errBadMessage
	}
	count := int(b[9])
	if len(b) != 10+13*count {
		return Snapshot{}, errBadMessage
	}
	s := Snapshot{
		Tick:    binary.LittleEndian.Uint32(b[1:]),
		AckSeq:  binary.LittleEndian.Uint32(b[5:]),
		Players: make([]SnapPlayer, count),
	}
	off := 10
	for i := 0; i < count; i++ {
		s.Players[i] = SnapPlayer{
			Slot:   b[off],
			PosX:   int32(binary.LittleEndian.Uint32(b[off+1:])),
			PosY:   int32(binary.LittleEndian.Uint32(b[off+5:])),
			Health: int32(binary.LittleEndian.Uint32(b[off+9:])),
		}
		off += 13
	}
	return s, nil
}
