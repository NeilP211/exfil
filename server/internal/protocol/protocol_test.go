package protocol

import "testing"

func TestEncodeDecodeHello(t *testing.T) {
	b := EncodeHello()
	v, err := DecodeHello(b)
	if err != nil || v != ProtocolVersion {
		t.Fatalf("hello round-trip: v=%d err=%v", v, err)
	}
}

func TestEncodeDecodeInput(t *testing.T) {
	b := EncodeInput(Input{Seq: 4242, MoveX: 1, MoveY: -1})
	got, err := DecodeInput(b)
	if err != nil || got.Seq != 4242 || got.MoveX != 1 || got.MoveY != -1 {
		t.Fatalf("input round-trip: %+v err=%v", got, err)
	}
}

func TestEncodeDecodeSnapshot(t *testing.T) {
	snap := Snapshot{
		Tick:   99,
		AckSeq: 7,
		Players: []SnapPlayer{
			{Slot: 0, PosX: 100, PosY: -200, Health: 100},
			{Slot: 3, PosX: 5, PosY: 6, Health: 42},
		},
	}
	got, err := DecodeSnapshot(EncodeSnapshot(snap))
	if err != nil {
		t.Fatalf("decode err: %v", err)
	}
	if got.Tick != 99 || got.AckSeq != 7 || len(got.Players) != 2 {
		t.Fatalf("snapshot header wrong: %+v", got)
	}
	if got.Players[1] != snap.Players[1] {
		t.Fatalf("player record wrong: %+v", got.Players[1])
	}
}

func TestDecodeRejectsWrongType(t *testing.T) {
	if _, err := DecodeInput([]byte{0x99}); err == nil {
		t.Fatal("expected error on wrong message type")
	}
}

func TestMessageTypeOf(t *testing.T) {
	if MessageTypeOf(EncodeHello()) != TypeHello {
		t.Fatal("MessageTypeOf misread Hello")
	}
	if MessageTypeOf(nil) != TypeInvalid {
		t.Fatal("MessageTypeOf should report invalid for empty input")
	}
}
