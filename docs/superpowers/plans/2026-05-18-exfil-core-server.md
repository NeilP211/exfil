# Exfil — Plan 1 of 4: Deterministic Core & Authoritative Server

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build the deterministic simulation core (Rust + Go), an authoritative 64Hz Go tick loop, the custom binary protocol, and WebSocket transport — ending with a server a client can connect to that simulates deterministically.

**Architecture:** A pure deterministic simulation is implemented twice — once in Rust (`sim` crate, shared by the future WASM client) and once in Go (`server`). Both obey a written simulation contract (`protocol/SIMULATION.md`): Q16.16 fixed-point math, PCG32 RNG, fixed integration order. A versioned conformance corpus replays input streams against both and asserts identical per-tick state hashes. The Go server wraps its simulation in a fixed 64Hz tick loop draining per-client input queues, and exposes it over WebSockets framed with a custom binary protocol.

**Tech Stack:** Rust (Cargo workspace), Go 1.22+, `nhooyr.io/websocket`, custom binary protocol, GitHub Actions, Docker Compose.

**Scope:** Phases 0–4 of 17. This plan ends with a deterministic authoritative server reachable over WebSocket. Plans 2–4 (client prediction & netcode; game systems & persistence; verification & deployment) are written after this plan completes.

---

## Phase 0: Repository Scaffold

### Task 0.1: Cargo workspace + sim crate skeleton

**Files:**
- Create: `Cargo.toml`
- Create: `sim/Cargo.toml`
- Create: `sim/src/lib.rs`

- [ ] **Step 1: Create the workspace manifest**

`Cargo.toml`:
```toml
[workspace]
resolver = "2"
members = ["sim"]

[workspace.package]
edition = "2021"
license = "MIT"

[profile.release]
lto = true
```

- [ ] **Step 2: Create the sim crate manifest**

`sim/Cargo.toml`:
```toml
[package]
name = "exfil-sim"
version = "0.1.0"
edition.workspace = true

[lib]
crate-type = ["lib"]
```

- [ ] **Step 3: Create a placeholder lib**

`sim/src/lib.rs`:
```rust
//! Exfil deterministic simulation core.
//! See `protocol/SIMULATION.md` for the determinism contract.
```

- [ ] **Step 4: Verify it builds**

Run: `cargo build`
Expected: `Compiling exfil-sim v0.1.0` then `Finished`.

- [ ] **Step 5: Commit**

```bash
git add Cargo.toml sim/
git commit -m "Scaffold Cargo workspace and sim crate"
```

### Task 0.2: Go server module skeleton

**Files:**
- Create: `server/go.mod`
- Create: `server/cmd/exfil-server/main.go`

- [ ] **Step 1: Create the Go module**

Run: `cd server && go mod init github.com/NeilP211/exfil/server && cd ..`
Expected: creates `server/go.mod` with `go 1.22` (or installed version).

- [ ] **Step 2: Create the entrypoint**

`server/cmd/exfil-server/main.go`:
```go
package main

import "log"

func main() {
	log.Println("exfil-server: starting")
}
```

- [ ] **Step 3: Verify it builds and runs**

Run: `cd server && go build ./... && go run ./cmd/exfil-server && cd ..`
Expected: prints `exfil-server: starting`.

- [ ] **Step 4: Commit**

```bash
git add server/
git commit -m "Scaffold Go server module"
```

### Task 0.3: Repo hygiene — gitignore, README, Makefile

**Files:**
- Create: `.gitignore`
- Create: `README.md`
- Create: `Makefile`

- [ ] **Step 1: Create `.gitignore`**

```
/target
**/*.rs.bk
server/exfil-server
*.wasm
node_modules
.env
*.log
```

- [ ] **Step 2: Create `README.md`**

```markdown
# Exfil

An authoritative-server top-down extraction shooter, built to explore
competitive-shooter netcode: 64Hz tick rate, client-side prediction,
server reconciliation, lag compensation, and the peeker's-advantage window.

- **Server:** Go, deterministic simulation at a fixed 64Hz tick.
- **Client:** Rust compiled to WebAssembly — prediction & reconciliation.
- **Protocol:** custom binary WebSocket protocol with delta-compressed snapshots.

See `docs/superpowers/specs/` for the design and `docs/superpowers/plans/`
for the implementation plans.

## Build

```
make build   # build sim crate + Go server
make test    # run all tests
```
```

- [ ] **Step 3: Create `Makefile`**

```makefile
.PHONY: build test sim server

build: sim server

sim:
	cargo build

server:
	cd server && go build ./...

test:
	cargo test
	cd server && go test ./...
```

- [ ] **Step 4: Verify**

Run: `make build`
Expected: both the Rust crate and Go server build with no errors.

- [ ] **Step 5: Commit**

```bash
git add .gitignore README.md Makefile
git commit -m "Add repo hygiene: gitignore, README, Makefile"
```

### Task 0.4: GitHub Actions CI skeleton

**Files:**
- Create: `.github/workflows/ci.yml`

- [ ] **Step 1: Create the CI workflow**

`.github/workflows/ci.yml`:
```yaml
name: CI

on:
  push:
    branches: [main]
  pull_request:

jobs:
  rust:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: dtolnay/rust-toolchain@stable
        with:
          components: clippy
      - run: cargo build --workspace
      - run: cargo test --workspace
      - run: cargo clippy --workspace -- -D warnings

  go:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with:
          go-version: '1.22'
      - run: cd server && go build ./...
      - run: cd server && go vet ./...
      - run: cd server && go test ./...
```

- [ ] **Step 2: Commit**

```bash
git add .github/
git commit -m "Add GitHub Actions CI skeleton"
```

### Task 0.5: Docker Compose skeleton for dependencies

**Files:**
- Create: `docker-compose.yml`

- [ ] **Step 1: Create the compose file**

`docker-compose.yml`:
```yaml
services:
  postgres:
    image: postgres:16
    environment:
      POSTGRES_USER: exfil
      POSTGRES_PASSWORD: exfil
      POSTGRES_DB: exfil
    ports: ["5432:5432"]
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U exfil"]
      interval: 5s
      timeout: 3s
      retries: 5

  redis:
    image: redis:7
    ports: ["6379:6379"]
    healthcheck:
      test: ["CMD", "redis-cli", "ping"]
      interval: 5s
      timeout: 3s
      retries: 5
```

- [ ] **Step 2: Verify it parses**

Run: `docker compose config`
Expected: prints the resolved config with no errors. (Does not require Docker running.)

- [ ] **Step 3: Commit**

```bash
git add docker-compose.yml
git commit -m "Add Docker Compose skeleton for Postgres and Redis"
```

---

## Phase 1: Deterministic Simulation Core (`sim` crate)

The simulation contract is authored first, then the Rust implementation is built
test-first against it. The Go mirror is built in Phase 2.

### Task 1.1: Author the simulation contract

**Files:**
- Create: `protocol/SIMULATION.md`

- [ ] **Step 1: Write the contract**

`protocol/SIMULATION.md`:
```markdown
# Exfil Simulation Contract

This document fixes every detail the deterministic simulation depends on.
The Rust (`sim` crate) and Go (`server`) implementations MUST both obey it.
A change here is a breaking change and bumps `SIM_VERSION`.

`SIM_VERSION = 1`

## Fixed-point math

All positions, velocities, and scalars are **Q16.16 fixed-point**: a signed
32-bit integer where the low 16 bits are fractional. One whole unit = 65536.

- Add / subtract: native `i32` wrapping arithmetic.
- Multiply: `((a as i64) * (b as i64)) >> 16`, truncated toward zero, cast `i32`.
- Divide: `(((a as i64) << 16) / (b as i64))`, truncated toward zero, cast `i32`.

Overflow wraps (two's complement). The simulation must never rely on overflow.

## RNG

PCG32 (`pcg_oneseq` / XSH-RR 64→32 variant). State is a `u64`. Multiplier is
`6364136223846793005`. The increment is fixed at `1442695040888963407`.

Seeding: `state = 0`; step once; `state = state.wrapping_add(seed)`; step once.

Output: `xorshifted = (((state >> 18) ^ state) >> 27) as u32`,
`rot = (state >> 59) as u32`, result `= xorshifted.rotate_right(rot)`.

## World

The arena is a rectangle from `(0,0)` to `(ARENA_W, ARENA_H)` in whole units,
both equal to `100`. Players are points clamped to `[0, ARENA_*]`.

`MAX_PLAYERS = 6`. `WorldState.players` is a fixed slot array indexed `0..6`.
Iteration over players is always ascending slot order.

## Tick

`TICK_HZ = 64`. One tick advances `dt = 1/64` second. Movement per tick:

1. For each player slot `0..6` in ascending order, if the slot is occupied:
   a. Read its `PlayerInput` (move axes each in `{-1, 0, +1}`).
   b. `vel = normalize(move) * MOVE_SPEED`, where `MOVE_SPEED = 6` units/sec.
      Diagonal movement uses the fixed-point unit-diagonal factor
      `DIAG = 46341` (Q16.16 ≈ 0.70711); a diagonal axis value is multiplied
      by `DIAG`, a cardinal axis value by `1.0` (65536).
   c. `pos += vel * dt` (`dt` as Q16.16 = `1024`).
   d. Clamp `pos.x`, `pos.y` to `[0, ARENA_*]`.
2. Increment `WorldState.tick` by 1.

## State hash

`hash_world(world) -> u64` is FNV-1a over the little-endian bytes of, in order:
`tick (u32)`, then for each slot `0..6`: `occupied (u8)`, `pos.x (i32)`,
`pos.y (i32)`, `health (i32)`. FNV-1a offset basis `14695981039346656037`,
prime `1099511628211`.
```

- [ ] **Step 2: Commit**

```bash
git add protocol/SIMULATION.md
git commit -m "Author simulation determinism contract"
```

### Task 1.2: Q16.16 fixed-point type (Rust)

**Files:**
- Create: `sim/src/fixed.rs`
- Modify: `sim/src/lib.rs`
- Test: in `sim/src/fixed.rs` (`#[cfg(test)]` module)

- [ ] **Step 1: Write the failing test**

