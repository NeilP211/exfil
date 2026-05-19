# Exfil — Plan 2 of 4: Client Prediction & Netcode

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build the client-side netcode (prediction, reconciliation, interpolation) and the server-side bandwidth/fairness systems (delta-compressed snapshots, interest management, lag-compensated hit registration) on top of Plan 1's deterministic core.

**Architecture:** A new `exfil-client` Rust crate predicts the local player by reusing the deterministic `sim` crate, buffers unacked inputs, and reconciles against authoritative snapshots by replaying them. The server gains per-client delta snapshots (diff vs the last acked world), radius-based interest filtering, a world-state ring buffer, and ray-vs-circle lag-compensated shooting. Movement stays cross-language deterministic; hit-detection geometry is server-only (Go) and never needs a Rust mirror.

**Tech Stack:** Rust (`exfil-client`, `exfil-protocol`, `exfil-sim`), Go (`server`), custom binary protocol extensions.

**Scope:** Phases 5–10 of 17. Builds directly on Plan 1 (`2026-05-18-exfil-core-server.md`). Plans 3–4 are written after this completes.

**Conventions (all tasks):** Commit directly to `main`, descriptive messages, no `Co-Authored-By` trailer, never `--no-verify`; if a commit fails on GPG signing retry with `git -c commit.gpgsign=false commit ...`. Follow TDD: failing test first, confirm it fails, implement, confirm it passes, commit. After each phase run the full suite (`cargo test --workspace`, `cargo clippy --workspace -- -D warnings`, `cd server && go vet ./... && go test -race ./...`) and `git push origin main`.

---

## Phase 5: Client Prediction

A new `exfil-client` crate predicts the local player immediately, before the server confirms.

### Task 5.1: Scaffold the `exfil-client` crate

**Files:**
- Modify: `Cargo.toml`
- Create: `client/Cargo.toml`
- Create: `client/src/lib.rs`

- [ ] **Step 1: Add the crate to the workspace**

In root `Cargo.toml`, change the members line to:
```toml
members = ["sim", "protocol-rs", "client"]
```

- [ ] **Step 2: Create the crate manifest**

`client/Cargo.toml`:
```toml
[package]
name = "exfil-client"
version = "0.1.0"
edition.workspace = true

[lib]
crate-type = ["lib"]

[dependencies]
exfil-sim = { path = "../sim" }
exfil-protocol = { path = "../protocol-rs" }
```

- [ ] **Step 3: Create the lib root**

`client/src/lib.rs`:
```rust
//! Exfil client netcode: prediction, reconciliation, interpolation.
//! Reuses the deterministic `exfil-sim` core so client prediction and the
//! authoritative server agree.
```

- [ ] **Step 4: Verify it builds**

Run: `cargo build -p exfil-client`
Expected: `Finished`.

- [ ] **Step 5: Commit**

```bash
git add Cargo.toml client/
git commit -m "Scaffold exfil-client crate"
```

### Task 5.2: World/snapshot conversion helper

The client receives `protocol::Snapshot` but predicts on `sim::WorldState`. This helper bridges them.

**Files:**
- Create: `client/src/net.rs`
- Modify: `client/src/lib.rs`

- [ ] **Step 1: Write the failing test**

`client/src/net.rs`:
```rust
//! Conversions between wire types and simulation types.

#[cfg(test)]
mod tests {
    use super::*;
    use exfil_protocol::{SnapPlayer, Snapshot};
    use exfil_sim::fixed::Fixed;

    #[test]
    fn snapshot_becomes_world() {
        let snap = Snapshot {
            tick: 12,
            ack_seq: 3,
            players: vec![SnapPlayer { slot: 2, pos_x: 100, pos_y: 200, health: 80 }],
        };
        let w = world_from_snapshot(&snap);
        assert_eq!(w.tick, 12);
        assert!(w.players[2].occupied);
        assert_eq!(w.players[2].pos_x, Fixed(100));
        assert_eq!(w.players[2].pos_y, Fixed(200));
        assert_eq!(w.players[2].health, 80);
        assert!(!w.players[0].occupied);
    }
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `cargo test -p exfil-client net`
Expected: FAIL — `cannot find function world_from_snapshot`.

- [ ] **Step 3: Implement the conversion**

Prepend to `client/src/net.rs`:
```rust
use exfil_protocol::Snapshot;
use exfil_sim::fixed::Fixed;
use exfil_sim::world::WorldState;

/// Rebuild a full `WorldState` from a (full) wire snapshot. Slots not listed
/// in the snapshot are left unoccupied.
pub fn world_from_snapshot(snap: &Snapshot) -> WorldState {
    let mut w = WorldState::new();
    w.tick = snap.tick;
    for p in &snap.players {
        let slot = p.slot as usize;
        w.players[slot].occupied = true;
        w.players[slot].pos_x = Fixed(p.pos_x);
        w.players[slot].pos_y = Fixed(p.pos_y);
        w.players[slot].health = p.health;
    }
    w
}
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `cargo test -p exfil-client net`
Expected: PASS.

- [ ] **Step 5: Wire in**

Add to `client/src/lib.rs`:
```rust
pub mod net;
```

- [ ] **Step 6: Commit**

```bash
git add client/src/net.rs client/src/lib.rs
git commit -m "Add snapshot-to-world conversion helper"
```

### Task 5.3: The Predictor — local prediction with input sequencing

**Files:**
- Create: `client/src/predict.rs`
- Modify: `client/src/lib.rs`

- [ ] **Step 1: Write the failing test**

`client/src/predict.rs`:
```rust
//! Client-side prediction and reconciliation.

#[cfg(test)]
mod tests {
    use super::*;
    use exfil_sim::world::{PlayerInput, WorldState};

    fn world_with_local() -> WorldState {
        let mut w = WorldState::new();
        w.spawn(0);
        w
    }

    #[test]
    fn predictor_starts_at_spawn() {
        let p = Predictor::new(0, world_with_local());
        assert_eq!(p.local().pos_x, world_with_local().players[0].pos_x);
        assert_eq!(p.pending_len(), 0);
    }

    #[test]
    fn predict_assigns_increasing_sequence_numbers() {
        let mut p = Predictor::new(0, world_with_local());
        let s1 = p.predict(PlayerInput { move_x: 1, move_y: 0 });
        let s2 = p.predict(PlayerInput { move_x: 1, move_y: 0 });
        assert_eq!(s2, s1 + 1);
        assert_eq!(p.pending_len(), 2);
    }

    #[test]
    fn predicting_movement_advances_local_player() {
        let mut p = Predictor::new(0, world_with_local());
        let start = p.local().pos_x;
        p.predict(PlayerInput { move_x: 1, move_y: 0 });
        assert!(p.local().pos_x > start);
    }

    #[test]
    fn prediction_matches_the_simulation() {
        // Predicting N inputs must equal running the sim directly.
        let mut p = Predictor::new(0, world_with_local());
        let mut w = world_with_local();
        let input = PlayerInput { move_x: 1, move_y: 1 };
        for _ in 0..50 {
            p.predict(input);
            let mut inputs = [PlayerInput::default(); exfil_sim::world::MAX_PLAYERS];
            inputs[0] = input;
            exfil_sim::step::step(&mut w, &inputs);
        }
        assert_eq!(p.local().pos_x, w.players[0].pos_x);
        assert_eq!(p.local().pos_y, w.players[0].pos_y);
    }
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `cargo test -p exfil-client predict`
Expected: FAIL — `cannot find type Predictor`.

- [ ] **Step 3: Implement the Predictor**

Prepend to `client/src/predict.rs`:
```rust
use exfil_sim::step::step;
use exfil_sim::world::{PlayerInput, PlayerState, WorldState, MAX_PLAYERS};

/// One unacknowledged input awaiting server confirmation.
#[derive(Clone, Copy, Debug)]
struct Pending {
    seq: u32,
    input: PlayerInput,
}

/// Predicts the local player by applying inputs immediately and reusing the
/// deterministic simulation, while buffering inputs until the server acks them.
pub struct Predictor {
    local_slot: usize,
    predicted: WorldState,
    pending: Vec<Pending>,
    next_seq: u32,
}

impl Predictor {
    /// Create a predictor for `local_slot`, seeded with an initial world.
    pub fn new(local_slot: usize, initial: WorldState) -> Self {
        Predictor { local_slot, predicted: initial, pending: Vec::new(), next_seq: 1 }
    }

    /// Apply a local input immediately to the predicted world, buffer it for
    /// later reconciliation, and return its sequence number.
    pub fn predict(&mut self, input: PlayerInput) -> u32 {
        let seq = self.next_seq;
        self.next_seq += 1;
        self.pending.push(Pending { seq, input });
        self.step_local(input);
        seq
    }

    /// Step the predicted world applying `input` to the local slot only;
    /// remote slots receive no input this tick (their truth is the snapshot).
    fn step_local(&mut self, input: PlayerInput) {
        let mut inputs = [PlayerInput::default(); MAX_PLAYERS];
        inputs[self.local_slot] = input;
        step(&mut self.predicted, &inputs);
    }

    /// The current predicted state of the local player.
    pub fn local(&self) -> PlayerState {
        self.predicted.players[self.local_slot]
    }

    /// The current predicted world (local prediction + last-known remotes).
    pub fn predicted_world(&self) -> &WorldState {
        &self.predicted
    }

    /// Number of inputs still awaiting server acknowledgement.
    pub fn pending_len(&self) -> usize {
        self.pending.len()
    }

    /// The local player's slot.
    pub fn local_slot(&self) -> usize {
        self.local_slot
    }
}
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `cargo test -p exfil-client predict`
Expected: PASS (4 tests).

