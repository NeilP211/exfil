// Package protocol implements the Exfil binary wire protocol.
// See protocol/PROTOCOL.md. It MUST match the Rust codec.
package protocol

import (
	"encoding/binary"
	"errors"
)

const ProtocolVersion uint8 = 1

const (
	TypeInvalid        uint8 = 0x00
	TypeHello          uint8 = 0x01
	TypeWelcome        uint8 = 0x02
	TypeInput          uint8 = 0x10
	TypeSnapshotAck    uint8 = 0x11
	TypeShoot          uint8 = 0x12
	TypePickup         uint8 = 0x13
	TypeSnapshot       uint8 = 0x20
	TypeDeltaSnapshot  uint8 = 0x21
	TypeHit            uint8 = 0x22
	TypeLootState      uint8 = 0x23
	TypeInventoryState uint8 = 0x24
	TypeScavState      uint8 = 0x25
	TypeShotEvents     uint8 = 0x26
	TypeExtracting     uint8 = 0x27
)

// ShooterKind tags who fired a shot in a ShotEvents message.
const (
	ShooterPlayer uint8 = 0
	ShooterScav   uint8 = 1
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

// --- SnapshotAck ---

func EncodeSnapshotAck(tick uint32) []byte {
	b := make([]byte, 5)
	b[0] = TypeSnapshotAck
	binary.LittleEndian.PutUint32(b[1:], tick)
	return b
}

func DecodeSnapshotAck(b []byte) (uint32, error) {
	if len(b) != 5 || b[0] != TypeSnapshotAck {
		return 0, errBadMessage
	}
	return binary.LittleEndian.Uint32(b[1:]), nil
}

// --- Shoot ---

// Shoot is a client's fire request. Weapon selects the loadout slot (0–3).
type Shoot struct {
	Seq      uint32
	ViewTick uint32
	AimX     int32
	AimY     int32
	Weapon   uint8
}

func EncodeShoot(s Shoot) []byte {
	b := make([]byte, 18)
	b[0] = TypeShoot
	binary.LittleEndian.PutUint32(b[1:], s.Seq)
	binary.LittleEndian.PutUint32(b[5:], s.ViewTick)
	binary.LittleEndian.PutUint32(b[9:], uint32(s.AimX))
	binary.LittleEndian.PutUint32(b[13:], uint32(s.AimY))
	b[17] = s.Weapon
	return b
}

func DecodeShoot(b []byte) (Shoot, error) {
	if len(b) != 18 || b[0] != TypeShoot {
		return Shoot{}, errBadMessage
	}
	return Shoot{
		Seq:      binary.LittleEndian.Uint32(b[1:]),
		ViewTick: binary.LittleEndian.Uint32(b[5:]),
		AimX:     int32(binary.LittleEndian.Uint32(b[9:])),
		AimY:     int32(binary.LittleEndian.Uint32(b[13:])),
		Weapon:   b[17],
	}, nil
}

// --- Extracting ---

// ExtractionState is the server's per-client extraction progress while the
// player stands in an open extraction zone. Progress is 0..255 (fraction of the
// hold complete); Done is 1 once the player has fully extracted.
type ExtractionState struct {
	Progress uint8
	Done     uint8
}

func EncodeExtractionState(e ExtractionState) []byte {
	return []byte{TypeExtracting, e.Progress, e.Done}
}

func DecodeExtractionState(b []byte) (ExtractionState, error) {
	if len(b) != 3 || b[0] != TypeExtracting {
		return ExtractionState{}, errBadMessage
	}
	return ExtractionState{Progress: b[1], Done: b[2]}, nil
}

// --- Hit ---

// Hit is the server's authoritative outcome of a validated shot.
type Hit struct {
	Shooter      uint8
	Target       uint8
	Damage       int32
	TargetHealth int32
}

func EncodeHit(h Hit) []byte {
	b := make([]byte, 11)
	b[0] = TypeHit
	b[1] = h.Shooter
	b[2] = h.Target
	binary.LittleEndian.PutUint32(b[3:], uint32(h.Damage))
	binary.LittleEndian.PutUint32(b[7:], uint32(h.TargetHealth))
	return b
}

func DecodeHit(b []byte) (Hit, error) {
	if len(b) != 11 || b[0] != TypeHit {
		return Hit{}, errBadMessage
	}
	return Hit{
		Shooter:      b[1],
		Target:       b[2],
		Damage:       int32(binary.LittleEndian.Uint32(b[3:])),
		TargetHealth: int32(binary.LittleEndian.Uint32(b[7:])),
	}, nil
}

// --- DeltaSnapshot ---

// DeltaSnapshot is a snapshot expressed as changes against a baseline world.
type DeltaSnapshot struct {
	Tick         uint32
	AckSeq       uint32
	BaselineTick uint32
	Changed      []SnapPlayer
	Removed      []uint8
}

func EncodeDeltaSnapshot(d DeltaSnapshot) []byte {
	b := make([]byte, 14+13*len(d.Changed)+1+len(d.Removed))
	b[0] = TypeDeltaSnapshot
	binary.LittleEndian.PutUint32(b[1:], d.Tick)
	binary.LittleEndian.PutUint32(b[5:], d.AckSeq)
	binary.LittleEndian.PutUint32(b[9:], d.BaselineTick)
	b[13] = uint8(len(d.Changed))
	off := 14
	for _, p := range d.Changed {
		b[off] = p.Slot
		binary.LittleEndian.PutUint32(b[off+1:], uint32(p.PosX))
		binary.LittleEndian.PutUint32(b[off+5:], uint32(p.PosY))
		binary.LittleEndian.PutUint32(b[off+9:], uint32(p.Health))
		off += 13
	}
	b[off] = uint8(len(d.Removed))
	off++
	for _, slot := range d.Removed {
		b[off] = slot
		off++
	}
	return b
}

// --- Pickup ---

// Pickup is a client's request to take a loot item.
type Pickup struct {
	Seq    uint32
	ItemID uint32
}

func EncodePickup(p Pickup) []byte {
	b := make([]byte, 9)
	b[0] = TypePickup
	binary.LittleEndian.PutUint32(b[1:], p.Seq)
	binary.LittleEndian.PutUint32(b[5:], p.ItemID)
	return b
}

func DecodePickup(b []byte) (Pickup, error) {
	if len(b) != 9 || b[0] != TypePickup {
		return Pickup{}, errBadMessage
	}
	return Pickup{
		Seq:    binary.LittleEndian.Uint32(b[1:]),
		ItemID: binary.LittleEndian.Uint32(b[5:]),
	}, nil
}

// --- LootState ---

// LootEntry is one loot item on the ground.
type LootEntry struct {
	ID   uint32
	Type uint8
	PosX int32
	PosY int32
}

// LootState lists all loot still on the ground.
type LootState struct {
	Items []LootEntry
}

func EncodeLootState(s LootState) []byte {
	b := make([]byte, 2+13*len(s.Items))
	b[0] = TypeLootState
	b[1] = uint8(len(s.Items))
	off := 2
	for _, it := range s.Items {
		binary.LittleEndian.PutUint32(b[off:], it.ID)
		b[off+4] = it.Type
		binary.LittleEndian.PutUint32(b[off+5:], uint32(it.PosX))
		binary.LittleEndian.PutUint32(b[off+9:], uint32(it.PosY))
		off += 13
	}
	return b
}

func DecodeLootState(b []byte) (LootState, error) {
	if len(b) < 2 || b[0] != TypeLootState {
		return LootState{}, errBadMessage
	}
	count := int(b[1])
	if len(b) != 2+13*count {
		return LootState{}, errBadMessage
	}
	s := LootState{Items: make([]LootEntry, count)}
	off := 2
	for i := 0; i < count; i++ {
		s.Items[i] = LootEntry{
			ID:   binary.LittleEndian.Uint32(b[off:]),
			Type: b[off+4],
			PosX: int32(binary.LittleEndian.Uint32(b[off+5:])),
			PosY: int32(binary.LittleEndian.Uint32(b[off+9:])),
		}
		off += 13
	}
	return s, nil
}

// --- InventoryState ---

// InventoryState lists the item types a player holds.
type InventoryState struct {
	Items []uint8
}

func EncodeInventoryState(s InventoryState) []byte {
	b := make([]byte, 2+len(s.Items))
	b[0] = TypeInventoryState
	b[1] = uint8(len(s.Items))
	copy(b[2:], s.Items)
	return b
}

func DecodeInventoryState(b []byte) (InventoryState, error) {
	if len(b) < 2 || b[0] != TypeInventoryState {
		return InventoryState{}, errBadMessage
	}
	count := int(b[1])
	if len(b) != 2+count {
		return InventoryState{}, errBadMessage
	}
	return InventoryState{Items: append([]uint8(nil), b[2:]...)}, nil
}

func DecodeDeltaSnapshot(b []byte) (DeltaSnapshot, error) {
	if len(b) < 14 || b[0] != TypeDeltaSnapshot {
		return DeltaSnapshot{}, errBadMessage
	}
	changedCount := int(b[13])
	off := 14 + 13*changedCount
	if len(b) < off+1 {
		return DeltaSnapshot{}, errBadMessage
	}
	removedCount := int(b[off])
	if len(b) != off+1+removedCount {
		return DeltaSnapshot{}, errBadMessage
	}
	d := DeltaSnapshot{
		Tick:         binary.LittleEndian.Uint32(b[1:]),
		AckSeq:       binary.LittleEndian.Uint32(b[5:]),
		BaselineTick: binary.LittleEndian.Uint32(b[9:]),
		Changed:      make([]SnapPlayer, changedCount),
		Removed:      make([]uint8, removedCount),
	}
	o := 14
	for i := 0; i < changedCount; i++ {
		d.Changed[i] = SnapPlayer{
			Slot:   b[o],
			PosX:   int32(binary.LittleEndian.Uint32(b[o+1:])),
			PosY:   int32(binary.LittleEndian.Uint32(b[o+5:])),
			Health: int32(binary.LittleEndian.Uint32(b[o+9:])),
		}
		o += 13
	}
	o = off + 1
	for i := 0; i < removedCount; i++ {
		d.Removed[i] = b[o]
		o++
	}
	return d, nil
}

// --- ScavState ---

// ScavEntry is one living AI scav. Heading is the scav's facing angle quantized
// to 0..255 (↦ 0..2π), used for the facing indicator client-side.
type ScavEntry struct {
	ID      uint32
	PosX    int32
	PosY    int32
	Health  int32
	Heading uint8
}

// ScavState lists the living scavs.
type ScavState struct {
	Scavs []ScavEntry
}

// scavEntrySize is the wire size of one ScavEntry: id(4)+posX(4)+posY(4)+health(4)+heading(1).
const scavEntrySize = 17

func EncodeScavState(s ScavState) []byte {
	b := make([]byte, 2+scavEntrySize*len(s.Scavs))
	b[0] = TypeScavState
	b[1] = uint8(len(s.Scavs))
	off := 2
	for _, e := range s.Scavs {
		binary.LittleEndian.PutUint32(b[off:], e.ID)
		binary.LittleEndian.PutUint32(b[off+4:], uint32(e.PosX))
		binary.LittleEndian.PutUint32(b[off+8:], uint32(e.PosY))
		binary.LittleEndian.PutUint32(b[off+12:], uint32(e.Health))
		b[off+16] = e.Heading
		off += scavEntrySize
	}
	return b
}

func DecodeScavState(b []byte) (ScavState, error) {
	if len(b) < 2 || b[0] != TypeScavState {
		return ScavState{}, errBadMessage
	}
	count := int(b[1])
	if len(b) != 2+scavEntrySize*count {
		return ScavState{}, errBadMessage
	}
	s := ScavState{Scavs: make([]ScavEntry, count)}
	off := 2
	for i := 0; i < count; i++ {
		s.Scavs[i] = ScavEntry{
			ID:      binary.LittleEndian.Uint32(b[off:]),
			PosX:    int32(binary.LittleEndian.Uint32(b[off+4:])),
			PosY:    int32(binary.LittleEndian.Uint32(b[off+8:])),
			Health:  int32(binary.LittleEndian.Uint32(b[off+12:])),
			Heading: b[off+16],
		}
		off += scavEntrySize
	}
	return s, nil
}

// --- ShotEvents ---

// ShotEvent is one shot fired this broadcast tick (a player's or a scav's),
// in raw Q16.16 world coordinates. Carried so all clients can render tracers
// and muzzle flashes, including misses.
type ShotEvent struct {
	FromX       int32
	FromY       int32
	ToX         int32
	ToY         int32
	ShooterKind uint8
}

// ShotEvents lists the shots fired since the last broadcast.
type ShotEvents struct {
	Shots []ShotEvent
}

// shotEventSize is the wire size of one ShotEvent: from(8)+to(8)+kind(1).
const shotEventSize = 17

func EncodeShotEvents(s ShotEvents) []byte {
	b := make([]byte, 2+shotEventSize*len(s.Shots))
	b[0] = TypeShotEvents
	b[1] = uint8(len(s.Shots))
	off := 2
	for _, e := range s.Shots {
		binary.LittleEndian.PutUint32(b[off:], uint32(e.FromX))
		binary.LittleEndian.PutUint32(b[off+4:], uint32(e.FromY))
		binary.LittleEndian.PutUint32(b[off+8:], uint32(e.ToX))
		binary.LittleEndian.PutUint32(b[off+12:], uint32(e.ToY))
		b[off+16] = e.ShooterKind
		off += shotEventSize
	}
	return b
}

func DecodeShotEvents(b []byte) (ShotEvents, error) {
	if len(b) < 2 || b[0] != TypeShotEvents {
		return ShotEvents{}, errBadMessage
	}
	count := int(b[1])
	if len(b) != 2+shotEventSize*count {
		return ShotEvents{}, errBadMessage
	}
	s := ShotEvents{Shots: make([]ShotEvent, count)}
	off := 2
	for i := 0; i < count; i++ {
		s.Shots[i] = ShotEvent{
			FromX:       int32(binary.LittleEndian.Uint32(b[off:])),
			FromY:       int32(binary.LittleEndian.Uint32(b[off+4:])),
			ToX:         int32(binary.LittleEndian.Uint32(b[off+8:])),
			ToY:         int32(binary.LittleEndian.Uint32(b[off+12:])),
			ShooterKind: b[off+16],
		}
		off += shotEventSize
	}
	return s, nil
}