`sim/src/fixed.rs`:
```rust
//! Q16.16 fixed-point arithmetic. See protocol/SIMULATION.md.

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn from_int_and_back() {
        assert_eq!(Fixed::from_int(3).to_int(), 3);
        assert_eq!(Fixed::from_int(-7).to_int(), -7);
    }

    #[test]
    fn mul_truncates_toward_zero() {
        // 1.5 * 1.5 = 2.25 -> raw 0x2_4000
        let a = Fixed(0x1_8000);
        assert_eq!((a.mul(a)).0, 0x2_4000);
    }

    #[test]
    fn div_inverts_mul() {
        let six = Fixed::from_int(6);
        let two = Fixed::from_int(2);
        assert_eq!(six.div(two).to_int(), 3);
    }
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `cargo test -p exfil-sim fixed`
Expected: FAIL — `cannot find type Fixed`.

- [ ] **Step 3: Implement `Fixed`**

Prepend to `sim/src/fixed.rs` (above the test module):
```rust
pub const FRAC_BITS: u32 = 16;
pub const ONE: i32 = 1 << FRAC_BITS;

/// A Q16.16 signed fixed-point number.
#[derive(Clone, Copy, PartialEq, Eq, PartialOrd, Ord, Debug, Default)]
pub struct Fixed(pub i32);

impl Fixed {
    pub const fn from_int(n: i32) -> Self {
        Fixed(n << FRAC_BITS)
    }
    pub const fn to_int(self) -> i32 {
        self.0 >> FRAC_BITS
    }
    pub fn add(self, o: Fixed) -> Fixed {
        Fixed(self.0.wrapping_add(o.0))
    }
    pub fn sub(self, o: Fixed) -> Fixed {
        Fixed(self.0.wrapping_sub(o.0))
    }
    pub fn mul(self, o: Fixed) -> Fixed {
        Fixed(((self.0 as i64 * o.0 as i64) >> FRAC_BITS) as i32)
    }
    pub fn div(self, o: Fixed) -> Fixed {
        Fixed((((self.0 as i64) << FRAC_BITS) / o.0 as i64) as i32)
    }
    pub fn clamp_to(self, lo: Fixed, hi: Fixed) -> Fixed {
        Fixed(self.0.clamp(lo.0, hi.0))
    }
}
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `cargo test -p exfil-sim fixed`
Expected: PASS (3 tests).

- [ ] **Step 5: Wire into the crate**

Add to `sim/src/lib.rs`:
```rust
pub mod fixed;
```

- [ ] **Step 6: Commit**

```bash
git add sim/src/fixed.rs sim/src/lib.rs
git commit -m "Add Q16.16 fixed-point type to sim crate"
```

### Task 1.3: PCG32 deterministic RNG (Rust)

**Files:**
- Create: `sim/src/rng.rs`
- Modify: `sim/src/lib.rs`
- Test: in `sim/src/rng.rs`

- [ ] **Step 1: Write the failing test**

`sim/src/rng.rs`:
```rust
//! PCG32 deterministic RNG. See protocol/SIMULATION.md.

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn same_seed_same_sequence() {
        let mut a = Pcg32::seeded(42);
        let mut b = Pcg32::seeded(42);
        for _ in 0..100 {
            assert_eq!(a.next_u32(), b.next_u32());
        }
    }

    #[test]
    fn different_seed_diverges() {
        let mut a = Pcg32::seeded(1);
        let mut b = Pcg32::seeded(2);
        assert_ne!(a.next_u32(), b.next_u32());
    }

    #[test]
    fn next_u32_advances_state() {
        let mut r = Pcg32::seeded(7);
        let first = r.next_u32();
        let second = r.next_u32();
        assert_ne!(first, second);
    }
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `cargo test -p exfil-sim rng`
Expected: FAIL — `cannot find type Pcg32`.

- [ ] **Step 3: Implement `Pcg32`**

Prepend to `sim/src/rng.rs`:
```rust
const MULT: u64 = 6364136223846793005;
const INC: u64 = 1442695040888963407;

/// PCG32 (XSH-RR 64->32). Deterministic across platforms.
#[derive(Clone, Debug)]
pub struct Pcg32 {
    state: u64,
}

impl Pcg32 {
    pub fn seeded(seed: u64) -> Self {
        let mut r = Pcg32 { state: 0 };
        r.step();
        r.state = r.state.wrapping_add(seed);
        r.step();
        r
    }

    fn step(&mut self) {
        self.state = self.state.wrapping_mul(MULT).wrapping_add(INC);
    }

    pub fn next_u32(&mut self) -> u32 {
        let old = self.state;
        self.step();
        let xorshifted = (((old >> 18) ^ old) >> 27) as u32;
        let rot = (old >> 59) as u32;
        xorshifted.rotate_right(rot)
    }
}
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `cargo test -p exfil-sim rng`
Expected: PASS (3 tests).

- [ ] **Step 5: Wire in**

Add to `sim/src/lib.rs`:
```rust
pub mod rng;
```

- [ ] **Step 6: Commit**

```bash
git add sim/src/rng.rs sim/src/lib.rs
git commit -m "Add PCG32 deterministic RNG to sim crate"
```

### Task 1.4: World-state and input types (Rust)

**Files:**
- Create: `sim/src/world.rs`
- Modify: `sim/src/lib.rs`
- Test: in `sim/src/world.rs`

- [ ] **Step 1: Write the failing test**

`sim/src/world.rs`:
```rust
//! World state and player input types. See protocol/SIMULATION.md.

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn fresh_world_is_empty() {
        let w = WorldState::new();
        assert_eq!(w.tick, 0);
        assert!(w.players.iter().all(|p| !p.occupied));
    }

    #[test]
    fn spawn_occupies_a_slot() {
        let mut w = WorldState::new();
        w.spawn(2);
        assert!(w.players[2].occupied);
        assert_eq!(w.players[2].health, 100);
    }

    #[test]
    fn default_input_is_idle() {
        let i = PlayerInput::default();
        assert_eq!(i.move_x, 0);
        assert_eq!(i.move_y, 0);
    }
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `cargo test -p exfil-sim world`
Expected: FAIL — `cannot find type WorldState`.

- [ ] **Step 3: Implement the types**

Prepend to `sim/src/world.rs`:
```rust
use crate::fixed::Fixed;

pub const MAX_PLAYERS: usize = 6;
pub const ARENA: Fixed = Fixed::from_int(100);
pub const ARENA_ZERO: Fixed = Fixed(0);

/// One player's authoritative state.
#[derive(Clone, Copy, Debug, Default)]
pub struct PlayerState {
    pub occupied: bool,
    pub pos_x: Fixed,
    pub pos_y: Fixed,
    pub health: i32,
}

/// Per-tick input for one player. Move axes are each in {-1, 0, +1}.
#[derive(Clone, Copy, Debug, Default)]
pub struct PlayerInput {
    pub move_x: i8,
    pub move_y: i8,
}

/// The full authoritative world.
#[derive(Clone, Debug)]
pub struct WorldState {
    pub tick: u32,
    pub players: [PlayerState; MAX_PLAYERS],
}

impl WorldState {
    pub fn new() -> Self {
        WorldState { tick: 0, players: [PlayerState::default(); MAX_PLAYERS] }
    }

    /// Place a fresh player into `slot` at the arena centre.
    pub fn spawn(&mut self, slot: usize) {
        self.players[slot] = PlayerState {
            occupied: true,
            pos_x: Fixed::from_int(50),
            pos_y: Fixed::from_int(50),
            health: 100,
        };
    }
}

impl Default for WorldState {
    fn default() -> Self {
        Self::new()
    }
}
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `cargo test -p exfil-sim world`
Expected: PASS (3 tests).

- [ ] **Step 5: Wire in**

Add to `sim/src/lib.rs`:
```rust
pub mod world;
```

- [ ] **Step 6: Commit**

```bash
git add sim/src/world.rs sim/src/lib.rs
git commit -m "Add world-state and player-input types"
```

### Task 1.5: The simulation step (Rust)

**Files:**
- Create: `sim/src/step.rs`
- Modify: `sim/src/lib.rs`
- Test: in `sim/src/step.rs`

- [ ] **Step 1: Write the failing test**

`sim/src/step.rs`:
```rust
//! The deterministic tick step. See protocol/SIMULATION.md.

#[cfg(test)]
mod tests {
    use super::*;
    use crate::fixed::Fixed;
    use crate::world::{PlayerInput, WorldState, MAX_PLAYERS};

    fn idle() -> [PlayerInput; MAX_PLAYERS] {
        [PlayerInput::default(); MAX_PLAYERS]
    }

    #[test]
    fn step_increments_tick() {
        let mut w = WorldState::new();
        step(&mut w, &idle());
        assert_eq!(w.tick, 1);
    }

    #[test]
    fn moving_right_increases_x() {
        let mut w = WorldState::new();
        w.spawn(0);
        let start = w.players[0].pos_x;
        let mut inputs = idle();
        inputs[0].move_x = 1;
        step(&mut w, &inputs);
        assert!(w.players[0].pos_x > start);
    }

    #[test]
    fn idle_player_does_not_move() {
        let mut w = WorldState::new();
        w.spawn(0);
        let start = w.players[0].pos_x;
        step(&mut w, &idle());
        assert_eq!(w.players[0].pos_x, start);
    }

    #[test]
    fn movement_is_clamped_to_arena() {
        let mut w = WorldState::new();
        w.spawn(0);
        w.players[0].pos_x = Fixed::from_int(99);
        let mut inputs = idle();
        inputs[0].move_x = 1;
        for _ in 0..600 {
            step(&mut w, &inputs);
        }
        assert!(w.players[0].pos_x <= Fixed::from_int(100));
    }
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `cargo test -p exfil-sim step`
Expected: FAIL — `cannot find function step`.

- [ ] **Step 3: Implement `step`**

Prepend to `sim/src/step.rs`:
```rust
use crate::fixed::Fixed;
use crate::world::{PlayerInput, WorldState, ARENA, ARENA_ZERO, MAX_PLAYERS};

/// Q16.16 constants from the simulation contract.
const MOVE_SPEED: Fixed = Fixed::from_int(6); // units/sec
const DT: Fixed = Fixed(1024); // 1/64 sec in Q16.16
const DIAG: Fixed = Fixed(46341); // ~0.70711