- [ ] **Step 5: Wire in**

Add to `client/src/lib.rs`:
```rust
pub mod predict;
```

- [ ] **Step 6: Run the workspace suite and commit**

Run: `cargo test --workspace` and `cargo clippy --workspace -- -D warnings` — both clean.

```bash
git add client/src/predict.rs client/src/lib.rs
git commit -m "Add client predictor with input sequencing"
git push origin main
```

---

## Phase 6: Server Reconciliation

The client corrects its prediction against authoritative snapshots by dropping acked inputs and replaying the rest.

### Task 6.1: Reconciliation — replay unacked inputs from authoritative state

**Files:**
- Modify: `client/src/predict.rs`

- [ ] **Step 1: Write the failing test**

Add to the `tests` module in `client/src/predict.rs`:
```rust
    #[test]
    fn reconcile_drops_acked_inputs() {
        let mut p = Predictor::new(0, world_with_local());
        for _ in 0..10 {
            p.predict(PlayerInput { move_x: 1, move_y: 0 });
        }
        // Server acked through seq 6: inputs 7..=10 remain pending.
        let auth = world_with_local();
        p.reconcile(&auth, 6);
        assert_eq!(p.pending_len(), 4);
    }

    #[test]
    fn perfect_prediction_needs_no_correction() {
        // The server applied exactly what the client predicted, so after
        // reconciling the correction distance is zero.
        let mut p = Predictor::new(0, world_with_local());
        let mut server = world_with_local();
        let input = PlayerInput { move_x: 1, move_y: 1 };
        for _ in 0..5 {
            p.predict(input);
            let mut inputs = [PlayerInput::default(); exfil_sim::world::MAX_PLAYERS];
            inputs[0] = input;
            exfil_sim::step::step(&mut server, &inputs);
        }
        // Server confirms all 5 inputs with its authoritative world.
        p.reconcile(&server, 5);
        assert_eq!(p.pending_len(), 0);
        assert_eq!(p.last_correction(), exfil_sim::fixed::Fixed(0));
        assert_eq!(p.local().pos_x, server.players[0].pos_x);
    }

    #[test]
    fn divergent_server_state_corrects_the_client() {
        let mut p = Predictor::new(0, world_with_local());
        for _ in 0..5 {
            p.predict(PlayerInput { move_x: 1, move_y: 0 });
        }
        // Server says the player never moved (e.g. inputs were lost).
        let auth = world_with_local();
        p.reconcile(&auth, 5);
        // All inputs acked, none replayed: local snaps back to spawn.
        assert_eq!(p.local().pos_x, auth.players[0].pos_x);
        assert!(p.last_correction() > exfil_sim::fixed::Fixed(0));
    }
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `cargo test -p exfil-client predict`
Expected: FAIL — `no method named reconcile` / `last_correction`.

- [ ] **Step 3: Implement reconciliation**

Add a `last_correction: Fixed` field to the `Predictor` struct (initialise it to `Fixed(0)` in `new`), import `Fixed` at the top of the file (`use exfil_sim::fixed::Fixed;`), and add these methods to the `impl Predictor` block:
```rust
    /// Reconcile against an authoritative world. Inputs at or before
    /// `acked_seq` are dropped; the rest are replayed from the authoritative
    /// local position. Records the correction distance for diagnostics.
    pub fn reconcile(&mut self, authoritative: &WorldState, acked_seq: u32) {
        let before = self.predicted.players[self.local_slot];

        // Adopt the authoritative world as the new prediction base.
        self.predicted = authoritative.clone();

        // Drop acked inputs (wrap-around aware: keep seq strictly newer).
        self.pending
            .retain(|p| (p.seq.wrapping_sub(acked_seq) as i32) > 0);

        // Replay the remaining unacked inputs from the corrected state.
        let replay: Vec<PlayerInput> = self.pending.iter().map(|p| p.input).collect();
        for input in replay {
            self.step_local(input);
        }

        let after = self.predicted.players[self.local_slot];
        self.last_correction = distance(before, after);
    }

    /// Distance the most recent reconcile moved the local player. Zero means
    /// prediction matched the server exactly.
    pub fn last_correction(&self) -> Fixed {
        self.last_correction
    }
```
Also add this free function at the end of the file (above the `tests` module):
```rust
/// Manhattan distance between two player positions, in Q16.16 units. Used as a
/// cheap, division-free prediction-error magnitude.
fn distance(a: PlayerState, b: PlayerState) -> Fixed {
    let dx = a.pos_x.0.wrapping_sub(b.pos_x.0).abs();
    let dy = a.pos_y.0.wrapping_sub(b.pos_y.0).abs();
    Fixed(dx.wrapping_add(dy))
}
```

- [ ] **Step 4: Run the tests to verify they pass**

Run: `cargo test -p exfil-client predict`
Expected: PASS (7 tests total in the module).

- [ ] **Step 5: Run the workspace suite and commit**

Run: `cargo test --workspace` and `cargo clippy --workspace -- -D warnings` — clean.

```bash
git add client/src/predict.rs
git commit -m "Add server reconciliation with unacked-input replay"
git push origin main
```

---

## Phase 7: Delta-Compressed Snapshots

The server diffs the world against each client's last acknowledged world and sends only what changed.

### Task 7.1: Protocol additions — SnapshotAck and DeltaSnapshot (Go)

**Files:**
- Modify: `protocol/PROTOCOL.md`
- Modify: `server/internal/protocol/protocol.go`
- Modify: `server/internal/protocol/protocol_test.go`

- [ ] **Step 1: Document the new messages**

Append to `protocol/PROTOCOL.md`:
```markdown

## SnapshotAck (0x11) — client -> server

`[type:u8=0x11][tick:u32]` — tells the server the newest snapshot tick the
client has fully received. The server uses it as the delta baseline.

## DeltaSnapshot (0x21) — server -> client

`[type:u8=0x21][tick:u32][ack_seq:u32][baseline_tick:u32][changed_count:u8]`
followed by `changed_count` player records (`[slot:u8][pos_x:i32][pos_y:i32]
[health:i32]`), then `[removed_count:u8]` followed by `removed_count` ×
`[slot:u8]`.

