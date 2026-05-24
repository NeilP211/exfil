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

func TestEncodeDecodeSnapshotAck(t *testing.T) {
	b := EncodeSnapshotAck(777)
	tick, err := DecodeSnapshotAck(b)
	if err != nil || tick != 777 {
		t.Fatalf("snapshot-ack round-trip: tick=%d err=%v", tick, err)
	}
}

func TestEncodeDecodeShoot(t *testing.T) {
	got, err := DecodeShoot(EncodeShoot(Shoot{Seq: 8, ViewTick: 100, AimX: 65536, AimY: -65536, Weapon: 3}))
	if err != nil || got.Seq != 8 || got.ViewTick != 100 || got.AimX != 65536 || got.AimY != -65536 || got.Weapon != 3 {
		t.Fatalf("shoot round-trip: %+v err=%v", got, err)
	}
}

func TestEncodeDecodeHit(t *testing.T) {
	got, err := DecodeHit(EncodeHit(Hit{Shooter: 1, Target: 4, Damage: 25, TargetHealth: 75}))
	if err != nil || got != (Hit{Shooter: 1, Target: 4, Damage: 25, TargetHealth: 75}) {
		t.Fatalf("hit round-trip: %+v err=%v", got, err)
	}
}

func TestEncodeDecodePickup(t *testing.T) {
	got, err := DecodePickup(EncodePickup(Pickup{Seq: 12, ItemID: 7}))
	if err != nil || got.Seq != 12 || got.ItemID != 7 {
		t.Fatalf("pickup round-trip: %+v err=%v", got, err)
	}
}

func TestEncodeDecodeLootState(t *testing.T) {
	ls := LootState{Items: []LootEntry{
		{ID: 1, Type: 2, PosX: 100, PosY: -50},
		{ID: 9, Type: 1, PosX: 7, PosY: 8},
	}}
	got, err := DecodeLootState(EncodeLootState(ls))
	if err != nil || len(got.Items) != 2 || got.Items[1] != ls.Items[1] {
		t.Fatalf("loot-state round-trip: %+v err=%v", got, err)
	}
}

func TestEncodeDecodeInventoryState(t *testing.T) {
	is := InventoryState{Items: []uint8{1, 3, 3, 2}}
	got, err := DecodeInventoryState(EncodeInventoryState(is))
	if err != nil || len(got.Items) != 4 || got.Items[2] != 3 {
		t.Fatalf("inventory-state round-trip: %+v err=%v", got, err)
	}
}

func TestEncodeDecodeDeltaSnapshot(t *testing.T) {
	d := DeltaSnapshot{
		Tick:         50,
		AckSeq:       9,
		BaselineTick: 40,
		Changed:      []SnapPlayer{{Slot: 1, PosX: 10, PosY: 20, Health: 90}},
		Removed:      []uint8{3, 5},
	}
	got, err := DecodeDeltaSnapshot(EncodeDeltaSnapshot(d))
	if err != nil {
		t.Fatalf("decode err: %v", err)
	}
	if got.Tick != 50 || got.AckSeq != 9 || got.BaselineTick != 40 {
		t.Fatalf("header wrong: %+v", got)
	}
	if len(got.Changed) != 1 || got.Changed[0] != d.Changed[0] {
		t.Fatalf("changed wrong: %+v", got.Changed)
	}
	if len(got.Removed) != 2 || got.Removed[0] != 3 || got.Removed[1] != 5 {
		t.Fatalf("removed wrong: %+v", got.Removed)
	}
}

func TestEncodeDecodeScavState(t *testing.T) {
	ss := ScavState{Scavs: []ScavEntry{
		{ID: 1, PosX: 100, PosY: -50, Health: 50, Heading: 0},
		{ID: 4, PosX: 7, PosY: 8, Health: 25, Heading: 200},
	}}
	got, err := DecodeScavState(EncodeScavState(ss))
	if err != nil || len(got.Scavs) != 2 || got.Scavs[1] != ss.Scavs[1] {
		t.Fatalf("scav-state round-trip: %+v err=%v", got, err)
	}
	if got.Scavs[1].Heading != 200 {
		t.Fatalf("scav heading lost: %+v", got.Scavs[1])
	}
}

func TestEncodeDecodeShotEvents(t *testing.T) {
	se := ShotEvents{Shots: []ShotEvent{
		{FromX: 10, FromY: 20, ToX: 30, ToY: -40, ShooterKind: ShooterPlayer},
		{FromX: -1, FromY: 2, ToX: 3, ToY: 4, ShooterKind: ShooterScav},
	}}
	got, err := DecodeShotEvents(EncodeShotEvents(se))
	if err != nil {
		t.Fatalf("decode err: %v", err)
	}
	if len(got.Shots) != 2 || got.Shots[0] != se.Shots[0] || got.Shots[1] != se.Shots[1] {
		t.Fatalf("shot-events round-trip: %+v", got)
	}
}