/// Advance the world by exactly one 64Hz tick.
pub fn step(world: &mut WorldState, inputs: &[PlayerInput; MAX_PLAYERS]) {
    for slot in 0..MAX_PLAYERS {
        if !world.players[slot].occupied {
            continue;
        }
        let inp = inputs[slot];
        let diagonal = inp.move_x != 0 && inp.move_y != 0;
        let axis = |v: i8| -> Fixed {
            if v == 0 {
                Fixed(0)
            } else {
                let unit = if diagonal { DIAG } else { Fixed::from_int(1) };
                let signed = if v < 0 { Fixed(-unit.0) } else { unit };
                signed.mul(MOVE_SPEED).mul(DT)
            }
        };
        let dx = axis(inp.move_x);
        let dy = axis(inp.move_y);
        let p = &mut world.players[slot];
        p.pos_x = p.pos_x.add(dx).clamp_to(ARENA_ZERO, ARENA);
        p.pos_y = p.pos_y.add(dy).clamp_to(ARENA_ZERO, ARENA);
    }
    world.tick = world.tick.wrapping_add(1);
}
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `cargo test -p exfil-sim step`
Expected: PASS (4 tests).

- [ ] **Step 5: Wire in**

Add to `sim/src/lib.rs`:
```rust
pub mod step;
```

- [ ] **Step 6: Commit**

```bash
git add sim/src/step.rs sim/src/lib.rs
git commit -m "Add deterministic simulation step"
```

### Task 1.6: World-state hash (Rust)

**Files:**
- Create: `sim/src/hash.rs`
- Modify: `sim/src/lib.rs`
- Test: in `sim/src/hash.rs`

- [ ] **Step 1: Write the failing test**

`sim/src/hash.rs`:
```rust
//! FNV-1a hash of world state. See protocol/SIMULATION.md.

#[cfg(test)]
mod tests {
    use super::*;
    use crate::world::WorldState;

    #[test]
    fn equal_worlds_hash_equal() {
        let a = WorldState::new();
        let b = WorldState::new();
        assert_eq!(hash_world(&a), hash_world(&b));
    }

    #[test]
    fn spawn_changes_hash() {
        let mut a = WorldState::new();
        let before = hash_world(&a);
        a.spawn(0);
        assert_ne!(hash_world(&a), before);
    }
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `cargo test -p exfil-sim hash`
Expected: FAIL — `cannot find function hash_world`.

- [ ] **Step 3: Implement `hash_world`**

Prepend to `sim/src/hash.rs`:
```rust
use crate::world::WorldState;

const FNV_OFFSET: u64 = 14695981039346656037;
const FNV_PRIME: u64 = 1099511628211;

struct Fnv1a(u64);

impl Fnv1a {
    fn new() -> Self {
        Fnv1a(FNV_OFFSET)
    }
    fn write(&mut self, bytes: &[u8]) {
        for &b in bytes {
            self.0 ^= b as u64;
            self.0 = self.0.wrapping_mul(FNV_PRIME);
        }
    }
}

/// Deterministic hash of a world state, per the simulation contract.
pub fn hash_world(w: &WorldState) -> u64 {
    let mut h = Fnv1a::new();
    h.write(&w.tick.to_le_bytes());
    for p in &w.players {
        h.write(&[p.occupied as u8]);
        h.write(&p.pos_x.0.to_le_bytes());
        h.write(&p.pos_y.0.to_le_bytes());
        h.write(&p.health.to_le_bytes());
    }
    h.0
}
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `cargo test -p exfil-sim hash`
Expected: PASS (2 tests).

- [ ] **Step 5: Wire in**

Add to `sim/src/lib.rs`:
```rust
pub mod hash;
```

- [ ] **Step 6: Commit**

```bash
git add sim/src/hash.rs sim/src/lib.rs
git commit -m "Add deterministic world-state hash"
```

### Task 1.7: Determinism test — replay yields identical hashes

**Files:**
- Create: `sim/tests/determinism.rs`

- [ ] **Step 1: Write the test**

`sim/tests/determinism.rs`:
```rust
//! Replaying the same input stream must produce identical per-tick hashes.

use exfil_sim::hash::hash_world;
use exfil_sim::rng::Pcg32;
use exfil_sim::step::step;
use exfil_sim::world::{PlayerInput, WorldState, MAX_PLAYERS};

/// Build a pseudo-random but deterministic input stream of `ticks` frames.
fn input_stream(seed: u64, ticks: usize) -> Vec<[PlayerInput; MAX_PLAYERS]> {
    let mut rng = Pcg32::seeded(seed);
    let mut frames = Vec::with_capacity(ticks);
    for _ in 0..ticks {
        let mut frame = [PlayerInput::default(); MAX_PLAYERS];
        for slot in frame.iter_mut() {
            slot.move_x = (rng.next_u32() % 3) as i8 - 1;
            slot.move_y = (rng.next_u32() % 3) as i8 - 1;
        }
        frames.push(frame);
    }
    frames
}

fn run(stream: &[[PlayerInput; MAX_PLAYERS]]) -> Vec<u64> {
    let mut w = WorldState::new();
    for slot in 0..MAX_PLAYERS {
        w.spawn(slot);
    }
    let mut hashes = Vec::with_capacity(stream.len());
    for frame in stream {
        step(&mut w, frame);
        hashes.push(hash_world(&w));
    }
    hashes
}

#[test]
fn replay_is_identical() {
    let stream = input_stream(0xC0FFEE, 4096);
    let first = run(&stream);
    for _ in 0..10 {
        assert_eq!(run(&stream), first);
    }
}
```

- [ ] **Step 2: Run the test to verify it passes**

Run: `cargo test -p exfil-sim --test determinism`
Expected: PASS — the replay is identical across 10 runs.

- [ ] **Step 3: Commit**

```bash
git add sim/tests/determinism.rs
git commit -m "Add sim determinism replay test"
```

---

## Phase 2: Authoritative Go Tick Loop

The Go simulation mirrors the Rust `sim` crate exactly. Phase 3's conformance
corpus proves they agree; Phase 2 builds the Go mirror and the 64Hz loop.

### Task 2.1: Q16.16 fixed-point (Go)

**Files:**
- Create: `server/internal/fixedp/fixedp.go`
- Test: `server/internal/fixedp/fixedp_test.go`

- [ ] **Step 1: Write the failing test**

`server/internal/fixedp/fixedp_test.go`:
```go
package fixedp

import "testing"

func TestFromIntAndBack(t *testing.T) {
	if FromInt(3).ToInt() != 3 {
		t.Fatal("3 round-trip failed")
	}
	if FromInt(-7).ToInt() != -7 {
		t.Fatal("-7 round-trip failed")
	}
}

func TestMulTruncatesTowardZero(t *testing.T) {
	a := Fixed(0x18000) // 1.5
	if got := a.Mul(a); got != 0x24000 {
		t.Fatalf("1.5*1.5: want 0x24000 got %#x", int32(got))
	}
}

func TestDivInvertsMul(t *testing.T) {
	if FromInt(6).Div(FromInt(2)).ToInt() != 3 {
		t.Fatal("6/2 != 3")
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `cd server && go test ./internal/fixedp/`
Expected: FAIL — `undefined: FromInt`.

- [ ] **Step 3: Implement `fixedp`**

`server/internal/fixedp/fixedp.go`:
```go
// Package fixedp implements Q16.16 fixed-point math.
// It MUST match sim/src/fixed.rs — see protocol/SIMULATION.md.
package fixedp

const FracBits = 16
const One int32 = 1 << FracBits

// Fixed is a Q16.16 signed fixed-point number.
type Fixed int32

func FromInt(n int32) Fixed { return Fixed(n << FracBits) }
func (f Fixed) ToInt() int32 { return int32(f) >> FracBits }

func (f Fixed) Add(o Fixed) Fixed { return Fixed(int32(f) + int32(o)) }
func (f Fixed) Sub(o Fixed) Fixed { return Fixed(int32(f) - int32(o)) }

func (f Fixed) Mul(o Fixed) Fixed {
	return Fixed((int64(f) * int64(o)) >> FracBits)
}

func (f Fixed) Div(o Fixed) Fixed {
	return Fixed((int64(f) << FracBits) / int64(o))
}

func (f Fixed) ClampTo(lo, hi Fixed) Fixed {
	if f < lo {
		return lo
	}
	if f > hi {
		return hi
	}
	return f
}
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `cd server && go test ./internal/fixedp/`
Expected: PASS (3 tests).

- [ ] **Step 5: Commit**

```bash
git add server/internal/fixedp/
git commit -m "Add Q16.16 fixed-point to Go server"
```

### Task 2.2: PCG32 RNG (Go)

**Files:**
- Create: `server/internal/simrng/simrng.go`
- Test: `server/internal/simrng/simrng_test.go`

- [ ] **Step 1: Write the failing test**

`server/internal/simrng/simrng_test.go`:
```go
package simrng

import "testing"

func TestSameSeedSameSequence(t *testing.T) {
	a, b := Seeded(42), Seeded(42)
	for i := 0; i < 100; i++ {
		if a.NextU32() != b.NextU32() {
			t.Fatalf("diverged at %d", i)
		}
	}
}

func TestNextAdvances(t *testing.T) {
	r := Seeded(7)
	if r.NextU32() == r.NextU32() {
		t.Fatal("state did not advance")
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `cd server && go test ./internal/simrng/`
Expected: FAIL — `undefined: Seeded`.

- [ ] **Step 3: Implement `simrng`**

`server/internal/simrng/simrng.go`:
```go
// Package simrng implements PCG32. It MUST match sim/src/rng.rs.
package simrng

import "math/bits"

const mult uint64 = 6364136223846793005
const inc uint64 = 1442695040888963407

// Pcg32 is a deterministic PCG32 (XSH-RR 64->32) generator.
type Pcg32 struct{ state uint64 }

func Seeded(seed uint64) *Pcg32 {
	r := &Pcg32{}
	r.step()
	r.state += seed
	r.step()
	return r
}

func (r *Pcg32) step() { r.state = r.state*mult + inc }

func (r *Pcg32) NextU32() uint32 {
	old := r.state
	r.step()
	xorshifted := uint32(((old >> 18) ^ old) >> 27)
	rot := uint32(old >> 59)
	return bits.RotateLeft32(xorshifted, -int(rot))
}
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `cd server && go test ./internal/simrng/`
Expected: PASS (2 tests).

- [ ] **Step 5: Commit**

```bash
git add server/internal/simrng/
git commit -m "Add PCG32 RNG to Go server"
```

### Task 2.3: World state + simulation step (Go)

**Files:**
- Create: `server/internal/sim/sim.go`
- Test: `server/internal/sim/sim_test.go`