A player is "changed" if it is occupied now and either absent from the
baseline or different from it. A player is "removed" if it was occupied in the
baseline and is not occupied now. `baseline_tick = 0xFFFFFFFF` means the delta
is against the empty world (a full snapshot in delta form).
```

- [ ] **Step 2: Write the failing tests**

Add to `server/internal/protocol/protocol_test.go`:
```go
func TestEncodeDecodeSnapshotAck(t *testing.T) {
	b := EncodeSnapshotAck(777)
	tick, err := DecodeSnapshotAck(b)
	if err != nil || tick != 777 {
		t.Fatalf("snapshot-ack round-trip: tick=%d err=%v", tick, err)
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
```

- [ ] **Step 3: Run the tests to verify they fail**

Run: `cd server && go test ./internal/protocol/`
Expected: FAIL — `undefined: EncodeSnapshotAck`.

- [ ] **Step 4: Implement the new messages**

In `server/internal/protocol/protocol.go`, add `TypeSnapshotAck` and
`TypeDeltaSnapshot` to the type constants block:
```go
	TypeSnapshotAck  uint8 = 0x11
	TypeDeltaSnapshot uint8 = 0x21
```
Then append to the file:
```go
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
```

- [ ] **Step 5: Run the tests to verify they pass**

Run: `cd server && go test ./internal/protocol/`
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add protocol/PROTOCOL.md server/internal/protocol/
git commit -m "Add SnapshotAck and DeltaSnapshot protocol messages (Go)"
```

### Task 7.2: Snapshot delta diff/apply (Go)

**Files:**
- Create: `server/internal/delta/delta.go`
- Create: `server/internal/delta/delta_test.go`

- [ ] **Step 1: Write the failing tests**

`server/internal/delta/delta_test.go`:
```go
package delta

import (
	"testing"

	"github.com/NeilP211/exfil/server/internal/protocol"
	"github.com/NeilP211/exfil/server/internal/sim"
)

const noBaseline = 0xFFFFFFFF

func TestDiffApplyRoundTrip(t *testing.T) {
	base := sim.NewWorld()
	base.Spawn(0)
	base.Spawn(1)

	cur := base
	cur.Tick = base.Tick + 1
	cur.Players[0].PosX += 500 // player 0 moved
	cur.Players[1] = sim.PlayerState{} // player 1 left
	cur.Spawn(2)                       // player 2 joined

	d := Diff(&base, &cur, base.Tick)
	got := Apply(&base, d)
	if got != cur {
		t.Fatalf("round-trip mismatch:\n got %+v\nwant %+v", got, cur)
	}
}

func TestDiffOmitsUnchangedPlayers(t *testing.T) {
	base := sim.NewWorld()
	base.Spawn(0)
	base.Spawn(1)
	cur := base
	cur.Tick++
	cur.Players[0].PosX += 100 // only player 0 changed

	d := Diff(&base, &cur, base.Tick)
	if len(d.Changed) != 1 || d.Changed[0].Slot != 0 {
		t.Fatalf("want only player 0 changed, got %+v", d.Changed)
	}
	if len(d.Removed) != 0 {
		t.Fatalf("want no removals, got %+v", d.Removed)
	}
}

func TestApplyAgainstEmptyBaselineIsFullSnapshot(t *testing.T) {
	empty := sim.NewWorld()
	cur := sim.NewWorld()
	cur.Spawn(4)
	cur.Tick = 7

	d := Diff(&empty, &cur, noBaseline)
	got := Apply(&empty, d)
	if got != cur {
		t.Fatalf("full-snapshot delta mismatch: got %+v want %+v", got, cur)
	}
}
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `cd server && go test ./internal/delta/`
Expected: FAIL — `undefined: Diff`.

- [ ] **Step 3: Implement diff/apply**

`server/internal/delta/delta.go`:
```go
// Package delta computes and applies delta-compressed world snapshots.
package delta

import (
	"github.com/NeilP211/exfil/server/internal/protocol"
	"github.com/NeilP211/exfil/server/internal/sim"
)

func snapPlayer(slot int, p sim.PlayerState) protocol.SnapPlayer {
	return protocol.SnapPlayer{
		Slot:   uint8(slot),
		PosX:   int32(p.PosX),
		PosY:   int32(p.PosY),
		Health: p.Health,
	}
}

// Diff produces a DeltaSnapshot that turns `base` into `cur`. `baselineTick`
// is recorded in the delta so the client can confirm it has the right base.
func Diff(base, cur *sim.WorldState, baselineTick uint32) protocol.DeltaSnapshot {
	d := protocol.DeltaSnapshot{
		Tick:         cur.Tick,
		BaselineTick: baselineTick,
	}
	for slot := 0; slot < sim.MaxPlayers; slot++ {
		b := base.Players[slot]
		c := cur.Players[slot]
		switch {
		case c.Occupied && (!b.Occupied || b != c):
			d.Changed = append(d.Changed, snapPlayer(slot, c))
		case b.Occupied && !c.Occupied:
			d.Removed = append(d.Removed, uint8(slot))
		}
	}
	return d
}

// Apply reconstructs a full world by applying a delta to a baseline world.
func Apply(base *sim.WorldState, d protocol.DeltaSnapshot) sim.WorldState {
	w := *base
	w.Tick = d.Tick
	for _, p := range d.Changed {
		w.Players[p.Slot] = sim.PlayerState{
			Occupied: true,
			PosX:     sim.FixedFromWire(p.PosX),
			PosY:     sim.FixedFromWire(p.PosY),
			Health:   p.Health,
		}
	}
	for _, slot := range d.Removed {
		w.Players[slot] = sim.PlayerState{}
	}
	return w
}
```

- [ ] **Step 4: Add the `FixedFromWire` helper to the sim package**

`Apply` needs to convert a wire `int32` to `fixedp.Fixed`. Add to
`server/internal/sim/sim.go`, after the `Spawn` method:
```go
// FixedFromWire converts a raw wire int32 to a fixed-point value.
func FixedFromWire(v int32) fixedp.Fixed { return fixedp.Fixed(v) }
```

- [ ] **Step 5: Run the tests to verify they pass**

Run: `cd server && go test ./internal/delta/ ./internal/sim/`
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add server/internal/delta/ server/internal/sim/sim.go
git commit -m "Add snapshot delta diff/apply"
```

### Task 7.3: Per-connection delta encoder + SnapshotAck handling

**Files:**
- Create: `server/internal/delta/encoder.go`
- Create: `server/internal/delta/encoder_test.go`

- [ ] **Step 1: Write the failing tests**

`server/internal/delta/encoder_test.go`:
```go
package delta

import (
	"testing"

	"github.com/NeilP211/exfil/server/internal/protocol"
	"github.com/NeilP211/exfil/server/internal/sim"
)

func TestEncoderFirstSnapshotUsesEmptyBaseline(t *testing.T) {
	e := NewEncoder()
	w := sim.NewWorld()
	w.Spawn(0)
	w.Tick = 1

	d := e.Encode(&w, 3)
	if d.BaselineTick != 0xFFFFFFFF {
		t.Fatalf("first snapshot must use the empty baseline, got %d", d.BaselineTick)
	}
	if len(d.Changed) != 1 {
		t.Fatalf("want player 0 in first snapshot, got %+v", d.Changed)
	}
	if d.AckSeq != 3 {
		t.Fatalf("want ackSeq 3, got %d", d.AckSeq)
	}
}

func TestEncoderUsesAckedBaseline(t *testing.T) {
	e := NewEncoder()
	w1 := sim.NewWorld()
	w1.Spawn(0)
	w1.Tick = 1
	e.Encode(&w1, 0) // tick 1 sent

	e.Ack(1) // client confirms tick 1

	w2 := w1
	w2.Tick = 2
	w2.Players[0].PosX += 500
	d := e.Encode(&w2, 0)
	if d.BaselineTick != 1 {
		t.Fatalf("want baseline tick 1, got %d", d.BaselineTick)
	}
	if len(d.Changed) != 1 || d.Changed[0].Slot != 0 {
		t.Fatalf("want only player 0 changed, got %+v", d.Changed)
	}
}

func TestEncoderDeltaIsSmallerThanFull(t *testing.T) {
	e := NewEncoder()
	w := sim.NewWorld()
	for s := 0; s < sim.MaxPlayers; s++ {
		w.Spawn(s)
	}
	w.Tick = 1
	e.Encode(&w, 0)
	e.Ack(1)

	w.Tick = 2
	w.Players[0].PosX += 100 // one player nudged
	d := e.Encode(&w, 0)
	deltaBytes := len(protocol.EncodeDeltaSnapshot(d))
	fullBytes := len(protocol.EncodeSnapshot(protocol.Snapshot{
		Tick: w.Tick, Players: make([]protocol.SnapPlayer, sim.MaxPlayers),
	}))
	if deltaBytes >= fullBytes {
		t.Fatalf("delta (%d B) should be smaller than full (%d B)", deltaBytes, fullBytes)
	}
}
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `cd server && go test ./internal/delta/ -run Encoder`
Expected: FAIL — `undefined: NewEncoder`.

- [ ] **Step 3: Implement the per-connection encoder**

`server/internal/delta/encoder.go`:
```go
package delta

import "github.com/NeilP211/exfil/server/internal/sim"

const emptyBaseline uint32 = 0xFFFFFFFF

// Encoder produces delta snapshots for one connection. It remembers the worlds
// it has sent so that, once the client acks a tick, that world becomes the
// delta baseline.
type Encoder struct {
	baseline     sim.WorldState
	baselineTick uint32
	sent         map[uint32]sim.WorldState
}

func NewEncoder() *Encoder {
	return &Encoder{
		baseline:     sim.NewWorld(),
		baselineTick: emptyBaseline,
		sent:         make(map[uint32]sim.WorldState),
	}
}

// Encode produces a delta for `world` against the current baseline and
// remembers `world` so a later Ack can promote it to the baseline.
func (e *Encoder) Encode(world *sim.WorldState, ackSeq uint32) protocol.DeltaSnapshot {
	d := Diff(&e.baseline, world, e.baselineTick)
	d.AckSeq = ackSeq
	e.sent[world.Tick] = *world
	return d
}

// Ack promotes the world the client confirmed receiving to the new baseline
// and discards now-obsolete remembered worlds.
func (e *Encoder) Ack(tick uint32) {
	w, ok := e.sent[tick]
	if !ok {
		return
	}
	e.baseline = w
	e.baselineTick = tick
	for tk := range e.sent {
		if tk <= tick {
			delete(e.sent, tk)
		}
	}
}
```

`encoder.go` uses `protocol.DeltaSnapshot` — add `"github.com/NeilP211/exfil/server/internal/protocol"` to its imports (the import block becomes both `protocol` and `sim`).

- [ ] **Step 4: Run the tests to verify they pass**

Run: `cd server && go test ./internal/delta/`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add server/internal/delta/encoder.go server/internal/delta/encoder_test.go
git commit -m "Add per-connection delta snapshot encoder"
```

### Task 7.4: Wire delta snapshots into the WebSocket server

**Files:**
- Modify: `server/internal/wsapi/wsapi.go`
- Modify: `server/internal/wsapi/wsapi_test.go`

- [ ] **Step 1: Update the integration test**

In `server/internal/wsapi/wsapi_test.go`, replace the snapshot-reading part of
`TestHandshakeAndSnapshotFlow` (everything after the input is written) with:
```go
	h.Loop().Tick()

	_, msg, err = conn.Read(ctx)
	if err != nil {
		t.Fatalf("read delta snapshot: %v", err)
	}
	d, err := protocol.DecodeDeltaSnapshot(msg)
	if err != nil {
		t.Fatalf("decode delta snapshot: %v", err)
	}
	if d.BaselineTick != 0xFFFFFFFF {
		t.Fatalf("first snapshot should use the empty baseline, got %d", d.BaselineTick)
	}
	found := false
	for _, p := range d.Changed {
		if p.Slot == slot {
			found = true
		}
	}
	if !found {
		t.Fatalf("delta snapshot did not include our player: %+v", d)
	}

	// Ack the snapshot; a later delta must use it as the baseline.
	if err := conn.Write(ctx, websocket.MessageBinary,
		protocol.EncodeSnapshotAck(d.Tick)); err != nil {
		t.Fatalf("write snapshot-ack: %v", err)
	}
	h.Loop().Tick()
	// The server sends deltas on a fixed cadence independent of these reads,
	// so read until the ack has taken effect and a delta baselined on the
	// acked tick arrives. Before that, deltas still use the empty baseline.
	sawBaseline := false
	for !sawBaseline {
		_, msg, err = conn.Read(ctx)
		if err != nil {
			t.Fatalf("read post-ack delta: %v", err)
		}
		d2, err := protocol.DecodeDeltaSnapshot(msg)
		if err != nil {
			t.Fatalf("decode post-ack delta: %v", err)
		}
		switch d2.BaselineTick {
		case d.Tick:
			sawBaseline = true
		case 0xFFFFFFFF:
			// ack not processed yet — keep reading
		default:
			t.Fatalf("unexpected baseline tick %d (want %d or empty)", d2.BaselineTick, d.Tick)
		}
	}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `cd server && go test ./internal/wsapi/`
Expected: FAIL (the server still sends full `Snapshot`, not `DeltaSnapshot`).

- [ ] **Step 3: Update the server to send deltas and handle acks**

In `server/internal/wsapi/wsapi.go`:

Add `"github.com/NeilP211/exfil/server/internal/delta"` to the imports.

In `serve`, after `defer h.Leave(client)` and before the welcome write, create
the per-connection encoder:
```go
	enc := delta.NewEncoder()
```

In the reader goroutine, handle `SnapshotAck` alongside `Input` — replace the
`if protocol.MessageTypeOf(m) == protocol.TypeInput { ... }` block with:
```go
			switch protocol.MessageTypeOf(m) {
			case protocol.TypeInput:
				if in, err := protocol.DecodeInput(m); err == nil {
					h.SubmitInput(client, in)
				}
			case protocol.TypeSnapshotAck:
				if tick, err := protocol.DecodeSnapshotAck(m); err == nil {
					ackMu.Lock()
					pendingAck = tick
					haveAck = true
					ackMu.Unlock()
				}
			}
```

The ack arrives on the reader goroutine but the encoder is used on the writer
loop, so hand it across with a tiny guarded handoff. Declare these just before
the reader goroutine is started:
```go
	var ackMu sync.Mutex
	var pendingAck uint32
	var haveAck bool
```
Add `"sync"` to the imports.

In the writer loop's `case <-ticker.C:`, replace the body with:
```go
			ackMu.Lock()
			if haveAck {
				enc.Ack(pendingAck)
				haveAck = false
			}
			ackMu.Unlock()
			snap := h.SnapshotFor(client)
			world := snapshotToWorld(snap)
			d := enc.Encode(&world, snap.AckSeq)
			if err := conn.Write(ctx, websocket.MessageBinary,
				protocol.EncodeDeltaSnapshot(d)); err != nil {
				conn.Close(websocket.StatusInternalError, "write failed")
				return
			}
```

Add this helper at the end of `wsapi.go` (the encoder works on `sim.WorldState`,
and `SnapshotFor` already filtered to occupied players):
```go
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
```
Add `"github.com/NeilP211/exfil/server/internal/sim"` to the imports.

- [ ] **Step 4: Run the tests to verify they pass**

Run: `cd server && go test -race ./internal/wsapi/`
Expected: PASS — handshake, first delta against the empty baseline, ack, second
delta against the acked tick.

- [ ] **Step 5: Commit**

```bash
git add server/internal/wsapi/
git commit -m "Send delta snapshots and handle client snapshot-acks"
```

### Task 7.5: DeltaSnapshot codec (Rust) so the client can decode

**Files:**
- Modify: `protocol-rs/src/lib.rs`

- [ ] **Step 1: Write the failing test**

Add to the `tests` module in `protocol-rs/src/lib.rs`:
```rust
    #[test]
    fn delta_snapshot_round_trip() {
        let d = DeltaSnapshot {
            tick: 50,
            ack_seq: 9,
            baseline_tick: 40,
            changed: vec![SnapPlayer { slot: 1, pos_x: 10, pos_y: 20, health: 90 }],
            removed: vec![3, 5],
        };
        assert_eq!(decode_delta_snapshot(&encode_delta_snapshot(&d)).unwrap(), d);
    }

    #[test]
    fn snapshot_ack_round_trip() {
        assert_eq!(decode_snapshot_ack(&encode_snapshot_ack(777)).unwrap(), 777);
    }
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `cargo test -p exfil-protocol`
Expected: FAIL — `cannot find type DeltaSnapshot`.

- [ ] **Step 3: Implement the Rust side**

In `protocol-rs/src/lib.rs`, add to the type constants:
```rust
pub const TYPE_SNAPSHOT_ACK: u8 = 0x11;
pub const TYPE_DELTA_SNAPSHOT: u8 = 0x21;
```
Then add (above the `tests` module):
```rust
// --- SnapshotAck ---

pub fn encode_snapshot_ack(tick: u32) -> Vec<u8> {
    let mut b = vec![TYPE_SNAPSHOT_ACK];
    b.extend_from_slice(&tick.to_le_bytes());
    b
}

pub fn decode_snapshot_ack(b: &[u8]) -> Result<u32, DecodeError> {
    if b.len() != 5 || b[0] != TYPE_SNAPSHOT_ACK {
        return Err(DecodeError);
    }
    Ok(rd_u32(b, 1))
}

// --- DeltaSnapshot ---

#[derive(Clone, Debug, PartialEq, Eq)]
pub struct DeltaSnapshot {
    pub tick: u32,
    pub ack_seq: u32,
    pub baseline_tick: u32,
    pub changed: Vec<SnapPlayer>,
    pub removed: Vec<u8>,
}

pub fn encode_delta_snapshot(d: &DeltaSnapshot) -> Vec<u8> {
    let mut b = vec![TYPE_DELTA_SNAPSHOT];
    b.extend_from_slice(&d.tick.to_le_bytes());
    b.extend_from_slice(&d.ack_seq.to_le_bytes());
    b.extend_from_slice(&d.baseline_tick.to_le_bytes());
    b.push(d.changed.len() as u8);
    for p in &d.changed {
        b.push(p.slot);
        b.extend_from_slice(&p.pos_x.to_le_bytes());
        b.extend_from_slice(&p.pos_y.to_le_bytes());
        b.extend_from_slice(&p.health.to_le_bytes());
    }
    b.push(d.removed.len() as u8);
    b.extend_from_slice(&d.removed);
    b
}

pub fn decode_delta_snapshot(b: &[u8]) -> Result<DeltaSnapshot, DecodeError> {
    if b.len() < 14 || b[0] != TYPE_DELTA_SNAPSHOT {
        return Err(DecodeError);
    }
    let changed_count = b[13] as usize;
    let removed_off = 14 + 13 * changed_count;
    if b.len() < removed_off + 1 {
        return Err(DecodeError);
    }
    let removed_count = b[removed_off] as usize;
    if b.len() != removed_off + 1 + removed_count {
        return Err(DecodeError);
    }
    let mut changed = Vec::with_capacity(changed_count);
    for i in 0..changed_count {
        let off = 14 + 13 * i;
        changed.push(SnapPlayer {
            slot: b[off],
            pos_x: rd_u32(b, off + 1) as i32,
            pos_y: rd_u32(b, off + 5) as i32,
            health: rd_u32(b, off + 9) as i32,
        });
    }
    let removed = b[removed_off + 1..].to_vec();
    Ok(DeltaSnapshot {
        tick: rd_u32(b, 1),
        ack_seq: rd_u32(b, 5),
        baseline_tick: rd_u32(b, 9),
        changed,
        removed,
    })
}
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `cargo test -p exfil-protocol`
Expected: PASS.

- [ ] **Step 5: Run the full suite and commit**

Run: `cargo test --workspace`, `cargo clippy --workspace -- -D warnings`, and
`cd server && go vet ./... && go test -race ./...` — all clean.

```bash
git add protocol-rs/src/lib.rs
git commit -m "Add DeltaSnapshot and SnapshotAck codec (Rust)"
git push origin main
```

---

## Phase 8: Interest Management

Each client only receives players within its vision or audio range.

### Task 8.1: Radius-based interest filter

**Files:**
- Create: `server/internal/interest/interest.go`
- Create: `server/internal/interest/interest_test.go`

- [ ] **Step 1: Write the failing tests**

`server/internal/interest/interest_test.go`:
```go
package interest

import (
	"testing"

	"github.com/NeilP211/exfil/server/internal/fixedp"
	"github.com/NeilP211/exfil/server/internal/sim"
)

func TestViewerAlwaysVisibleToItself(t *testing.T) {
	w := sim.NewWorld()
	w.Spawn(0)
	vis := Visible(&w, 0)
	if !vis[0] {
		t.Fatal("viewer must always see itself")
	}
}

func TestNearbyPlayerIsVisible(t *testing.T) {
	w := sim.NewWorld()
	w.Spawn(0)
	w.Spawn(1)
	w.Players[0].PosX = fixedp.FromInt(50)
	w.Players[0].PosY = fixedp.FromInt(50)
	w.Players[1].PosX = fixedp.FromInt(52) // 2 units away
	w.Players[1].PosY = fixedp.FromInt(50)
	if !Visible(&w, 0)[1] {
		t.Fatal("a player 2 units away should be visible")
	}
}

func TestDistantPlayerIsHidden(t *testing.T) {
	w := sim.NewWorld()
	w.Spawn(0)
	w.Spawn(1)
	w.Players[0].PosX = fixedp.FromInt(5)
	w.Players[0].PosY = fixedp.FromInt(5)
	w.Players[1].PosX = fixedp.FromInt(95) // far corner
	w.Players[1].PosY = fixedp.FromInt(95)
	if Visible(&w, 0)[1] {
		t.Fatal("a player across the map should be hidden")
	}
}
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `cd server && go test ./internal/interest/`
Expected: FAIL — `undefined: Visible`.

- [ ] **Step 3: Implement the interest filter**

`server/internal/interest/interest.go`:
```go
// Package interest decides which players a given viewer may receive, so each
// client only gets state for entities within its vision or audio range.
package interest

import "github.com/NeilP211/exfil/server/internal/sim"

// InterestRadius is the distance (whole units) within which another player is
// included in a viewer's snapshot. It covers vision plus a wider audio margin.
const InterestRadius = 35

// Visible returns, for each slot, whether it is within the viewer's interest
// radius. The viewer is always visible to itself. Unoccupied slots are false.
func Visible(w *sim.WorldState, viewer int) [sim.MaxPlayers]bool {
	var out [sim.MaxPlayers]bool
	v := w.Players[viewer]
	if !v.Occupied {
		return out
	}
	out[viewer] = true
	r2 := int64(InterestRadius) * int64(InterestRadius)
	for slot := 0; slot < sim.MaxPlayers; slot++ {
		if slot == viewer || !w.Players[slot].Occupied {
			continue
		}
		p := w.Players[slot]
		// Work in whole units to keep the squared distance well within int64.
		dx := int64(v.PosX.ToInt() - p.PosX.ToInt())
		dy := int64(v.PosY.ToInt() - p.PosY.ToInt())
		if dx*dx+dy*dy <= r2 {
			out[slot] = true
		}
	}
	return out
}
```

- [ ] **Step 4: Run the tests to verify they pass**

Run: `cd server && go test ./internal/interest/`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add server/internal/interest/
git commit -m "Add radius-based interest management filter"
```

### Task 8.2: Apply interest filtering to per-client snapshots

**Files:**
- Modify: `server/internal/hub/hub.go`
- Modify: `server/internal/hub/hub_test.go`

- [ ] **Step 1: Write the failing test**

Add to `server/internal/hub/hub_test.go`:
```go
func TestSnapshotForExcludesDistantPlayers(t *testing.T) {
	h := NewHub(game.NewLoop())
	a, _ := h.Join() // slot 0
	b, _ := h.Join() // slot 1
	_ = b

	// Move the two players to opposite corners of the arena.
	h.Loop().SetPosForTest(a.Slot, 5, 5)
	h.Loop().SetPosForTest(b.Slot, 95, 95)

	snap := h.SnapshotFor(a)
	for _, p := range snap.Players {
		if int(p.Slot) == b.Slot {
			t.Fatal("distant player should be filtered out of the snapshot")
		}
	}
}
```

- [ ] **Step 2: Add a test-only position setter to the loop**

Add to `server/internal/game/loop.go` (the test needs to place players):
```go
// SetPosForTest places a player at whole-unit coordinates. Test support only.
func (l *Loop) SetPosForTest(slot int, x, y int32) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.world.Players[slot].PosX = fixedp.FromInt(x)
	l.world.Players[slot].PosY = fixedp.FromInt(y)
}
```
Add `"github.com/NeilP211/exfil/server/internal/fixedp"` to `loop.go`'s imports.

- [ ] **Step 3: Run the test to verify it fails**

Run: `cd server && go test ./internal/hub/ -run Distant`
Expected: FAIL — both players still appear.

- [ ] **Step 4: Apply the filter in `SnapshotFor`**

In `server/internal/hub/hub.go`, add the import
`"github.com/NeilP211/exfil/server/internal/interest"`, and in `SnapshotFor`
replace the player loop so only visible players are included:
```go
	vis := interest.Visible(&w, c.Slot)
	for slot := 0; slot < sim.MaxPlayers; slot++ {
		if !vis[slot] {
			continue
		}
		p := w.Players[slot]
		snap.Players = append(snap.Players, protocol.SnapPlayer{
			Slot:   uint8(slot),
			PosX:   int32(p.PosX),
			PosY:   int32(p.PosY),
			Health: p.Health,
		})
	}
```
(`interest.Visible` already returns false for unoccupied slots, so the explicit
occupancy check is no longer needed.)

- [ ] **Step 5: Run the tests to verify they pass**

Run: `cd server && go test -race ./internal/hub/ ./internal/wsapi/`
Expected: PASS.

- [ ] **Step 6: Run the full suite and commit**

Run: `cd server && go vet ./... && go test -race ./...` — clean.

```bash
git add server/internal/hub/ server/internal/game/loop.go
git commit -m "Filter per-client snapshots through interest management"
git push origin main
```

---

## Phase 9: Remote Entity Interpolation

The client renders remote players slightly in the past and interpolates between snapshots for smoothness.

### Task 9.1: Per-entity interpolation buffer

**Files:**
- Create: `client/src/interp.rs`
- Modify: `client/src/lib.rs`

- [ ] **Step 1: Write the failing tests**

`client/src/interp.rs`:
```rust
//! Interpolation buffer: renders remote entities ~100ms in the past and
//! interpolates between received snapshots, extrapolating if a snapshot is late.

#[cfg(test)]
mod tests {
    use super::*;
    use exfil_sim::fixed::Fixed;

    #[test]
    fn sample_between_two_snapshots_interpolates() {
        let mut buf = InterpBuffer::new();
        buf.push(0, Fixed::from_int(0), Fixed::from_int(0));
        buf.push(64, Fixed::from_int(64), Fixed::from_int(0));
        // Halfway in time -> halfway in space.
        let (x, _y) = buf.sample(32);
        assert_eq!(x, Fixed::from_int(32));
    }

    #[test]
    fn sample_at_a_snapshot_tick_is_exact() {
        let mut buf = InterpBuffer::new();
        buf.push(0, Fixed::from_int(0), Fixed::from_int(0));
        buf.push(64, Fixed::from_int(64), Fixed::from_int(0));
        let (x, _) = buf.sample(64);
        assert_eq!(x, Fixed::from_int(64));
    }

    #[test]
    fn sample_before_history_clamps_to_oldest() {
        let mut buf = InterpBuffer::new();
        buf.push(10, Fixed::from_int(5), Fixed::from_int(5));
        buf.push(20, Fixed::from_int(9), Fixed::from_int(5));
        let (x, _) = buf.sample(0);
        assert_eq!(x, Fixed::from_int(5));
    }

    #[test]
    fn sample_past_history_extrapolates_from_last_two() {
        let mut buf = InterpBuffer::new();
        buf.push(0, Fixed::from_int(0), Fixed::from_int(0));
        buf.push(64, Fixed::from_int(64), Fixed::from_int(0));
        // One full step past the last snapshot -> continues the trend.
        let (x, _) = buf.sample(128);
        assert_eq!(x, Fixed::from_int(128));
    }
}
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `cargo test -p exfil-client interp`
Expected: FAIL — `cannot find type InterpBuffer`.

- [ ] **Step 3: Implement the interpolation buffer**

Prepend to `client/src/interp.rs`:
```rust
use exfil_sim::fixed::Fixed;

/// One timestamped position sample.
#[derive(Clone, Copy)]
struct Sample {
    tick: u32,
    x: Fixed,
    y: Fixed,
}

/// The number of recent samples kept per entity. ~1 second at 20 snapshots/s.
const HISTORY: usize = 24;

/// A bounded history of position samples for one remote entity, supporting
/// interpolation between samples and linear extrapolation past the newest.
pub struct InterpBuffer {
    samples: Vec<Sample>,
}

impl InterpBuffer {
    pub fn new() -> Self {
        InterpBuffer { samples: Vec::with_capacity(HISTORY) }
    }

    /// Record a position observed at `tick`.
    pub fn push(&mut self, tick: u32, x: Fixed, y: Fixed) {
        self.samples.push(Sample { tick, x, y });
        if self.samples.len() > HISTORY {
            self.samples.remove(0);
        }
    }

    /// Position to render at `render_tick`. Interpolates between the two
    /// bracketing samples; clamps to the oldest sample if `render_tick` is
    /// before all history; extrapolates linearly past the newest sample.
    pub fn sample(&self, render_tick: u32) -> (Fixed, Fixed) {
        match self.samples.len() {
            0 => (Fixed(0), Fixed(0)),
            1 => (self.samples[0].x, self.samples[0].y),
            _ => self.sample_multi(render_tick),
        }
    }

    fn sample_multi(&self, render_tick: u32) -> (Fixed, Fixed) {
        let first = self.samples[0];
        let last = self.samples[self.samples.len() - 1];
        if render_tick <= first.tick {
            return (first.x, first.y);
        }
        if render_tick >= last.tick {
            let prev = self.samples[self.samples.len() - 2];
            return lerp(prev, last, render_tick);
        }
        // Find the bracketing pair.
        for pair in self.samples.windows(2) {
            let (a, b) = (pair[0], pair[1]);
            if render_tick >= a.tick && render_tick <= b.tick {
                return lerp(a, b, render_tick);
            }
        }
        (last.x, last.y)
    }
}

impl Default for InterpBuffer {
    fn default() -> Self {
        Self::new()
    }
}

/// Linear (extra)interpolation across the line through samples `a` and `b`,
/// evaluated at `tick`. `a.tick` must differ from `b.tick`.
fn lerp(a: Sample, b: Sample, tick: u32) -> (Fixed, Fixed) {
    let span = (b.tick - a.tick) as i64;
    let t = (tick as i64) - (a.tick as i64); // may exceed span (extrapolation)
    let interp = |va: Fixed, vb: Fixed| -> Fixed {
        let d = (vb.0 - va.0) as i64;
        Fixed(va.0 + (d * t / span) as i32)
    };
    (interp(a.x, b.x), interp(a.y, b.y))
}
```

- [ ] **Step 4: Run the tests to verify they pass**

Run: `cargo test -p exfil-client interp`
Expected: PASS (4 tests).

- [ ] **Step 5: Wire in**

Add to `client/src/lib.rs`:
```rust
pub mod interp;
```

- [ ] **Step 6: Run the full suite and commit**

Run: `cargo test --workspace` and `cargo clippy --workspace -- -D warnings` — clean.

```bash
git add client/src/interp.rs client/src/lib.rs
git commit -m "Add remote-entity interpolation buffer"
git push origin main
```

---

## Phase 10: Shooting & Server-Side Lag Compensation

When a client fires, the server rewinds to what that client actually saw and validates the hit geometrically.

### Task 10.1: Fixed-point square root and ray-circle hit test (Go)

Hit geometry is server-only — it never needs a Rust mirror.

**Files:**
- Modify: `server/internal/fixedp/fixedp.go`
- Modify: `server/internal/fixedp/fixedp_test.go`
- Create: `server/internal/hit/hit.go`
- Create: `server/internal/hit/hit_test.go`

- [ ] **Step 1: Write the failing fixed-point sqrt test**

Add to `server/internal/fixedp/fixedp_test.go`:
```go
func TestSqrt(t *testing.T) {
	if got := Sqrt(FromInt(16)); got.ToInt() != 4 {
		t.Fatalf("sqrt(16): want 4 got %d", got.ToInt())
	}
	if got := Sqrt(FromInt(2)); got <= FromInt(1) || got >= FromInt(2) {
		t.Fatalf("sqrt(2) should be between 1 and 2, got raw %d", int32(got))
	}
	if Sqrt(FromInt(0)) != 0 {
		t.Fatal("sqrt(0) must be 0")
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `cd server && go test ./internal/fixedp/ -run Sqrt`
Expected: FAIL — `undefined: Sqrt`.

- [ ] **Step 3: Implement fixed-point sqrt**

Add to `server/internal/fixedp/fixedp.go`:
```go
// Sqrt returns the fixed-point square root of f (f must be >= 0). It uses an
// integer digit-by-digit method on the value scaled by 2^16, which is exact
// for perfect squares and deterministic across platforms.
func Sqrt(f Fixed) Fixed {
	if f <= 0 {
		return 0
	}
	// Square root of a Q16.16 value: sqrt(raw / 2^16) * 2^16 = sqrt(raw * 2^16).
	n := uint64(f) << FracBits
	var res uint64
	bit := uint64(1) << 62
	for bit > n {
		bit >>= 2
	}
	for bit != 0 {
		if n >= res+bit {
			n -= res + bit
			res = (res >> 1) + bit
		} else {
			res >>= 1
		}
		bit >>= 2
	}
	return Fixed(res)
}
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `cd server && go test ./internal/fixedp/ -run Sqrt`
Expected: PASS.

- [ ] **Step 5: Write the failing ray-circle hit tests**

`server/internal/hit/hit_test.go`:
```go
package hit

import (
	"testing"

	"github.com/NeilP211/exfil/server/internal/fixedp"
)

func f(n int32) fixedp.Fixed { return fixedp.FromInt(n) }

func TestShotDownRangeHitsTarget(t *testing.T) {
	// Shooter at origin aiming +x; target centred on the x axis, 10 units out.
	if !RayHitsCircle(f(0), f(0), f(1), f(0), f(10), f(0), PlayerRadius, f(50)) {
		t.Fatal("a shot straight at the target should hit")
	}
}

func TestShotMissesOffAxisTarget(t *testing.T) {
	// Same shot, but the target is 5 units off the firing line.
	if RayHitsCircle(f(0), f(0), f(1), f(0), f(10), f(5), PlayerRadius, f(50)) {
		t.Fatal("a shot 5 units off-axis should miss a small target")
	}
}

func TestShotBehindShooterMisses(t *testing.T) {
	if RayHitsCircle(f(0), f(0), f(1), f(0), f(-10), f(0), PlayerRadius, f(50)) {
		t.Fatal("a target behind the shooter should not be hit")
	}
}

func TestShotBeyondRangeMisses(t *testing.T) {
	if RayHitsCircle(f(0), f(0), f(1), f(0), f(80), f(0), PlayerRadius, f(50)) {
		t.Fatal("a target past the max range should not be hit")
	}
}
```

- [ ] **Step 6: Run the tests to verify they fail**

Run: `cd server && go test ./internal/hit/`
Expected: FAIL — `undefined: RayHitsCircle`.

- [ ] **Step 7: Implement the hit test**

`server/internal/hit/hit.go`:
```go
// Package hit performs server-side geometric hit validation for shots.
package hit

import "github.com/NeilP211/exfil/server/internal/fixedp"

// PlayerRadius is the collision radius of a player, in whole units.
var PlayerRadius = fixedp.FromInt(1)

// RayHitsCircle reports whether a ray from (ox,oy) along direction (dx,dy)
// strikes the circle centred at (cx,cy) with radius r, within maxRange.
// The direction need not be normalised. All values are Q16.16 fixed-point.
func RayHitsCircle(ox, oy, dx, dy, cx, cy, r, maxRange fixedp.Fixed) bool {
	// Normalise the direction so the projection has unit-vector meaning.
	dlen := fixedp.Sqrt(dx.Mul(dx).Add(dy.Mul(dy)))
	if dlen == 0 {
		return false
	}
	ndx := dx.Div(dlen)
	ndy := dy.Div(dlen)

	// Vector from the ray origin to the circle centre.
	ocx := cx.Sub(ox)
	ocy := cy.Sub(oy)

	// t = projection of OC onto the (unit) direction.
	t := ocx.Mul(ndx).Add(ocy.Mul(ndy))
	if t < 0 || t > maxRange {
		return false
	}

	// Squared distance from the circle centre to the closest point on the ray.
	oc2 := ocx.Mul(ocx).Add(ocy.Mul(ocy))
	dist2 := oc2.Sub(t.Mul(t))
	return dist2 <= r.Mul(r)
}
```

- [ ] **Step 8: Run the tests to verify they pass**

Run: `cd server && go test ./internal/hit/`
Expected: PASS (4 tests).

- [ ] **Step 9: Commit**

```bash
git add server/internal/fixedp/ server/internal/hit/
git commit -m "Add fixed-point sqrt and ray-circle hit test"
```

### Task 10.2: World-state ring buffer for lag compensation

**Files:**
- Create: `server/internal/game/ringbuffer.go`
- Create: `server/internal/game/ringbuffer_test.go`

- [ ] **Step 1: Write the failing tests**

`server/internal/game/ringbuffer_test.go`:
```go
package game

import (
	"testing"

	"github.com/NeilP211/exfil/server/internal/sim"
)

func TestRingBufferReturnsRecentWorld(t *testing.T) {
	rb := NewWorldRing()
	for tk := uint32(1); tk <= 10; tk++ {
		w := sim.NewWorld()
		w.Tick = tk
		rb.Push(w)
	}
	w, ok := rb.At(7)
	if !ok || w.Tick != 7 {
		t.Fatalf("want world at tick 7, got tick=%d ok=%v", w.Tick, ok)
	}
}

func TestRingBufferEvictsOldWorlds(t *testing.T) {
	rb := NewWorldRing()
	for tk := uint32(1); tk <= RingCapacity+20; tk++ {
		w := sim.NewWorld()
		w.Tick = tk
		rb.Push(w)
	}
	if _, ok := rb.At(1); ok {
		t.Fatal("tick 1 should have been evicted")
	}
	if _, ok := rb.At(RingCapacity + 20); !ok {
		t.Fatal("the newest tick must still be present")
	}
}

func TestRingBufferClampsToOldestAvailable(t *testing.T) {
	rb := NewWorldRing()
	for tk := uint32(50); tk <= 60; tk++ {
		w := sim.NewWorld()
		w.Tick = tk
		rb.Push(w)
	}
	// Asking for an evicted/never-seen old tick clamps to the oldest held.
	w := rb.AtOrOldest(1)
	if w.Tick != 50 {
		t.Fatalf("want clamp to oldest tick 50, got %d", w.Tick)
	}
}
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `cd server && go test ./internal/game/ -run Ring`
Expected: FAIL — `undefined: NewWorldRing`.

- [ ] **Step 3: Implement the ring buffer**

`server/internal/game/ringbuffer.go`:
```go
package game

import "github.com/NeilP211/exfil/server/internal/sim"

// RingCapacity is how many recent worlds are retained for lag compensation —
// roughly one second at the 64Hz tick rate.
const RingCapacity = 64

// WorldRing is a fixed-size ring of recent world states, indexed by tick, used
// to rewind the world for lag-compensated hit validation.
type WorldRing struct {
	worlds [RingCapacity]sim.WorldState
	count  int
}

func NewWorldRing() *WorldRing { return &WorldRing{} }

// Push records a world. The oldest world is overwritten once full.
func (rb *WorldRing) Push(w sim.WorldState) {
	rb.worlds[rb.count%RingCapacity] = w
	rb.count++
}

// At returns the retained world for an exact tick.
func (rb *WorldRing) At(tick uint32) (sim.WorldState, bool) {
	start := 0
	if rb.count > RingCapacity {
		start = rb.count - RingCapacity
	}
	for i := start; i < rb.count; i++ {
		w := rb.worlds[i%RingCapacity]
		if w.Tick == tick {
			return w, true
		}
	}
	return sim.WorldState{}, false
}

// AtOrOldest returns the world for `tick`, or the oldest retained world if
// `tick` predates the buffer (the best the server can do to rewind).
func (rb *WorldRing) AtOrOldest(tick uint32) sim.WorldState {
	if w, ok := rb.At(tick); ok {
		return w
	}
	start := 0
	if rb.count > RingCapacity {
		start = rb.count - RingCapacity
	}
	return rb.worlds[start%RingCapacity]
}
```

- [ ] **Step 4: Run the tests to verify they pass**

Run: `cd server && go test ./internal/game/ -run Ring`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add server/internal/game/ringbuffer.go server/internal/game/ringbuffer_test.go
git commit -m "Add world-state ring buffer for lag compensation"
```

### Task 10.3: Record worlds in the ring; expose rewind on the loop

**Files:**
- Modify: `server/internal/game/loop.go`
- Modify: `server/internal/game/loop_test.go`

- [ ] **Step 1: Write the failing test**

Add to `server/internal/game/loop_test.go`:
```go
func TestLoopRecordsWorldsForRewind(t *testing.T) {
	loop := NewLoop()
	loop.AddPlayer(0)
	for i := 0; i < 20; i++ {
		loop.SubmitInput(0, uint32(i+1), sim.PlayerInput{MoveX: 1})
		loop.Tick()
	}
	// Rewind to tick 5 — the player should be at an earlier x than now.
	past := loop.RewindTo(5)
	now := loop.World()
	if past.Players[0].PosX >= now.Players[0].PosX {
		t.Fatal("rewound world should show the player further back")
	}
	if past.Tick != 5 {
		t.Fatalf("want rewound tick 5, got %d", past.Tick)
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `cd server && go test ./internal/game/ -run Rewind`
Expected: FAIL — `no method named RewindTo`.

- [ ] **Step 3: Record worlds and add `RewindTo`**

In `server/internal/game/loop.go`:

Add a `ring *WorldRing` field to the `Loop` struct, and initialise it in
`NewLoop` (`l.ring = NewWorldRing()`).

At the end of the `Tick` method body (after `sim.Step`, still inside the lock),
record the new world:
```go
	l.ring.Push(l.world)
```

Add this method:
```go
// RewindTo returns the authoritative world as it was at `tick`, for
// lag-compensated hit validation. Ticks older than the ring clamp to its
// oldest retained world.
func (l *Loop) RewindTo(tick uint32) sim.WorldState {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.ring.AtOrOldest(tick)
}
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `cd server && go test -race ./internal/game/ -run Rewind`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add server/internal/game/loop.go server/internal/game/loop_test.go
git commit -m "Record worlds each tick and expose lag-compensation rewind"
```

### Task 10.4: Shoot and Hit protocol messages (Go + Rust)

**Files:**
- Modify: `protocol/PROTOCOL.md`
- Modify: `server/internal/protocol/protocol.go`, `protocol_test.go`
- Modify: `protocol-rs/src/lib.rs`

- [ ] **Step 1: Document the messages**

Append to `protocol/PROTOCOL.md`:
```markdown

## Shoot (0x12) — client -> server

`[type:u8=0x12][seq:u32][view_tick:u32][aim_x:i32][aim_y:i32]` — `view_tick` is
the tick the client was rendering when it fired (used to rewind the world);
`aim_x,aim_y` is the (un-normalised) aim direction in Q16.16.

## Hit (0x22) — server -> client

`[type:u8=0x22][shooter:u8][target:u8][damage:i32][target_health:i32]` — the
server's authoritative outcome of a validated shot.
```

- [ ] **Step 2: Write the failing Go tests**

Add to `server/internal/protocol/protocol_test.go`:
```go
func TestEncodeDecodeShoot(t *testing.T) {
	got, err := DecodeShoot(EncodeShoot(Shoot{Seq: 8, ViewTick: 100, AimX: 65536, AimY: -65536}))
	if err != nil || got.Seq != 8 || got.ViewTick != 100 || got.AimX != 65536 || got.AimY != -65536 {
		t.Fatalf("shoot round-trip: %+v err=%v", got, err)
	}
}

func TestEncodeDecodeHit(t *testing.T) {
	got, err := DecodeHit(EncodeHit(Hit{Shooter: 1, Target: 4, Damage: 25, TargetHealth: 75}))
	if err != nil || got != (Hit{Shooter: 1, Target: 4, Damage: 25, TargetHealth: 75}) {
		t.Fatalf("hit round-trip: %+v err=%v", got, err)
	}
}
```

- [ ] **Step 3: Run the tests to verify they fail**

Run: `cd server && go test ./internal/protocol/`
Expected: FAIL — `undefined: EncodeShoot`.

- [ ] **Step 4: Implement the Go side**

Add type constants `TypeShoot uint8 = 0x12` and `TypeHit uint8 = 0x22` to the
constants block, then append to `server/internal/protocol/protocol.go`:
```go
// --- Shoot ---

// Shoot is a client's fire request.
type Shoot struct {
	Seq      uint32
	ViewTick uint32
	AimX     int32
	AimY     int32
}

func EncodeShoot(s Shoot) []byte {
	b := make([]byte, 17)
	b[0] = TypeShoot
	binary.LittleEndian.PutUint32(b[1:], s.Seq)
	binary.LittleEndian.PutUint32(b[5:], s.ViewTick)
	binary.LittleEndian.PutUint32(b[9:], uint32(s.AimX))
	binary.LittleEndian.PutUint32(b[13:], uint32(s.AimY))
	return b
}

func DecodeShoot(b []byte) (Shoot, error) {
	if len(b) != 17 || b[0] != TypeShoot {
		return Shoot{}, errBadMessage
	}
	return Shoot{
		Seq:      binary.LittleEndian.Uint32(b[1:]),
		ViewTick: binary.LittleEndian.Uint32(b[5:]),
		AimX:     int32(binary.LittleEndian.Uint32(b[9:])),
		AimY:     int32(binary.LittleEndian.Uint32(b[13:])),
	}, nil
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
```

- [ ] **Step 5: Run the Go tests to verify they pass**

Run: `cd server && go test ./internal/protocol/`
Expected: PASS.

- [ ] **Step 6: Write the failing Rust tests**

Add to the `tests` module in `protocol-rs/src/lib.rs`:
```rust
    #[test]
    fn shoot_round_trip() {
        let s = Shoot { seq: 8, view_tick: 100, aim_x: 65536, aim_y: -65536 };
        assert_eq!(decode_shoot(&encode_shoot(s)).unwrap(), s);
    }

    #[test]
    fn hit_round_trip() {
        let h = Hit { shooter: 1, target: 4, damage: 25, target_health: 75 };
        assert_eq!(decode_hit(&encode_hit(h)).unwrap(), h);
    }
```

- [ ] **Step 7: Run the Rust tests to verify they fail**

Run: `cargo test -p exfil-protocol`
Expected: FAIL — `cannot find type Shoot`.

- [ ] **Step 8: Implement the Rust side**

In `protocol-rs/src/lib.rs` add the constants `pub const TYPE_SHOOT: u8 = 0x12;`
and `pub const TYPE_HIT: u8 = 0x22;`, then add (above the `tests` module):
```rust
// --- Shoot ---

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub struct Shoot {
    pub seq: u32,
    pub view_tick: u32,
    pub aim_x: i32,
    pub aim_y: i32,
}

pub fn encode_shoot(s: Shoot) -> Vec<u8> {
    let mut b = vec![TYPE_SHOOT];
    b.extend_from_slice(&s.seq.to_le_bytes());
    b.extend_from_slice(&s.view_tick.to_le_bytes());
    b.extend_from_slice(&s.aim_x.to_le_bytes());
    b.extend_from_slice(&s.aim_y.to_le_bytes());
    b
}

pub fn decode_shoot(b: &[u8]) -> Result<Shoot, DecodeError> {
    if b.len() != 17 || b[0] != TYPE_SHOOT {
        return Err(DecodeError);
    }
    Ok(Shoot {
        seq: rd_u32(b, 1),
        view_tick: rd_u32(b, 5),
        aim_x: rd_u32(b, 9) as i32,
        aim_y: rd_u32(b, 13) as i32,
    })
}

// --- Hit ---

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub struct Hit {
    pub shooter: u8,
    pub target: u8,
    pub damage: i32,
    pub target_health: i32,
}

pub fn encode_hit(h: Hit) -> Vec<u8> {
    let mut b = vec![TYPE_HIT, h.shooter, h.target];
    b.extend_from_slice(&h.damage.to_le_bytes());
    b.extend_from_slice(&h.target_health.to_le_bytes());
    b
}

pub fn decode_hit(b: &[u8]) -> Result<Hit, DecodeError> {
    if b.len() != 11 || b[0] != TYPE_HIT {
        return Err(DecodeError);
    }
    Ok(Hit {
        shooter: b[1],
        target: b[2],
        damage: rd_u32(b, 3) as i32,
        target_health: rd_u32(b, 7) as i32,
    })
}
```

- [ ] **Step 9: Run the Rust tests to verify they pass**

Run: `cargo test -p exfil-protocol`
Expected: PASS.

- [ ] **Step 10: Commit**

```bash
git add protocol/PROTOCOL.md server/internal/protocol/ protocol-rs/src/lib.rs
git commit -m "Add Shoot and Hit protocol messages"
```

### Task 10.5: Lag-compensated hit registration

**Files:**
- Create: `server/internal/game/shoot.go`
- Create: `server/internal/game/shoot_test.go`

- [ ] **Step 1: Write the failing tests**

`server/internal/game/shoot_test.go`:
```go
package game

import (
	"testing"

	"github.com/NeilP211/exfil/server/internal/protocol"
	"github.com/NeilP211/exfil/server/internal/sim"
)

func TestShotHitsLinedUpTarget(t *testing.T) {
	loop := NewLoop()
	loop.AddPlayer(0)
	loop.AddPlayer(1)
	loop.SetPosForTest(0, 10, 10)
	loop.SetPosForTest(1, 20, 10) // target 10 units along +x
	loop.Tick()
	viewTick := loop.World().Tick

	hit, ok := loop.ResolveShot(0, protocol.Shoot{
		ViewTick: viewTick, AimX: 65536, AimY: 0, // aim +x
	})
	if !ok {
		t.Fatal("a lined-up shot should register a hit")
	}
	if hit.Shooter != 0 || hit.Target != 1 {
		t.Fatalf("wrong hit parties: %+v", hit)
	}
	if hit.TargetHealth != 100-hit.Damage {
		t.Fatalf("damage not applied consistently: %+v", hit)
	}
}

func TestShotMissesWhenAimIsOff(t *testing.T) {
	loop := NewLoop()
	loop.AddPlayer(0)
	loop.AddPlayer(1)
	loop.SetPosForTest(0, 10, 10)
	loop.SetPosForTest(1, 20, 10)
	loop.Tick()
	_, ok := loop.ResolveShot(0, protocol.Shoot{
		ViewTick: loop.World().Tick, AimX: 0, AimY: 65536, // aim +y, nobody there
	})
	if ok {
		t.Fatal("a shot aimed away from every target should miss")
	}
}

func TestLagCompensationUsesRewoundPositions(t *testing.T) {
	loop := NewLoop()
	loop.AddPlayer(0)
	loop.AddPlayer(1)
	loop.SetPosForTest(0, 10, 10)
	loop.SetPosForTest(1, 20, 10)
	loop.Tick()
	pastTick := loop.World().Tick

	// The target walks well off the firing line over the next ticks.
	for i := 0; i < 15; i++ {
		loop.SubmitInput(1, uint32(i+1), sim.PlayerInput{MoveY: 1})
		loop.Tick()
	}
	// Firing against the OLD view tick must still hit (server rewinds).
	if _, ok := loop.ResolveShot(0, protocol.Shoot{
		ViewTick: pastTick, AimX: 65536, AimY: 0,
	}); !ok {
		t.Fatal("lag compensation should hit the target at its rewound position")
	}
	// Firing against the CURRENT tick must miss (target has moved away).
	if _, ok := loop.ResolveShot(0, protocol.Shoot{
		ViewTick: loop.World().Tick, AimX: 65536, AimY: 0,
	}); ok {
		t.Fatal("against the current world the moved target should not be hit")
	}
}
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `cd server && go test ./internal/game/ -run Shot`
Expected: FAIL — `no method named ResolveShot`.

- [ ] **Step 3: Implement lag-compensated shot resolution**

`server/internal/game/shoot.go`:
```go
package game

import (
	"github.com/NeilP211/exfil/server/internal/fixedp"
	"github.com/NeilP211/exfil/server/internal/hit"
	"github.com/NeilP211/exfil/server/internal/protocol"
	"github.com/NeilP211/exfil/server/internal/sim"
)

// ShotDamage is the health removed by one validated hit.
const ShotDamage int32 = 25

// shotRange is how far a shot travels, in whole units.
var shotRange = fixedp.FromInt(60)

// ResolveShot validates a shot from `shooter` against the world rewound to the
// shot's view tick (lag compensation), applies damage to the closest valid
// target, and returns the authoritative Hit. ok is false if nothing was hit.
//
// Damage is applied to the live world; the shooter's position is taken from
// the rewound world so the shot is judged from what the shooter actually saw.
func (l *Loop) ResolveShot(shooter int, s protocol.Shoot) (protocol.Hit, bool) {
	past := l.RewindTo(s.ViewTick)

	l.mu.Lock()
	defer l.mu.Unlock()

	sp := past.Players[shooter]
	if !sp.Occupied {
		return protocol.Hit{}, false
	}
	aimX := fixedp.Fixed(s.AimX)
	aimY := fixedp.Fixed(s.AimY)

	bestTarget := -1
	var bestDist fixedp.Fixed
	for slot := 0; slot < sim.MaxPlayers; slot++ {
		if slot == shooter {
			continue
		}
		tp := past.Players[slot]
		if !tp.Occupied || tp.Health <= 0 {
			continue
		}
		if !hit.RayHitsCircle(sp.PosX, sp.PosY, aimX, aimY,
			tp.PosX, tp.PosY, hit.PlayerRadius, shotRange) {
			continue
		}
		// Among all players the ray crosses, the nearest one is struck.
		dx := tp.PosX.Sub(sp.PosX)
		dy := tp.PosY.Sub(sp.PosY)
		d := dx.Mul(dx).Add(dy.Mul(dy))
		if bestTarget == -1 || d < bestDist {
			bestTarget = slot
			bestDist = d
		}
	}
	if bestTarget == -1 {
		return protocol.Hit{}, false
	}

	// Apply damage to the live authoritative world.
	live := &l.world.Players[bestTarget]
	live.Health -= ShotDamage
	if live.Health < 0 {
		live.Health = 0
	}
	return protocol.Hit{
		Shooter:      uint8(shooter),
		Target:       uint8(bestTarget),
		Damage:       ShotDamage,
		TargetHealth: live.Health,
	}, true
}
```

- [ ] **Step 4: Run the tests to verify they pass**

Run: `cd server && go test -race ./internal/game/ -run Shot`
Expected: PASS (3 tests). The lag-compensation test proves a shot against an
old view tick hits the rewound position while the same shot against the current
world misses.

- [ ] **Step 5: Commit**

```bash
git add server/internal/game/shoot.go server/internal/game/shoot_test.go
git commit -m "Add lag-compensated hit registration"
```

### Task 10.6: Wire Shoot handling and Hit broadcast into the server

**Files:**
- Modify: `server/internal/hub/hub.go`
- Modify: `server/internal/hub/hub_test.go`
- Modify: `server/internal/wsapi/wsapi.go`

- [ ] **Step 1: Write the failing hub test**

Add to `server/internal/hub/hub_test.go`:
```go
func TestHubResolveShotAppliesDamage(t *testing.T) {
	h := NewHub(game.NewLoop())
	a, _ := h.Join() // slot 0
	b, _ := h.Join() // slot 1
	h.Loop().SetPosForTest(a.Slot, 10, 10)
	h.Loop().SetPosForTest(b.Slot, 20, 10)
	h.Loop().Tick()

	hit, ok := h.ResolveShot(a, protocol.Shoot{
		ViewTick: h.Loop().World().Tick, AimX: 65536, AimY: 0,
	})
	if !ok {
		t.Fatal("expected the lined-up shot to hit")
	}
	if hit.Target != uint8(b.Slot) || hit.TargetHealth != 75 {
		t.Fatalf("unexpected hit result: %+v", hit)
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `cd server && go test ./internal/hub/ -run ResolveShot`
Expected: FAIL — `no method named ResolveShot` on `*Hub`.

- [ ] **Step 3: Add the hub passthrough**

Add to `server/internal/hub/hub.go`:
```go
// ResolveShot validates a shot from a client against the lag-compensated world.
func (h *Hub) ResolveShot(c *Client, s protocol.Shoot) (protocol.Hit, bool) {
	return h.loop.ResolveShot(c.Slot, s)
}
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `cd server && go test ./internal/hub/ -run ResolveShot`
Expected: PASS.

- [ ] **Step 5: Handle Shoot messages in the WebSocket reader**

In `server/internal/wsapi/wsapi.go`, in the reader goroutine's `switch`, add a
case so incoming `Shoot` messages are resolved and the resulting `Hit` is sent
back on the same connection:
```go
			case protocol.TypeShoot:
				if sh, err := protocol.DecodeShoot(m); err == nil {
					if hit, ok := h.ResolveShot(client, sh); ok {
						_ = conn.Write(ctx, websocket.MessageBinary,
							protocol.EncodeHit(hit))
					}
				}
```

- [ ] **Step 6: Run the suite to verify nothing regressed**

Run: `cd server && go test -race ./...`
Expected: PASS — all packages.

- [ ] **Step 7: Commit**

```bash
git add server/internal/hub/ server/internal/wsapi/wsapi.go
git commit -m "Wire Shoot handling and Hit broadcast into the server"
```

---

## Milestone check (end of Plan 2)

Run and confirm all pass:
- `cargo test --workspace` and `cargo clippy --workspace -- -D warnings`
- `cd server && go vet ./... && go test -race ./...`
- `cargo run -p exfil-sim --bin gen_corpus > protocol/corpus/sim_trace.json && git diff --exit-code protocol/corpus/sim_trace.json` (the sim is unchanged, so the corpus must not move)

Then `git push origin main`.

The result: a client that predicts and reconciles, a server that sends
delta-compressed interest-filtered snapshots and validates lag-compensated
shots. Plan 3 (loot, map, match lifecycle + Postgres + matchmaker, React shell,
anti-cheat) builds on this.

## Self-review notes

- **Spec coverage (Phases 5-10):** client prediction with input sequencing
  (5.3); reconciliation replaying unacked inputs (6.1); delta-compressed
  snapshots — codec, diff/apply, per-connection encoder, server wiring, Rust
  decode (7.1-7.5); radius interest management (8.1-8.2); remote interpolation
  with extrapolation fallback (9.1); shooting + lag compensation — geometry,
  ring buffer, rewind, hit registration, protocol, server wiring (10.1-10.6).
- **Cross-language determinism:** only the movement sim is mirrored across Go
  and Rust; Plan 2 does not change it, so the Plan 1 conformance corpora stay
  valid (verified in the milestone check). Hit geometry and delta logic are
  server-only and need no Rust mirror.
- **Concurrency:** every new `Loop` method that touches loop state
  (`SetPosForTest`, `RewindTo`, `ResolveShot`) takes `l.mu`; `ResolveShot`
  calls `RewindTo` (which locks) *before* taking the lock itself, to avoid a
  re-entrant deadlock. All Go tests run under `-race`.
- **Type consistency:** `Predictor`, `InterpBuffer`, `DeltaSnapshot`/
  `SnapPlayer`, `Shoot`/`Hit`, `WorldRing`, and the new `Loop` methods are used
  consistently across tasks; `FixedFromWire` is introduced in Task 7.2 where
  the delta `Apply` first needs it.