- [ ] **Step 1: Write the failing test**

`server/internal/sim/sim_test.go`:
```go
package sim

import (
	"testing"

	"github.com/NeilP211/exfil/server/internal/fixedp"
)

func idle() [MaxPlayers]PlayerInput { return [MaxPlayers]PlayerInput{} }

func TestStepIncrementsTick(t *testing.T) {
	w := NewWorld()
	in := idle()
	Step(&w, &in)
	if w.Tick != 1 {
		t.Fatalf("tick: want 1 got %d", w.Tick)
	}
}

func TestMovingRightIncreasesX(t *testing.T) {
	w := NewWorld()
	w.Spawn(0)
	start := w.Players[0].PosX
	in := idle()
	in[0].MoveX = 1
	Step(&w, &in)
	if w.Players[0].PosX <= start {
		t.Fatal("player did not move right")
	}
}

func TestMovementClampedToArena(t *testing.T) {
	w := NewWorld()
	w.Spawn(0)
	w.Players[0].PosX = fixedp.FromInt(99)
	in := idle()
	in[0].MoveX = 1
	for i := 0; i < 600; i++ {
		Step(&w, &in)
	}
	if w.Players[0].PosX > fixedp.FromInt(100) {
		t.Fatal("position not clamped")
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `cd server && go test ./internal/sim/`
Expected: FAIL — `undefined: NewWorld`.

- [ ] **Step 3: Implement `sim`**

`server/internal/sim/sim.go`:
```go
// Package sim is the Go authoritative simulation. It MUST match the Rust
// sim crate exactly — see protocol/SIMULATION.md.
package sim

import "github.com/NeilP211/exfil/server/internal/fixedp"

const MaxPlayers = 6

var (
	arena     = fixedp.FromInt(100)
	arenaZero = fixedp.Fixed(0)
	moveSpeed = fixedp.FromInt(6)
	dt        = fixedp.Fixed(1024)
	diag      = fixedp.Fixed(46341)
)

// PlayerState is one player's authoritative state.
type PlayerState struct {
	Occupied bool
	PosX     fixedp.Fixed
	PosY     fixedp.Fixed
	Health   int32
}

// PlayerInput is one player's per-tick input. Axes are each in {-1,0,+1}.
type PlayerInput struct {
	MoveX int8
	MoveY int8
}

// WorldState is the full authoritative world.
type WorldState struct {
	Tick    uint32
	Players [MaxPlayers]PlayerState
}

func NewWorld() WorldState { return WorldState{} }

// Spawn places a fresh player into slot at the arena centre.
func (w *WorldState) Spawn(slot int) {
	w.Players[slot] = PlayerState{
		Occupied: true,
		PosX:     fixedp.FromInt(50),
		PosY:     fixedp.FromInt(50),
		Health:   100,
	}
}

// Step advances the world by exactly one 64Hz tick.
func Step(w *WorldState, inputs *[MaxPlayers]PlayerInput) {
	for slot := 0; slot < MaxPlayers; slot++ {
		if !w.Players[slot].Occupied {
			continue
		}
		in := inputs[slot]
		diagonal := in.MoveX != 0 && in.MoveY != 0
		axis := func(v int8) fixedp.Fixed {
			if v == 0 {
				return 0
			}
			unit := fixedp.FromInt(1)
			if diagonal {
				unit = diag
			}
			if v < 0 {
				unit = -unit
			}
			return unit.Mul(moveSpeed).Mul(dt)
		}
		p := &w.Players[slot]
		p.PosX = p.PosX.Add(axis(in.MoveX)).ClampTo(arenaZero, arena)
		p.PosY = p.PosY.Add(axis(in.MoveY)).ClampTo(arenaZero, arena)
	}
	w.Tick++
}
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `cd server && go test ./internal/sim/`
Expected: PASS (3 tests).

- [ ] **Step 5: Commit**

```bash
git add server/internal/sim/
git commit -m "Add Go authoritative simulation mirror"
```

### Task 2.4: World-state hash (Go)

**Files:**
- Create: `server/internal/sim/hash.go`
- Test: `server/internal/sim/hash_test.go`

- [ ] **Step 1: Write the failing test**

`server/internal/sim/hash_test.go`:
```go
package sim

import "testing"

func TestEqualWorldsHashEqual(t *testing.T) {
	a, b := NewWorld(), NewWorld()
	if HashWorld(&a) != HashWorld(&b) {
		t.Fatal("equal worlds hashed differently")
	}
}

func TestSpawnChangesHash(t *testing.T) {
	a := NewWorld()
	before := HashWorld(&a)
	a.Spawn(0)
	if HashWorld(&a) == before {
		t.Fatal("spawn did not change hash")
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `cd server && go test ./internal/sim/ -run Hash`
Expected: FAIL — `undefined: HashWorld`.

- [ ] **Step 3: Implement `HashWorld`**

`server/internal/sim/hash.go`:
```go
package sim

import "encoding/binary"

const fnvOffset uint64 = 14695981039346656037
const fnvPrime uint64 = 1099511628211

type fnv1a uint64

func (h *fnv1a) write(b []byte) {
	for _, c := range b {
		*h ^= fnv1a(c)
		*h *= fnv1a(fnvPrime)
	}
}

// HashWorld is the deterministic world hash from the simulation contract.
func HashWorld(w *WorldState) uint64 {
	h := fnv1a(fnvOffset)
	var buf [4]byte
	binary.LittleEndian.PutUint32(buf[:], w.Tick)
	h.write(buf[:])
	for _, p := range w.Players {
		occ := byte(0)
		if p.Occupied {
			occ = 1
		}
		h.write([]byte{occ})
		binary.LittleEndian.PutUint32(buf[:], uint32(p.PosX))
		h.write(buf[:])
		binary.LittleEndian.PutUint32(buf[:], uint32(p.PosY))
		h.write(buf[:])
		binary.LittleEndian.PutUint32(buf[:], uint32(p.Health))
		h.write(buf[:])
	}
	return uint64(h)
}
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `cd server && go test ./internal/sim/ -run Hash`
Expected: PASS (2 tests).

- [ ] **Step 5: Commit**

```bash
git add server/internal/sim/hash.go server/internal/sim/hash_test.go
git commit -m "Add Go world-state hash"
```

### Task 2.5: Per-client input queue

**Files:**
- Create: `server/internal/game/inputqueue.go`
- Test: `server/internal/game/inputqueue_test.go`

- [ ] **Step 1: Write the failing test**

`server/internal/game/inputqueue_test.go`:
```go
package game

import (
	"testing"

	"github.com/NeilP211/exfil/server/internal/sim"
)

func TestQueueReturnsLatestThenHolds(t *testing.T) {
	q := NewInputQueue()
	q.Push(5, sim.PlayerInput{MoveX: 1})
	q.Push(6, sim.PlayerInput{MoveX: -1})

	got := q.TakeForTick()
	if got.MoveX != -1 {
		t.Fatalf("want latest input MoveX=-1 got %d", got.MoveX)
	}
	// With nothing new, the queue repeats the last applied input.
	held := q.TakeForTick()
	if held.MoveX != -1 {
		t.Fatalf("want held MoveX=-1 got %d", held.MoveX)
	}
}

func TestQueueDropsStaleSequenceNumbers(t *testing.T) {
	q := NewInputQueue()
	q.Push(10, sim.PlayerInput{MoveX: 1})
	q.Push(3, sim.PlayerInput{MoveX: -1}) // stale, ignored
	if q.TakeForTick().MoveX != 1 {
		t.Fatal("stale input was not dropped")
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `cd server && go test ./internal/game/`
Expected: FAIL — `undefined: NewInputQueue`.

- [ ] **Step 3: Implement `InputQueue`**

`server/internal/game/inputqueue.go`:
```go
// Package game holds the authoritative tick loop and per-client input queues.
package game

import "github.com/NeilP211/exfil/server/internal/sim"

// InputQueue holds the most recent input from one client. The tick loop calls
// TakeForTick once per tick; if no newer input arrived, the last one repeats.
type InputQueue struct {
	latest    sim.PlayerInput
	latestSeq uint32
	haveSeq   bool
}

func NewInputQueue() *InputQueue { return &InputQueue{} }

// Push records an input if its sequence number is newer than the last seen.
func (q *InputQueue) Push(seq uint32, in sim.PlayerInput) {
	if q.haveSeq && seq <= q.latestSeq {
		return
	}
	q.latest = in
	q.latestSeq = seq
	q.haveSeq = true
}

// TakeForTick returns the input the tick loop should apply this tick.
func (q *InputQueue) TakeForTick() sim.PlayerInput { return q.latest }

// LatestSeq reports the highest sequence number consumed (for acks).
func (q *InputQueue) LatestSeq() uint32 { return q.latestSeq }
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `cd server && go test ./internal/game/`
Expected: PASS (2 tests).

- [ ] **Step 5: Commit**

```bash
git add server/internal/game/inputqueue.go server/internal/game/inputqueue_test.go
git commit -m "Add per-client input queue"
```

### Task 2.6: Fixed-timestep 64Hz tick loop

**Files:**
- Create: `server/internal/game/loop.go`
- Test: `server/internal/game/loop_test.go`

- [ ] **Step 1: Write the failing test**

`server/internal/game/loop_test.go`:
```go
package game

import (
	"testing"

	"github.com/NeilP211/exfil/server/internal/sim"
)

func TestLoopAdvancesExactlyNTicks(t *testing.T) {
	loop := NewLoop()
	loop.AddPlayer(0)
	for i := 0; i < 128; i++ {
		loop.Tick()
	}
	if loop.World().Tick != 128 {
		t.Fatalf("want tick 128 got %d", loop.World().Tick)
	}
}

func TestLoopAppliesQueuedInput(t *testing.T) {
	loop := NewLoop()
	loop.AddPlayer(0)
	start := loop.World().Players[0].PosX
	loop.SubmitInput(0, 1, sim.PlayerInput{MoveX: 1})
	loop.Tick()
	if loop.World().Players[0].PosX <= start {
		t.Fatal("queued input was not applied")
	}
}

func TestLoopReplayIsDeterministic(t *testing.T) {
	run := func() uint64 {
		loop := NewLoop()
		for s := 0; s < sim.MaxPlayers; s++ {
			loop.AddPlayer(s)
		}
		for tk := uint32(1); tk <= 500; tk++ {
			for s := 0; s < sim.MaxPlayers; s++ {
				loop.SubmitInput(s, tk, sim.PlayerInput{
					MoveX: int8((int(tk)+s)%3 - 1),
					MoveY: int8((int(tk)+s*2)%3 - 1),
				})
			}
			loop.Tick()
		}
		w := loop.World()
		return sim.HashWorld(&w)
	}
	first := run()
	for i := 0; i < 10; i++ {
		if run() != first {
			t.Fatalf("run %d diverged", i)
		}
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `cd server && go test ./internal/game/ -run Loop`
Expected: FAIL — `undefined: NewLoop`.

- [ ] **Step 3: Implement `Loop`**

`server/internal/game/loop.go`:
```go
package game

import "github.com/NeilP211/exfil/server/internal/sim"

// TickHz is the fixed authoritative tick rate.
const TickHz = 64

// Loop is the authoritative game loop: one world, one input queue per slot.
type Loop struct {
	world  sim.WorldState
	queues [sim.MaxPlayers]*InputQueue
}

func NewLoop() *Loop {
	l := &Loop{world: sim.NewWorld()}
	for i := range l.queues {
		l.queues[i] = NewInputQueue()
	}
	return l
}

// AddPlayer spawns a player into the given slot.
func (l *Loop) AddPlayer(slot int) { l.world.Spawn(slot) }

// SubmitInput queues an input from a client for a slot.
func (l *Loop) SubmitInput(slot int, seq uint32, in sim.PlayerInput) {
	l.queues[slot].Push(seq, in)
}

// Tick drains the input queues and advances the world by one tick.
func (l *Loop) Tick() {
	var inputs [sim.MaxPlayers]sim.PlayerInput
	for slot := 0; slot < sim.MaxPlayers; slot++ {
		if l.world.Players[slot].Occupied {
			inputs[slot] = l.queues[slot].TakeForTick()
		}
	}
	sim.Step(&l.world, &inputs)
}

// World returns a copy of the current authoritative world.
func (l *Loop) World() sim.WorldState { return l.world }

// AckSeq returns the latest input sequence consumed for a slot.
func (l *Loop) AckSeq(slot int) uint32 { return l.queues[slot].LatestSeq() }
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `cd server && go test ./internal/game/ -run Loop`
Expected: PASS (3 tests).

- [ ] **Step 5: Commit**

```bash
git add server/internal/game/loop.go server/internal/game/loop_test.go
git commit -m "Add fixed-timestep 64Hz authoritative tick loop"
```

### Task 2.7: Real-time tick driver

**Files:**
- Create: `server/internal/game/driver.go`
- Test: `server/internal/game/driver_test.go`

- [ ] **Step 1: Write the failing test**

`server/internal/game/driver_test.go`:
```go
package game

import (
	"testing"
	"time"
)

func TestDriverRunsForDurationWithoutDropping(t *testing.T) {
	loop := NewLoop()
	loop.AddPlayer(0)
	d := NewDriver(loop)
	// Run ~0.5s of wall-clock; expect ~32 ticks, zero drops.
	stats := d.RunFor(500 * time.Millisecond)
	if stats.Drops != 0 {
		t.Fatalf("want 0 dropped ticks got %d", stats.Drops)
	}
	if stats.Ticks < 28 || stats.Ticks > 36 {
		t.Fatalf("want ~32 ticks got %d", stats.Ticks)
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `cd server && go test ./internal/game/ -run Driver`
Expected: FAIL — `undefined: NewDriver`.

- [ ] **Step 3: Implement `Driver`**

`server/internal/game/driver.go`:
```go
package game

import "time"

// TickInterval is the wall-clock duration of one 64Hz tick.
const TickInterval = time.Second / TickHz

// DriverStats summarises a driver run.
type DriverStats struct {
	Ticks int
	Drops int // ticks that ran late by more than one full interval
}

// Driver advances a Loop in real time at TickHz using a fixed accumulator.
type Driver struct{ loop *Loop }

func NewDriver(loop *Loop) *Driver { return &Driver{loop: loop} }

// RunFor advances the loop for approximately d of wall-clock time.
func (dr *Driver) RunFor(d time.Duration) DriverStats {
	var stats DriverStats
	start := time.Now()
	next := start.Add(TickInterval)
	for time.Since(start) < d {
		now := time.Now()
		if now.Before(next) {
			time.Sleep(next.Sub(now))
			now = time.Now()
		}
		dr.loop.Tick()
		stats.Ticks++
		// If we fell a full interval behind, count a drop and resync.
		if now.Sub(next) > TickInterval {
			stats.Drops++
			next = now.Add(TickInterval)
		} else {
			next = next.Add(TickInterval)
		}
	}
	return stats
}
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `cd server && go test ./internal/game/ -run Driver`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add server/internal/game/driver.go server/internal/game/driver_test.go
git commit -m "Add real-time 64Hz tick driver"
```

---

## Phase 3: Custom Binary Protocol

The protocol carries client inputs and server snapshots. Codecs are written in
Go and Rust and proven byte-identical by a conformance corpus.

### Task 3.1: Author the protocol document

**Files:**
- Create: `protocol/PROTOCOL.md`

- [ ] **Step 1: Write the protocol document**

`protocol/PROTOCOL.md`:
```markdown
# Exfil Wire Protocol

`PROTOCOL_VERSION = 1`. All multi-byte integers are **little-endian**.
Every message is a single WebSocket binary frame: `[type:u8][payload...]`.

## Message types

| Value | Name        | Direction        |
|-------|-------------|------------------|
| 0x01  | Hello       | client -> server |
| 0x02  | Welcome     | server -> client |
| 0x10  | Input       | client -> server |
| 0x20  | Snapshot    | server -> client |

## Hello (0x01)

`[type:u8=0x01][protocol_version:u8]`

## Welcome (0x02)

`[type:u8=0x02][slot:u8][tick:u32]` — the slot assigned to this client and
the server's current tick.

## Input (0x10)

`[type:u8=0x10][seq:u32][move_x:i8][move_y:i8]` — `move_x`/`move_y` each in
`{-1,0,+1}`.

## Snapshot (0x20)

`[type:u8=0x20][tick:u32][ack_seq:u32][player_count:u8]` followed by
`player_count` player records, each:
`[slot:u8][pos_x:i32][pos_y:i32][health:i32]`.

`ack_seq` is the highest Input `seq` the server has consumed from this client.
Phase 3 sends full snapshots; delta compression arrives in Plan 2.
```

- [ ] **Step 2: Commit**

```bash
git add protocol/PROTOCOL.md
git commit -m "Author binary wire protocol document"
```

### Task 3.2: Go protocol codec

**Files:**
- Create: `server/internal/protocol/protocol.go`
- Test: `server/internal/protocol/protocol_test.go`

- [ ] **Step 1: Write the failing test**

`server/internal/protocol/protocol_test.go`:
```go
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
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `cd server && go test ./internal/protocol/`
Expected: FAIL — `undefined: EncodeHello`.

- [ ] **Step 3: Implement the Go codec**

`server/internal/protocol/protocol.go`:
```go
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
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `cd server && go test ./internal/protocol/`
Expected: PASS (5 tests).

- [ ] **Step 5: Commit**

```bash
git add server/internal/protocol/
git commit -m "Add Go binary protocol codec"
```

### Task 3.3: Rust protocol codec

**Files:**
- Create: `protocol-rs/Cargo.toml`
- Create: `protocol-rs/src/lib.rs`
- Modify: `Cargo.toml` (workspace members)

- [ ] **Step 1: Add the crate to the workspace**

In `Cargo.toml`, change the members line to:
```toml
members = ["sim", "protocol-rs"]
```

- [ ] **Step 2: Create the crate manifest**

`protocol-rs/Cargo.toml`:
```toml
[package]
name = "exfil-protocol"
version = "0.1.0"
edition.workspace = true

[lib]
crate-type = ["lib"]
```

- [ ] **Step 3: Write the failing test**

`protocol-rs/src/lib.rs`:
```rust
//! Exfil binary wire protocol — Rust codec. See protocol/PROTOCOL.md.
//! MUST match server/internal/protocol/protocol.go.

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn hello_round_trip() {
        assert_eq!(decode_hello(&encode_hello()).unwrap(), PROTOCOL_VERSION);
    }

    #[test]
    fn input_round_trip() {
        let i = Input { seq: 4242, move_x: 1, move_y: -1 };
        assert_eq!(decode_input(&encode_input(i)).unwrap(), i);
    }

    #[test]
    fn snapshot_round_trip() {
        let s = Snapshot {
            tick: 99,
            ack_seq: 7,
            players: vec![
                SnapPlayer { slot: 0, pos_x: 100, pos_y: -200, health: 100 },
                SnapPlayer { slot: 3, pos_x: 5, pos_y: 6, health: 42 },
            ],
        };
        assert_eq!(decode_snapshot(&encode_snapshot(&s)).unwrap(), s);
    }

    #[test]
    fn decode_rejects_wrong_type() {
        assert!(decode_input(&[0x99]).is_err());
    }
}
```

- [ ] **Step 4: Run the test to verify it fails**

Run: `cargo test -p exfil-protocol`
Expected: FAIL — `cannot find function encode_hello`.

- [ ] **Step 5: Implement the Rust codec**

Prepend to `protocol-rs/src/lib.rs`:
```rust
pub const PROTOCOL_VERSION: u8 = 1;

pub const TYPE_HELLO: u8 = 0x01;
pub const TYPE_WELCOME: u8 = 0x02;
pub const TYPE_INPUT: u8 = 0x10;
pub const TYPE_SNAPSHOT: u8 = 0x20;

#[derive(Debug, PartialEq, Eq)]
pub struct DecodeError;

fn rd_u32(b: &[u8], off: usize) -> u32 {
    u32::from_le_bytes([b[off], b[off + 1], b[off + 2], b[off + 3]])
}

// --- Hello ---

pub fn encode_hello() -> Vec<u8> {
    vec![TYPE_HELLO, PROTOCOL_VERSION]
}

pub fn decode_hello(b: &[u8]) -> Result<u8, DecodeError> {
    if b.len() != 2 || b[0] != TYPE_HELLO {
        return Err(DecodeError);
    }
    Ok(b[1])
}

// --- Welcome ---

pub fn encode_welcome(slot: u8, tick: u32) -> Vec<u8> {
    let mut b = vec![TYPE_WELCOME, slot];
    b.extend_from_slice(&tick.to_le_bytes());
    b
}

pub fn decode_welcome(b: &[u8]) -> Result<(u8, u32), DecodeError> {
    if b.len() != 6 || b[0] != TYPE_WELCOME {
        return Err(DecodeError);
    }
    Ok((b[1], rd_u32(b, 2)))
}

// --- Input ---

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub struct Input {
    pub seq: u32,
    pub move_x: i8,
    pub move_y: i8,
}

pub fn encode_input(i: Input) -> Vec<u8> {
    let mut b = vec![TYPE_INPUT];
    b.extend_from_slice(&i.seq.to_le_bytes());
    b.push(i.move_x as u8);
    b.push(i.move_y as u8);
    b
}

pub fn decode_input(b: &[u8]) -> Result<Input, DecodeError> {
    if b.len() != 7 || b[0] != TYPE_INPUT {
        return Err(DecodeError);
    }
    Ok(Input {
        seq: rd_u32(b, 1),
        move_x: b[5] as i8,
        move_y: b[6] as i8,
    })
}

// --- Snapshot ---

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub struct SnapPlayer {
    pub slot: u8,
    pub pos_x: i32,
    pub pos_y: i32,
    pub health: i32,
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub struct Snapshot {
    pub tick: u32,
    pub ack_seq: u32,
    pub players: Vec<SnapPlayer>,
}

pub fn encode_snapshot(s: &Snapshot) -> Vec<u8> {
    let mut b = vec![TYPE_SNAPSHOT];
    b.extend_from_slice(&s.tick.to_le_bytes());
    b.extend_from_slice(&s.ack_seq.to_le_bytes());
    b.push(s.players.len() as u8);
    for p in &s.players {
        b.push(p.slot);
        b.extend_from_slice(&p.pos_x.to_le_bytes());
        b.extend_from_slice(&p.pos_y.to_le_bytes());
        b.extend_from_slice(&p.health.to_le_bytes());
    }
    b
}

pub fn decode_snapshot(b: &[u8]) -> Result<Snapshot, DecodeError> {
    if b.len() < 10 || b[0] != TYPE_SNAPSHOT {
        return Err(DecodeError);
    }
    let count = b[9] as usize;
    if b.len() != 10 + 13 * count {
        return Err(DecodeError);
    }
    let mut players = Vec::with_capacity(count);
    for i in 0..count {
        let off = 10 + 13 * i;
        players.push(SnapPlayer {
            slot: b[off],
            pos_x: rd_u32(b, off + 1) as i32,
            pos_y: rd_u32(b, off + 5) as i32,
            health: rd_u32(b, off + 9) as i32,
        });
    }
    Ok(Snapshot { tick: rd_u32(b, 1), ack_seq: rd_u32(b, 5), players })
}
```

- [ ] **Step 6: Run the test to verify it passes**

Run: `cargo test -p exfil-protocol`
Expected: PASS (4 tests).

- [ ] **Step 7: Commit**

```bash
git add Cargo.toml protocol-rs/
git commit -m "Add Rust binary protocol codec"
```

### Task 3.4: Protocol conformance corpus — Go generates, Rust matches

The corpus is generated by the Go codec (the source of truth for the wire
format) and committed. The Rust codec is then proven to reproduce it
byte-for-byte. No hex is hand-written.

**Files:**
- Create: `server/cmd/gen-protocol-corpus/main.go`
- Create: `protocol/corpus/messages.json` (generated)
- Create: `server/internal/protocol/conformance_test.go`
- Create: `protocol-rs/tests/conformance.rs`

- [ ] **Step 1: Write the Go corpus generator**

`server/cmd/gen-protocol-corpus/main.go`:
```go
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
```

- [ ] **Step 2: Generate the corpus**

Run: `cd server && go run ./cmd/gen-protocol-corpus > ../protocol/corpus/messages.json && cd ..`
Expected: `protocol/corpus/messages.json` exists with `hello`, `welcome`,
`input`, `snapshot`, and `version` keys, each message object carrying a `hex`
field. (Create the `protocol/corpus/` directory first if it does not exist.)

- [ ] **Step 3: Write the Go conformance test**

`server/internal/protocol/conformance_test.go`:
```go
package protocol

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func loadCorpus(t *testing.T) map[string]json.RawMessage {
	t.Helper()
	p := filepath.Join("..", "..", "..", "protocol", "corpus", "messages.json")
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read corpus: %v", err)
	}
	var c map[string]json.RawMessage
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatalf("parse corpus: %v", err)
	}
	return c
}

func corpusHex(t *testing.T, c map[string]json.RawMessage, key string) []byte {
	t.Helper()
	var obj struct{ Hex string }
	if err := json.Unmarshal(c[key], &obj); err != nil {
		t.Fatalf("corpus %s: %v", key, err)
	}
	b, err := hex.DecodeString(obj.Hex)
	if err != nil {
		t.Fatalf("corpus %s bad hex: %v", key, err)
	}
	return b
}

func TestGoDecodesGoldenCorpus(t *testing.T) {
	c := loadCorpus(t)

	if v, err := DecodeHello(corpusHex(t, c, "hello")); err != nil || v != ProtocolVersion {
		t.Errorf("hello: v=%d err=%v", v, err)
	}
	in, err := DecodeInput(corpusHex(t, c, "input"))
	if err != nil || in.Seq != 4242 || in.MoveX != 1 || in.MoveY != -1 {
		t.Errorf("input: %+v err=%v", in, err)
	}
	snap, err := DecodeSnapshot(corpusHex(t, c, "snapshot"))
	if err != nil || snap.Tick != 99 || snap.AckSeq != 7 || len(snap.Players) != 1 {
		t.Errorf("snapshot: %+v err=%v", snap, err)
	}
}
```

- [ ] **Step 4: Run the Go conformance test**

Run: `cd server && go test ./internal/protocol/ -run Conformance`
Expected: PASS — the Go codec round-trips its own golden corpus.

- [ ] **Step 5: Write the Rust conformance test**

`protocol-rs/tests/conformance.rs`:
```rust
//! The Rust codec must reproduce the exact golden bytes the Go codec wrote.

use exfil_protocol::*;

fn hex(bytes: &[u8]) -> String {
    bytes.iter().map(|b| format!("{:02x}", b)).collect()
}

/// Extract the `"hex"` value of the message object named `key` from the
/// corpus JSON. Each message object contains exactly one `"hex"` field, so
/// the first `"hex"` after the key name is that message's encoding.
fn corpus_hex(key: &str) -> String {
    let raw = std::fs::read_to_string(concat!(
        env!("CARGO_MANIFEST_DIR"),
        "/../protocol/corpus/messages.json"
    ))
    .expect("read corpus");
    let key_pos = raw.find(&format!("\"{key}\"")).expect("key present");
    let hex_pos = raw[key_pos..].find("\"hex\"").expect("hex field") + key_pos;
    let rest = &raw[hex_pos + 5..];
    let v_start = rest.find('"').unwrap() + 1;
    let v_end = rest[v_start..].find('"').unwrap();
    rest[v_start..v_start + v_end].to_string()
}

#[test]
fn hello_matches_corpus() {
    assert_eq!(hex(&encode_hello()), corpus_hex("hello"));
}

#[test]
fn welcome_matches_corpus() {
    assert_eq!(hex(&encode_welcome(2, 99)), corpus_hex("welcome"));
}

#[test]
fn input_matches_corpus() {
    let b = encode_input(Input { seq: 4242, move_x: 1, move_y: -1 });
    assert_eq!(hex(&b), corpus_hex("input"));
}

#[test]
fn snapshot_matches_corpus() {
    let s = Snapshot {
        tick: 99,
        ack_seq: 7,
        players: vec![SnapPlayer { slot: 0, pos_x: 100, pos_y: -200, health: 100 }],
    };
    assert_eq!(hex(&encode_snapshot(&s)), corpus_hex("snapshot"));
}
```

- [ ] **Step 6: Run the Rust conformance test**

Run: `cargo test -p exfil-protocol --test conformance`
Expected: PASS (4 tests) — the Rust codec produces byte-identical output to
the Go codec's golden corpus. A failure means the two codecs disagree on the
wire format; reconcile them against `protocol/PROTOCOL.md`.

- [ ] **Step 7: Commit**

```bash
git add server/cmd/gen-protocol-corpus/ protocol/corpus/messages.json server/internal/protocol/conformance_test.go protocol-rs/tests/conformance.rs
git commit -m "Add cross-language protocol conformance corpus"
```

### Task 3.5: Simulation conformance corpus — Go vs Rust agree

**Files:**
- Create: `sim/src/bin/gen_corpus.rs`
- Create: `protocol/corpus/sim_trace.json` (generated)
- Create: `server/internal/sim/conformance_test.go`

- [ ] **Step 1: Write the Rust generator for the simulation trace**

`sim/src/bin/gen_corpus.rs` (the `sim` crate's `src/bin/` directory makes this
an auto-discovered binary target named `gen_corpus`):
```rust
//! Prints protocol/corpus/sim_trace.json: a deterministic input stream and the
//! per-tick world hashes the Rust sim produces. The Go sim must reproduce them.

use exfil_sim::hash::hash_world;
use exfil_sim::rng::Pcg32;
use exfil_sim::step::step;
use exfil_sim::world::{PlayerInput, WorldState, MAX_PLAYERS};

fn main() {
    const TICKS: usize = 2000;
    let seed: u64 = 0x5EED_1234_ABCD_0001;

    let mut rng = Pcg32::seeded(seed);
    let mut world = WorldState::new();
    for s in 0..MAX_PLAYERS {
        world.spawn(s);
    }

    let mut frames: Vec<[(i8, i8); MAX_PLAYERS]> = Vec::with_capacity(TICKS);
    let mut hashes: Vec<u64> = Vec::with_capacity(TICKS);

    for _ in 0..TICKS {
        let mut inputs = [PlayerInput::default(); MAX_PLAYERS];
        let mut frame = [(0i8, 0i8); MAX_PLAYERS];
        for s in 0..MAX_PLAYERS {
            let mx = (rng.next_u32() % 3) as i8 - 1;
            let my = (rng.next_u32() % 3) as i8 - 1;
            inputs[s] = PlayerInput { move_x: mx, move_y: my };
            frame[s] = (mx, my);
        }
        step(&mut world, &inputs);
        frames.push(frame);
        hashes.push(hash_world(&world));
    }

    // Emit JSON by hand to avoid a serde dependency in the sim crate.
    let mut out = String::from("{\n");
    out.push_str(&format!("  \"seed\": {seed},\n"));
    out.push_str(&format!("  \"ticks\": {TICKS},\n"));
    out.push_str("  \"frames\": [\n");
    for (i, f) in frames.iter().enumerate() {
        let pairs: Vec<String> =
            f.iter().map(|(x, y)| format!("[{x},{y}]")).collect();
        let comma = if i + 1 < frames.len() { "," } else { "" };
        out.push_str(&format!("    [{}]{}\n", pairs.join(","), comma));
    }
    out.push_str("  ],\n  \"hashes\": [\n");
    for (i, h) in hashes.iter().enumerate() {
        let comma = if i + 1 < hashes.len() { "," } else { "" };
        out.push_str(&format!("    {h}{comma}\n"));
    }
    out.push_str("  ]\n}\n");

    print!("{out}");
}
```

- [ ] **Step 2: Generate the trace**

Run (from the repo root): `cargo run -p exfil-sim --bin gen_corpus > protocol/corpus/sim_trace.json`
Expected: `protocol/corpus/sim_trace.json` exists with `seed`, `ticks`,
`frames` (2000 entries), and `hashes` (2000 entries) arrays. The `Compiling…`
lines go to stderr; only the JSON reaches the file.

- [ ] **Step 3: Write the Go conformance test**

`server/internal/sim/conformance_test.go`:
```go
package sim

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

type simTrace struct {
	Seed   uint64    `json:"seed"`
	Ticks  int       `json:"ticks"`
	Frames [][][2]int8 `json:"frames"`
	Hashes []uint64  `json:"hashes"`
}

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
	for s := 0; s < MaxPlayers; s++ {
		w.Spawn(s)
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
```

- [ ] **Step 4: Run the Go conformance test**

Run: `cd server && go test ./internal/sim/ -run Conformance`
Expected: PASS — the Go simulation produces byte-identical world hashes to the
Rust simulation across all 2000 ticks. A failure here means the two
implementations have drifted; reconcile them against `protocol/SIMULATION.md`.

- [ ] **Step 5: Commit**

```bash
git add sim/src/bin/gen_corpus.rs protocol/corpus/sim_trace.json server/internal/sim/conformance_test.go
git commit -m "Add cross-language simulation conformance corpus"
```

---

## Phase 4: WebSocket Transport

The server accepts WebSocket connections, runs the protocol handshake, drives
one shared game loop, and broadcasts snapshots each tick.

### Task 4.1: Add the WebSocket dependency

**Files:**
- Modify: `server/go.mod`

- [ ] **Step 1: Add the dependency**

Run: `cd server && go get nhooyr.io/websocket@v1.8.11 && cd ..`
Expected: `go.mod` gains `require nhooyr.io/websocket v1.8.11` and `go.sum` is
written.

- [ ] **Step 2: Commit**

```bash
git add server/go.mod server/go.sum
git commit -m "Add nhooyr.io/websocket dependency"
```

### Task 4.2: Slot allocator

**Files:**
- Create: `server/internal/hub/slots.go`
- Test: `server/internal/hub/slots_test.go`

- [ ] **Step 1: Write the failing test**

`server/internal/hub/slots_test.go`:
```go
package hub

import (
	"testing"

	"github.com/NeilP211/exfil/server/internal/sim"
)

func TestAcquireGivesDistinctSlots(t *testing.T) {
	a := NewSlots()
	seen := map[int]bool{}
	for i := 0; i < sim.MaxPlayers; i++ {
		s, ok := a.Acquire()
		if !ok || seen[s] {
			t.Fatalf("acquire %d: slot=%d ok=%v", i, s, ok)
		}
		seen[s] = true
	}
	if _, ok := a.Acquire(); ok {
		t.Fatal("acquire past capacity should fail")
	}
}

func TestReleaseMakesSlotReusable(t *testing.T) {
	a := NewSlots()
	for i := 0; i < sim.MaxPlayers; i++ {
		a.Acquire()
	}
	a.Release(3)
	s, ok := a.Acquire()
	if !ok || s != 3 {
		t.Fatalf("want reused slot 3 got %d ok=%v", s, ok)
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `cd server && go test ./internal/hub/`
Expected: FAIL — `undefined: NewSlots`.

- [ ] **Step 3: Implement `Slots`**

`server/internal/hub/slots.go`:
```go
// Package hub wires WebSocket connections to the authoritative game loop.
package hub

import "github.com/NeilP211/exfil/server/internal/sim"

// Slots hands out distinct player slots 0..MaxPlayers-1.
type Slots struct{ used [sim.MaxPlayers]bool }

func NewSlots() *Slots { return &Slots{} }

// Acquire returns the lowest free slot, or ok=false if the game is full.
func (s *Slots) Acquire() (int, bool) {
	for i := 0; i < sim.MaxPlayers; i++ {
		if !s.used[i] {
			s.used[i] = true
			return i, true
		}
	}
	return 0, false
}

// Release frees a slot for reuse.
func (s *Slots) Release(slot int) { s.used[slot] = false }
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `cd server && go test ./internal/hub/`
Expected: PASS (2 tests).

- [ ] **Step 5: Commit**

```bash
git add server/internal/hub/slots.go server/internal/hub/slots_test.go
git commit -m "Add player slot allocator"
```

### Task 4.3: Hub — connection lifecycle and snapshot broadcast

**Files:**
- Create: `server/internal/hub/hub.go`
- Test: `server/internal/hub/hub_test.go`

- [ ] **Step 1: Write the failing test**

`server/internal/hub/hub_test.go`:
```go
package hub

import (
	"testing"

	"github.com/NeilP211/exfil/server/internal/game"
	"github.com/NeilP211/exfil/server/internal/protocol"
	"github.com/NeilP211/exfil/server/internal/sim"
)

func TestJoinAssignsSlotAndSpawns(t *testing.T) {
	h := NewHub(game.NewLoop())
	c, err := h.Join()
	if err != nil {
		t.Fatalf("join: %v", err)
	}
	if c.Slot < 0 || c.Slot >= sim.MaxPlayers {
		t.Fatalf("bad slot %d", c.Slot)
	}
	w := h.Loop().World()
	if !w.Players[c.Slot].Occupied {
		t.Fatal("join did not spawn the player")
	}
}

func TestLeaveFreesSlot(t *testing.T) {
	h := NewHub(game.NewLoop())
	c, _ := h.Join()
	h.Leave(c)
	w := h.Loop().World()
	if w.Players[c.Slot].Occupied {
		t.Fatal("leave did not despawn the player")
	}
}

func TestSnapshotForListsOccupiedPlayers(t *testing.T) {
	h := NewHub(game.NewLoop())
	c, _ := h.Join()
	h.SubmitInput(c, protocol.Input{Seq: 9, MoveX: 1})
	h.Loop().Tick()
	snap := h.SnapshotFor(c)
	if snap.AckSeq != 9 {
		t.Fatalf("want ack 9 got %d", snap.AckSeq)
	}
	if len(snap.Players) != 1 || snap.Players[0].Slot != uint8(c.Slot) {
		t.Fatalf("snapshot players wrong: %+v", snap.Players)
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `cd server && go test ./internal/hub/ -run 'Join|Leave|Snapshot'`
Expected: FAIL — `undefined: NewHub`.

- [ ] **Step 3: Implement `Hub`**

`server/internal/hub/hub.go`:
```go
package hub

import (
	"errors"
	"sync"

	"github.com/NeilP211/exfil/server/internal/game"
	"github.com/NeilP211/exfil/server/internal/protocol"
	"github.com/NeilP211/exfil/server/internal/sim"
)

// ErrGameFull is returned by Join when every slot is taken.
var ErrGameFull = errors.New("hub: game full")

// Client identifies one connected player by its slot.
type Client struct{ Slot int }

// Hub owns the slot allocator and mediates access to one game Loop.
type Hub struct {
	mu    sync.Mutex
	loop  *game.Loop
	slots *Slots
}

func NewHub(loop *game.Loop) *Hub {
	return &Hub{loop: loop, slots: NewSlots()}
}

// Loop exposes the underlying game loop (used by the driver and tests).
func (h *Hub) Loop() *game.Loop { return h.loop }

// Join assigns a slot, spawns the player, and returns a Client handle.
func (h *Hub) Join() (*Client, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	slot, ok := h.slots.Acquire()
	if !ok {
		return nil, ErrGameFull
	}
	h.loop.AddPlayer(slot)
	return &Client{Slot: slot}, nil
}

// Leave despawns the player and frees the slot.
func (h *Hub) Leave(c *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.slots.Release(c.Slot)
	h.loop.RemovePlayer(c.Slot)
}

// SubmitInput forwards a decoded client input to the loop.
func (h *Hub) SubmitInput(c *Client, in protocol.Input) {
	h.loop.SubmitInput(c.Slot, in.Seq, sim.PlayerInput{
		MoveX: in.MoveX,
		MoveY: in.MoveY,
	})
}

// SnapshotFor builds a full snapshot for a client from the current world.
func (h *Hub) SnapshotFor(c *Client) protocol.Snapshot {
	w := h.loop.World()
	snap := protocol.Snapshot{
		Tick:   w.Tick,
		AckSeq: h.loop.AckSeq(c.Slot),
	}
	for slot := 0; slot < sim.MaxPlayers; slot++ {
		p := w.Players[slot]
		if !p.Occupied {
			continue
		}
		snap.Players = append(snap.Players, protocol.SnapPlayer{
			Slot:   uint8(slot),
			PosX:   int32(p.PosX),
			PosY:   int32(p.PosY),
			Health: p.Health,
		})
	}
	return snap
}
```

- [ ] **Step 4: Add `RemovePlayer` to the loop**

The hub calls `loop.RemovePlayer`, which does not exist yet. Add to
`server/internal/game/loop.go`, after `AddPlayer`:
```go
// RemovePlayer despawns the player in the given slot and clears its input.
func (l *Loop) RemovePlayer(slot int) {
	l.world.Players[slot] = sim.PlayerState{}
	l.queues[slot] = NewInputQueue()
}
```

- [ ] **Step 5: Run the tests to verify they pass**

Run: `cd server && go test ./internal/hub/ ./internal/game/`
Expected: PASS — all hub and game tests, including the existing loop tests.

- [ ] **Step 6: Commit**

```bash
git add server/internal/hub/hub.go server/internal/hub/hub_test.go server/internal/game/loop.go
git commit -m "Add hub: connection lifecycle and snapshot construction"
```

### Task 4.4: WebSocket server endpoint

**Files:**
- Create: `server/internal/wsapi/wsapi.go`
- Test: `server/internal/wsapi/wsapi_test.go`

- [ ] **Step 1: Write the failing integration test**

`server/internal/wsapi/wsapi_test.go`:
```go
package wsapi

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"nhooyr.io/websocket"

	"github.com/NeilP211/exfil/server/internal/game"
	"github.com/NeilP211/exfil/server/internal/hub"
	"github.com/NeilP211/exfil/server/internal/protocol"
)

func TestHandshakeAndSnapshotFlow(t *testing.T) {
	h := hub.NewHub(game.NewLoop())
	srv := httptest.NewServer(NewHandler(h))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	url := "ws" + strings.TrimPrefix(srv.URL, "http")
	conn, _, err := websocket.Dial(ctx, url, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close(websocket.StatusNormalClosure, "")

	// Send Hello, expect Welcome.
	if err := conn.Write(ctx, websocket.MessageBinary, protocol.EncodeHello()); err != nil {
		t.Fatalf("write hello: %v", err)
	}
	_, msg, err := conn.Read(ctx)
	if err != nil {
		t.Fatalf("read welcome: %v", err)
	}
	slot, _, err := protocol.DecodeWelcome(msg)
	if err != nil {
		t.Fatalf("decode welcome: %v", err)
	}

	// Send an Input, then advance the loop, then expect a Snapshot.
	if err := conn.Write(ctx, websocket.MessageBinary,
		protocol.EncodeInput(protocol.Input{Seq: 1, MoveX: 1})); err != nil {
		t.Fatalf("write input: %v", err)
	}
	h.Loop().Tick()

	_, msg, err = conn.Read(ctx)
	if err != nil {
		t.Fatalf("read snapshot: %v", err)
	}
	snap, err := protocol.DecodeSnapshot(msg)
	if err != nil {
		t.Fatalf("decode snapshot: %v", err)
	}
	if len(snap.Players) != 1 || snap.Players[0].Slot != slot {
		t.Fatalf("snapshot did not include our player: %+v", snap)
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `cd server && go test ./internal/wsapi/`
Expected: FAIL — `undefined: NewHandler`.

- [ ] **Step 3: Implement the WebSocket handler**

`server/internal/wsapi/wsapi.go`:
```go
// Package wsapi exposes the game hub over WebSocket using the binary protocol.
package wsapi

import (
	"context"
	"errors"
	"net/http"
	"time"

	"nhooyr.io/websocket"

	"github.com/NeilP211/exfil/server/internal/hub"
	"github.com/NeilP211/exfil/server/internal/protocol"
)

// snapshotInterval is how often the server pushes a snapshot to each client.
const snapshotInterval = time.Second / 20

// NewHandler returns an http.Handler that serves the game over WebSocket.
func NewHandler(h *hub.Hub) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		serve(r.Context(), conn, h)
	})
}

func serve(ctx context.Context, conn *websocket.Conn, h *hub.Hub) {
	// Handshake: expect Hello, reply Welcome.
	_, msg, err := conn.Read(ctx)
	if err != nil || protocol.MessageTypeOf(msg) != protocol.TypeHello {
		conn.Close(websocket.StatusProtocolError, "expected hello")
		return
	}
	if _, err := protocol.DecodeHello(msg); err != nil {
		conn.Close(websocket.StatusProtocolError, "bad hello")
		return
	}

	client, err := h.Join()
	if err != nil {
		conn.Close(websocket.StatusTryAgainLater, "game full")
		return
	}
	defer h.Leave(client)

	w0 := h.Loop().World()
	welcome := protocol.EncodeWelcome(uint8(client.Slot), w0.Tick)
	if err := conn.Write(ctx, websocket.MessageBinary, welcome); err != nil {
		return
	}

	// Reader goroutine: decode inbound Input messages into the hub.
	readErr := make(chan error, 1)
	go func() {
		for {
			_, m, err := conn.Read(ctx)
			if err != nil {
				readErr <- err
				return
			}
			if protocol.MessageTypeOf(m) == protocol.TypeInput {
				if in, err := protocol.DecodeInput(m); err == nil {
					h.SubmitInput(client, in)
				}
			}
		}
	}()

	// Writer loop: push snapshots at snapshotInterval.
	ticker := time.NewTicker(snapshotInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case err := <-readErr:
			if err != nil && !errors.Is(err, context.Canceled) {
				conn.Close(websocket.StatusNormalClosure, "")
			}
			return
		case <-ticker.C:
			snap := protocol.EncodeSnapshot(h.SnapshotFor(client))
			if err := conn.Write(ctx, websocket.MessageBinary, snap); err != nil {
				return
			}
		}
	}
}
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `cd server && go test ./internal/wsapi/`
Expected: PASS. The test sends Hello, receives Welcome, sends an Input, and
receives a Snapshot containing its player.

- [ ] **Step 5: Commit**

```bash
git add server/internal/wsapi/
git commit -m "Add WebSocket endpoint with protocol handshake and snapshots"
```

### Task 4.5: Wire the server entrypoint

**Files:**
- Modify: `server/cmd/exfil-server/main.go`

- [ ] **Step 1: Replace the entrypoint**

`server/cmd/exfil-server/main.go`:
```go
package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"time"

	"github.com/NeilP211/exfil/server/internal/game"
	"github.com/NeilP211/exfil/server/internal/hub"
	"github.com/NeilP211/exfil/server/internal/wsapi"
)

func main() {
	addr := os.Getenv("EXFIL_ADDR")
	if addr == "" {
		addr = ":8080"
	}

	loop := game.NewLoop()
	h := hub.NewHub(loop)
	driver := game.NewDriver(loop)

	// Drive the authoritative 64Hz tick loop in the background.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	go func() {
		for ctx.Err() == nil {
			driver.RunFor(time.Second)
		}
	}()

	mux := http.NewServeMux()
	mux.Handle("/ws", wsapi.NewHandler(h))
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	srv := &http.Server{Addr: addr, Handler: mux}
	go func() {
		<-ctx.Done()
		shutCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutCtx)
	}()

	log.Printf("exfil-server: listening on %s (64Hz tick)", addr)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server error: %v", err)
	}
	log.Println("exfil-server: stopped")
}
```

- [ ] **Step 2: Verify the server builds and starts**

Run: `cd server && go build ./... && (EXFIL_ADDR=:8099 ./exfil-server & sleep 1; curl -sf localhost:8099/healthz && echo OK; kill %1) && cd ..`
Expected: prints the listening log line, then `OK`.

- [ ] **Step 3: Run the whole suite**

Run: `make test`
Expected: all Rust and Go tests pass.

- [ ] **Step 4: Commit**

```bash
git add server/cmd/exfil-server/main.go
git commit -m "Wire server entrypoint: 64Hz driver + WebSocket endpoint"
```

### Task 4.6: Update CI to cover the conformance corpus

**Files:**
- Modify: `.github/workflows/ci.yml`

- [ ] **Step 1: Add corpus-regeneration checks to CI**

In `.github/workflows/ci.yml`, in the `rust` job, after the `cargo test` step,
add a step that regenerates the simulation corpus and fails if it changed
(guarding against un-committed corpus drift):
```yaml
      - name: Verify sim corpus is up to date
        run: |
          cargo run -p exfil-sim --bin gen_corpus > protocol/corpus/sim_trace.json
          git diff --exit-code protocol/corpus/sim_trace.json
```

In the `go` job, after the `go test` step, add the matching check for the
protocol corpus:
```yaml
      - name: Verify protocol corpus is up to date
        run: |
          cd server && go run ./cmd/gen-protocol-corpus > ../protocol/corpus/messages.json
          git diff --exit-code protocol/corpus/messages.json
```

- [ ] **Step 2: Commit**

```bash
git add .github/workflows/ci.yml
git commit -m "CI: verify simulation conformance corpus is current"
```

---

## Milestone check (end of Plan 1)

After Task 4.6, the following must all hold. Run `make test` and confirm:

- The Rust `sim` crate and Go `sim` package produce identical per-tick world
  hashes across the 2000-tick conformance corpus.
- The Go and Rust protocol codecs produce byte-identical encodings for every
  message in `protocol/corpus/messages.json`.
- The 64Hz driver runs for a wall-clock duration with zero dropped ticks.
- The server accepts a WebSocket connection, completes the Hello/Welcome
  handshake, applies client inputs to the authoritative loop, and broadcasts
  snapshots.
- `cargo clippy --workspace -- -D warnings` and `go vet ./...` are clean.

Report the verified build/test status. This is the foundation Plan 2 (client
prediction, reconciliation, delta snapshots, interest management, interpolation,
lag compensation) builds on.

---

## Self-review notes

- **Spec coverage (Phases 0–4):** scaffold (0.1–0.5), simulation contract +
  deterministic core (1.1–1.7), Go authoritative 64Hz loop + input queue
  (2.1–2.7), binary protocol with Go+Rust codecs and conformance corpus
  (3.1–3.5), WebSocket transport and connection lifecycle (4.1–4.6). Phases
  5–17 are covered by Plans 2–4, written on completion of this plan.
- **Cross-language determinism** (spec §3) is implemented as the
  `protocol/SIMULATION.md` contract plus two conformance corpora (3.4 message
  bytes, 3.5 simulation hashes), both enforced in CI (4.6).
- **Type consistency:** `Fixed`/`fixedp.Fixed`, `WorldState`/`sim.WorldState`,
  `PlayerInput`, `Snapshot`/`SnapPlayer`, `Input`, and `Loop` methods
  (`AddPlayer`, `RemovePlayer`, `SubmitInput`, `Tick`, `World`, `AckSeq`) are
  used consistently across tasks. `RemovePlayer` is introduced in Task 4.3
  Step 4 where the hub first needs it.
- **Known caveats for the implementer:** the JSON `hex` strings in Task 3.4 and
  the seed line in Task 3.5 contain explicit "fix this" notes — follow them so
  no placeholder text reaches the committed files. If a conformance test fails,
  the codec/sim is the source of truth over a hand-written corpus value.
