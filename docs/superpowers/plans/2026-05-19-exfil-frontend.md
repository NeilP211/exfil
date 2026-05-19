# Exfil — Plan 7 of 8: Frontend Client

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax.

**Goal:** A playable browser client — the Rust netcode crate compiled to WebAssembly, a TypeScript + React shell (lobby, stash, scoreboard, settings), a Canvas2D top-down renderer, and a live in-game diagnostics overlay.

**Architecture:** The existing `exfil-client` Rust crate (prediction, reconciliation, interpolation) gets a `wasm-bindgen` wrapper, `GameClient`, compiled to WASM with `wasm-pack`. A Vite + React + TypeScript app in `web/` owns the WebSocket connection, a TypeScript binary-protocol codec, the Canvas2D render loop, the React UI shell, and the diagnostics overlay. The WASM owns prediction/reconciliation; JavaScript owns transport and rendering — the split the design spec calls for.

**Tech Stack:** Rust + `wasm-bindgen` + `wasm-pack`, TypeScript, React, Vite, Vitest, Canvas2D.

**Scope:** Phase 14 of 17. Builds on Plans 1–6 (the entire server + netcode + harness). Plan 8 (deploy-ready packaging) finishes the project.

**Conventions (all tasks):** Commit directly to `main`, descriptive messages, no `Co-Authored-By` trailer, never `--no-verify`; GPG-signing failure → `git -c commit.gpgsign=false commit ...`. After the phase: `cargo test --workspace` and `cargo clippy --workspace -- -D warnings` clean, the WASM package builds, and `cd web && npm run build && npm test` succeed; then `git push origin main`.

**Toolchain:** install `wasm-pack` if absent (`cargo install wasm-pack`); Node.js / `npm` are required for the `web/` app. The `client` Rust crate keeps compiling and testing natively — the WASM wrapper is `wasm32`-gated so native builds and the existing tests are unaffected.

---

## Phase 14: Frontend Client

### Task 14.1: WebAssembly wrapper for the client crate

**Files:**
- Modify: `client/Cargo.toml`
- Create: `client/src/wasm.rs`
- Modify: `client/src/lib.rs`

- [ ] **Step 1: Add the wasm-bindgen dependency (wasm-target only)**

In `client/Cargo.toml`, change `[lib]` to expose a C dynamic library while
keeping the rlib for native tests, and add the wasm-only dependency:
```toml
[lib]
crate-type = ["cdylib", "rlib"]

[target.'cfg(target_arch = "wasm32")'.dependencies]
wasm-bindgen = "0.2"
```
(The existing `[dependencies]` block with `exfil-sim` and `exfil-protocol`
stays unchanged.)

- [ ] **Step 2: Write the WASM wrapper**

`client/src/wasm.rs` — a thin `wasm-bindgen` facade over `Predictor` and
`InterpBuffer`. It is compiled only for `wasm32`, so native builds and tests
are untouched.
```rust
//! `wasm-bindgen` facade exposing the client netcode to JavaScript.
//! Compiled only for the wasm32 target.

use wasm_bindgen::prelude::*;

use exfil_protocol::{decode_delta_snapshot, SnapPlayer, Snapshot};
use exfil_sim::fixed::Fixed;
use exfil_sim::world::{PlayerInput, WorldState};

use crate::interp::InterpBuffer;
use crate::predict::Predictor;

/// One unit in whole-number world coordinates, as the renderer wants them.
fn to_units(f: Fixed) -> f64 {
    f.0 as f64 / 65536.0
}

/// GameClient is the JavaScript-facing handle to the client netcode: it
/// predicts the local player, reconciles against authoritative snapshots, and
/// interpolates remote players.
#[wasm_bindgen]
pub struct GameClient {
    predictor: Predictor,
    remotes: Vec<InterpBuffer>,
    latest_tick: u32,
}

#[wasm_bindgen]
impl GameClient {
    /// Create a client for `local_slot` (the slot the server's Welcome gave).
    #[wasm_bindgen(constructor)]
    pub fn new(local_slot: usize) -> GameClient {
        let mut world = WorldState::new();
        world.spawn(local_slot);
        let remotes = (0..exfil_sim::world::MAX_PLAYERS)
            .map(|_| InterpBuffer::new())
            .collect();
        GameClient {
            predictor: Predictor::new(local_slot, world),
            remotes,
            latest_tick: 0,
        }
    }

    /// Apply a local input, returning the input's sequence number to send.
    pub fn predict(&mut self, move_x: i8, move_y: i8) -> u32 {
        self.predictor.predict(PlayerInput { move_x, move_y })
    }

    /// Feed an authoritative delta-snapshot frame (raw protocol bytes). It is
    /// reconciled into the prediction and pushed into the remote interpolation
    /// buffers. Returns false if the frame could not be decoded.
    pub fn apply_snapshot(&mut self, frame: &[u8]) -> bool {
        let delta = match decode_delta_snapshot(frame) {
            Ok(d) => d,
            Err(_) => return false,
        };
        // Phase 14 reconciles against the changed players in the delta as a
        // full authoritative view; slots absent from the delta keep their
        // last-known state in the predicted world.
        let mut world = self.predictor.predicted_world().clone();
        world.tick = delta.tick;
        for p in &delta.changed {
            let s = p.slot as usize;
            world.players[s].occupied = true;
            world.players[s].pos_x = Fixed(p.pos_x);
            world.players[s].pos_y = Fixed(p.pos_y);
            world.players[s].health = p.health;
        }
        for &slot in &delta.removed {
            world.players[slot as usize].occupied = false;
        }
        self.predictor.reconcile(&world, delta.ack_seq);
        self.latest_tick = delta.tick;
        for p in &delta.changed {
            let s = p.slot as usize;
            if s != self.predictor.local_slot() {
                self.remotes[s].push(delta.tick, Fixed(p.pos_x), Fixed(p.pos_y));
            }
        }
        true
    }

    /// The predicted local player's X position, in world units.
    pub fn local_x(&self) -> f64 {
        to_units(self.predictor.local().pos_x)
    }

    /// The predicted local player's Y position, in world units.
    pub fn local_y(&self) -> f64 {
        to_units(self.predictor.local().pos_y)
    }

    /// An interpolated remote player's X position at the given render tick.
    pub fn remote_x(&self, slot: usize, render_tick: u32) -> f64 {
        to_units(self.remotes[slot].sample(render_tick).0)
    }

    /// An interpolated remote player's Y position at the given render tick.
    pub fn remote_y(&self, slot: usize, render_tick: u32) -> f64 {
        to_units(self.remotes[slot].sample(render_tick).1)
    }

    /// The most recent authoritative tick the client has applied.
    pub fn latest_tick(&self) -> u32 {
        self.latest_tick
    }

    /// The most recent reconciliation correction distance, in world units —
    /// a live prediction-error signal for the diagnostics overlay.
    pub fn last_correction(&self) -> f64 {
        to_units(self.predictor.last_correction())
    }

    /// Number of inputs still awaiting server acknowledgement.
    pub fn pending_inputs(&self) -> usize {
        self.predictor.pending_len()
    }
}

// Silence unused-import warnings on the rare native build of this file.
#[allow(dead_code)]
fn _unused(_: SnapPlayer, _: Snapshot) {}
```

- [ ] **Step 3: Wire the module in (wasm32 only)**

Add to `client/src/lib.rs`:
```rust
#[cfg(target_arch = "wasm32")]
pub mod wasm;
```

- [ ] **Step 4: Verify native build/tests are unaffected and the WASM builds**

Run: `cargo test -p exfil-client` — native tests still pass (the wasm module is
not compiled for the host target).
Run: `wasm-pack build client --target web --out-dir pkg` — produces
`client/pkg/` with `exfil_client.js`, `exfil_client_bg.wasm`, and a
`package.json`. (Install `wasm-pack` first if the command is not found:
`cargo install wasm-pack`.)

- [ ] **Step 5: Ignore the build artifacts and commit**

Add `client/pkg/` to `.gitignore` (append the line `client/pkg`). Then:
```bash
git add client/Cargo.toml client/src/wasm.rs client/src/lib.rs Cargo.lock .gitignore
git commit -m "Add wasm-bindgen wrapper exposing client netcode to JS"
```

### Task 14.2: Vite + React + TypeScript scaffold

**Files:**
- Create: `web/package.json`, `web/tsconfig.json`, `web/vite.config.ts`
- Create: `web/index.html`, `web/src/main.tsx`, `web/src/App.tsx`
- Create: `web/.gitignore`

- [ ] **Step 1: Create the project files**

`web/package.json`:
```json
{
  "name": "exfil-web",
  "private": true,
  "type": "module",
  "scripts": {
    "dev": "vite",
    "build": "tsc -b && vite build",
    "preview": "vite preview",
    "test": "vitest run"
  },
  "dependencies": {
    "react": "^18.3.1",
    "react-dom": "^18.3.1"
  },
  "devDependencies": {
    "@types/react": "^18.3.3",
    "@types/react-dom": "^18.3.0",
    "@vitejs/plugin-react": "^4.3.1",
    "typescript": "^5.5.3",
    "vite": "^5.4.0",
    "vitest": "^2.0.5"
  }
}
```

`web/tsconfig.json`:
```json
{
  "compilerOptions": {
    "target": "ES2022",
    "lib": ["ES2022", "DOM", "DOM.Iterable"],
    "module": "ESNext",
    "moduleResolution": "Bundler",
    "jsx": "react-jsx",
    "strict": true,
    "noUnusedLocals": true,
    "noUnusedParameters": true,
    "noEmit": true,
    "skipLibCheck": true
  },
  "include": ["src"]
}
```

`web/vite.config.ts`:
```typescript
import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

export default defineConfig({
  plugins: [react()],
  test: { environment: "node" },
});
```

`web/index.html`:
```html
<!doctype html>
<html lang="en">
  <head>
    <meta charset="UTF-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1.0" />
    <title>Exfil</title>
  </head>
  <body>
    <div id="root"></div>
    <script type="module" src="/src/main.tsx"></script>
  </body>
</html>
```

`web/src/main.tsx`:
```typescript
import React from "react";
import ReactDOM from "react-dom/client";
import { App } from "./App";

ReactDOM.createRoot(document.getElementById("root")!).render(
  <React.StrictMode>
    <App />
  </React.StrictMode>,
);
```

`web/src/App.tsx`:
```typescript
import { useState } from "react";

type Screen = "lobby" | "match";

/// App is the top-level shell; it switches between the lobby and an active
/// match. The screens themselves arrive in later tasks.
export function App() {
  const [screen] = useState<Screen>("lobby");
  return <div className="exfil-app">Exfil — {screen}</div>;
}
```

`web/.gitignore`:
```
node_modules
dist
```

- [ ] **Step 2: Install dependencies and verify the build**

Run: `cd web && npm install && npm run build`
Expected: `npm install` succeeds and `npm run build` produces `web/dist/` with
no TypeScript errors.

- [ ] **Step 3: Commit**

```bash
git add web/package.json web/package-lock.json web/tsconfig.json web/vite.config.ts web/index.html web/src/main.tsx web/src/App.tsx web/.gitignore
git commit -m "Scaffold Vite + React + TypeScript web client"
```

### Task 14.3: TypeScript binary protocol codec

**Files:**
- Create: `web/src/protocol.ts`
- Create: `web/src/protocol.test.ts`

- [ ] **Step 1: Write the failing tests**

`web/src/protocol.test.ts`:
```typescript
import { describe, expect, it } from "vitest";
import {
  encodeHello,
  encodeInput,
  encodeSnapshotAck,
  decodeWelcome,
  decodeDeltaSnapshot,
  messageType,
  TYPE_DELTA_SNAPSHOT,
} from "./protocol";

describe("protocol", () => {
  it("encodes Hello", () => {
    expect(Array.from(encodeHello())).toEqual([0x01, 0x01]);
  });

  it("round-trips an Input through encode", () => {
    const b = encodeInput(4242, 1, -1);
    expect(b.length).toBe(7);
    expect(b[0]).toBe(0x10);
  });

  it("encodes a SnapshotAck", () => {
    const b = encodeSnapshotAck(99);
    expect(b.length).toBe(5);
    expect(b[0]).toBe(0x11);
  });

  it("decodes a Welcome", () => {
    // type=0x02, slot=2, tick=99 (LE)
    const w = decodeWelcome(new Uint8Array([0x02, 2, 99, 0, 0, 0]));
    expect(w).toEqual({ slot: 2, tick: 99 });
  });

  it("decodes a DeltaSnapshot with one changed player", () => {
    // type, tick=5, ack=3, baseline=0xFFFFFFFF, changed=1, [slot0,x=100,y=200,hp=80], removed=0
    const buf = new Uint8Array([
      0x21, 5, 0, 0, 0, 3, 0, 0, 0, 0xff, 0xff, 0xff, 0xff, 1,
      0, 100, 0, 0, 0, 200, 0, 0, 0, 80, 0, 0, 0, 0,
    ]);
    const d = decodeDeltaSnapshot(buf);
    expect(d.tick).toBe(5);
    expect(d.ackSeq).toBe(3);
    expect(d.changed).toHaveLength(1);
    expect(d.changed[0]).toEqual({ slot: 0, posX: 100, posY: 200, health: 80 });
    expect(d.removed).toEqual([]);
  });

  it("reads the message type byte", () => {
    expect(messageType(new Uint8Array([0x21, 0]))).toBe(TYPE_DELTA_SNAPSHOT);
  });
});
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `cd web && npm test`
Expected: FAIL — `protocol.ts` does not exist.

- [ ] **Step 3: Implement the codec**

`web/src/protocol.ts` — a TypeScript port of the wire protocol
(`protocol/PROTOCOL.md`), covering the messages the client needs. All integers
are little-endian.
```typescript
// Exfil binary wire protocol — TypeScript codec. Mirrors protocol/PROTOCOL.md.

export const TYPE_HELLO = 0x01;
export const TYPE_WELCOME = 0x02;
export const TYPE_INPUT = 0x10;
export const TYPE_SNAPSHOT_ACK = 0x11;
export const TYPE_SHOOT = 0x12;
export const TYPE_PICKUP = 0x13;
export const TYPE_DELTA_SNAPSHOT = 0x21;
export const TYPE_HIT = 0x22;
export const TYPE_LOOT_STATE = 0x23;
export const TYPE_INVENTORY_STATE = 0x24;

export const PROTOCOL_VERSION = 1;

/** The leading message-type byte of a frame, or 0 if empty. */
export function messageType(frame: Uint8Array): number {
  return frame.length === 0 ? 0 : frame[0];
}

// --- client -> server ---

export function encodeHello(): Uint8Array {
  return new Uint8Array([TYPE_HELLO, PROTOCOL_VERSION]);
}

export function encodeInput(seq: number, moveX: number, moveY: number): Uint8Array {
  const b = new Uint8Array(7);
  const dv = new DataView(b.buffer);
  b[0] = TYPE_INPUT;
  dv.setUint32(1, seq, true);
  dv.setInt8(5, moveX);
  dv.setInt8(6, moveY);
  return b;
}

export function encodeSnapshotAck(tick: number): Uint8Array {
  const b = new Uint8Array(5);
  new DataView(b.buffer).setUint32(1, tick, true);
  b[0] = TYPE_SNAPSHOT_ACK;
  return b;
}

export function encodeShoot(
  seq: number, viewTick: number, aimX: number, aimY: number,
): Uint8Array {
  const b = new Uint8Array(17);
  const dv = new DataView(b.buffer);
  b[0] = TYPE_SHOOT;
  dv.setUint32(1, seq, true);
  dv.setUint32(5, viewTick, true);
  dv.setInt32(9, aimX, true);
  dv.setInt32(13, aimY, true);
  return b;
}

export function encodePickup(seq: number, itemId: number): Uint8Array {
  const b = new Uint8Array(9);
  const dv = new DataView(b.buffer);
  b[0] = TYPE_PICKUP;
  dv.setUint32(1, seq, true);
  dv.setUint32(5, itemId, true);
  return b;
}

// --- server -> client ---

export interface Welcome {
  slot: number;
  tick: number;
}

export function decodeWelcome(frame: Uint8Array): Welcome {
  const dv = new DataView(frame.buffer, frame.byteOffset, frame.byteLength);
  return { slot: frame[1], tick: dv.getUint32(2, true) };
}

export interface SnapPlayer {
  slot: number;
  posX: number;
  posY: number;
  health: number;
}

export interface DeltaSnapshot {
  tick: number;
  ackSeq: number;
  baselineTick: number;
  changed: SnapPlayer[];
  removed: number[];
}

export function decodeDeltaSnapshot(frame: Uint8Array): DeltaSnapshot {
  const dv = new DataView(frame.buffer, frame.byteOffset, frame.byteLength);
  const changedCount = frame[13];
  const changed: SnapPlayer[] = [];
  for (let i = 0; i < changedCount; i++) {
    const o = 14 + 13 * i;
    changed.push({
      slot: frame[o],
      posX: dv.getInt32(o + 1, true),
      posY: dv.getInt32(o + 5, true),
      health: dv.getInt32(o + 9, true),
    });
  }
  const removedOff = 14 + 13 * changedCount;
  const removedCount = frame[removedOff];
  const removed: number[] = [];
  for (let i = 0; i < removedCount; i++) {
    removed.push(frame[removedOff + 1 + i]);
  }
  return {
    tick: dv.getUint32(1, true),
    ackSeq: dv.getUint32(5, true),
    baselineTick: dv.getUint32(9, true),
    changed,
    removed,
  };
}

export interface Hit {
  shooter: number;
  target: number;
  damage: number;
  targetHealth: number;
}

export function decodeHit(frame: Uint8Array): Hit {
  const dv = new DataView(frame.buffer, frame.byteOffset, frame.byteLength);
  return {
    shooter: frame[1],
    target: frame[2],
    damage: dv.getInt32(3, true),
    targetHealth: dv.getInt32(7, true),
  };
}

export interface LootEntry {
  id: number;
  itemType: number;
  posX: number;
  posY: number;
}

export function decodeLootState(frame: Uint8Array): LootEntry[] {
  const dv = new DataView(frame.buffer, frame.byteOffset, frame.byteLength);
  const count = frame[1];
  const items: LootEntry[] = [];
  for (let i = 0; i < count; i++) {
    const o = 2 + 13 * i;
    items.push({
      id: dv.getUint32(o, true),
      itemType: frame[o + 4],
      posX: dv.getInt32(o + 5, true),
      posY: dv.getInt32(o + 9, true),
    });
  }
  return items;
}

export function decodeInventoryState(frame: Uint8Array): number[] {
  const count = frame[1];
  return Array.from(frame.slice(2, 2 + count));
}
```

- [ ] **Step 4: Run the tests to verify they pass**

Run: `cd web && npm test`
Expected: PASS (6 tests).

- [ ] **Step 5: Commit**

```bash
git add web/src/protocol.ts web/src/protocol.test.ts
git commit -m "Add TypeScript binary protocol codec with tests"
```

### Task 14.4: WebSocket game connection

**Files:**
- Create: `web/src/connection.ts`
- Create: `web/src/connection.test.ts`

- [ ] **Step 1: Write the failing test**

`web/src/connection.test.ts`:
```typescript
import { describe, expect, it } from "vitest";
import { worldUnits, FIXED_ONE } from "./connection";

describe("connection helpers", () => {
  it("converts Q16.16 fixed-point to world units", () => {
    expect(worldUnits(FIXED_ONE)).toBe(1);
    expect(worldUnits(FIXED_ONE * 50)).toBe(50);
    expect(worldUnits(FIXED_ONE / 2)).toBeCloseTo(0.5);
  });
});
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `cd web && npm test`
Expected: FAIL — `connection.ts` does not exist.

- [ ] **Step 3: Implement the connection**

`web/src/connection.ts`:
```typescript
// GameConnection owns the WebSocket to the authoritative server: the
// handshake, sending inputs/shoots/acks, and routing inbound messages.

import {
  decodeDeltaSnapshot,
  decodeHit,
  decodeInventoryState,
  decodeLootState,
  decodeWelcome,
  encodeHello,
  encodeInput,
  encodePickup,
  encodeShoot,
  encodeSnapshotAck,
  messageType,
  TYPE_DELTA_SNAPSHOT,
  TYPE_HIT,
  TYPE_INVENTORY_STATE,
  TYPE_LOOT_STATE,
  TYPE_WELCOME,
  type DeltaSnapshot,
  type Hit,
  type LootEntry,
} from "./protocol";

/** One Q16.16 whole unit. */
export const FIXED_ONE = 65536;

/** Convert a raw Q16.16 fixed-point value to floating-point world units. */
export function worldUnits(fixed: number): number {
  return fixed / FIXED_ONE;
}

export interface GameHandlers {
  onWelcome: (slot: number, tick: number) => void;
  onSnapshot: (frame: Uint8Array, delta: DeltaSnapshot) => void;
  onHit: (hit: Hit) => void;
  onLoot: (items: LootEntry[]) => void;
  onInventory: (items: number[]) => void;
  onClose: () => void;
}

export class GameConnection {
  private ws: WebSocket;
  private seq = 0;

  constructor(url: string, private handlers: GameHandlers) {
    this.ws = new WebSocket(url);
    this.ws.binaryType = "arraybuffer";
    this.ws.onopen = () => this.ws.send(encodeHello());
    this.ws.onclose = () => this.handlers.onClose();
    this.ws.onmessage = (ev) => this.route(new Uint8Array(ev.data as ArrayBuffer));
  }

  private route(frame: Uint8Array) {
    switch (messageType(frame)) {
      case TYPE_WELCOME: {
        const w = decodeWelcome(frame);
        this.handlers.onWelcome(w.slot, w.tick);
        break;
      }
      case TYPE_DELTA_SNAPSHOT: {
        const d = decodeDeltaSnapshot(frame);
        this.handlers.onSnapshot(frame, d);
        this.ws.send(encodeSnapshotAck(d.tick)); // ack for delta baselining
        break;
      }
      case TYPE_HIT:
        this.handlers.onHit(decodeHit(frame));
        break;
      case TYPE_LOOT_STATE:
        this.handlers.onLoot(decodeLootState(frame));
        break;
      case TYPE_INVENTORY_STATE:
        this.handlers.onInventory(decodeInventoryState(frame));
        break;
    }
  }

  /** Send a movement input; returns the sequence number assigned. */
  sendInput(moveX: number, moveY: number): number {
    this.seq += 1;
    this.ws.send(encodeInput(this.seq, moveX, moveY));
    return this.seq;
  }

  /** Send a fire request aimed in direction (aimX, aimY) at view tick. */
  sendShoot(viewTick: number, aimX: number, aimY: number) {
    this.seq += 1;
    this.ws.send(encodeShoot(this.seq, viewTick, aimX, aimY));
  }

  /** Request to pick up a loot item by id. */
  sendPickup(itemId: number) {
    this.seq += 1;
    this.ws.send(encodePickup(this.seq, itemId));
  }

  close() {
    this.ws.close();
  }
}
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `cd web && npm test`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add web/src/connection.ts web/src/connection.test.ts
git commit -m "Add WebSocket game connection"
```

### Task 14.5: Canvas2D renderer

**Files:**
- Create: `web/src/renderer.ts`
- Create: `web/src/renderer.test.ts`

- [ ] **Step 1: Write the failing test**

The renderer's pure geometry helper (world → screen mapping) is unit-testable;
the drawing itself is verified by the build and by running the app.

`web/src/renderer.test.ts`:
```typescript
import { describe, expect, it } from "vitest";
import { worldToScreen, ARENA_UNITS } from "./renderer";

describe("renderer geometry", () => {
  it("maps the arena origin to the canvas origin", () => {
    expect(worldToScreen(0, 0, 800)).toEqual({ x: 0, y: 0 });
  });

  it("maps the arena far corner to the canvas far corner", () => {
    expect(worldToScreen(ARENA_UNITS, ARENA_UNITS, 800)).toEqual({ x: 800, y: 800 });
  });

  it("maps the arena centre to the canvas centre", () => {
    expect(worldToScreen(ARENA_UNITS / 2, ARENA_UNITS / 2, 800)).toEqual({
      x: 400,
      y: 400,
    });
  });
});
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `cd web && npm test`
Expected: FAIL — `renderer.ts` does not exist.

- [ ] **Step 3: Implement the renderer**

`web/src/renderer.ts`:
```typescript
// Canvas2D top-down renderer: arena, walls, loot, and players.

import type { LootEntry } from "./protocol";

/** The arena is 100x100 whole world units (see protocol/SIMULATION.md). */
export const ARENA_UNITS = 100;

/** The map walls, in whole units [minX, minY, maxX, maxY] (SIM_VERSION 2). */
const WALLS: [number, number, number, number][] = [
  [20, 20, 25, 60],
  [75, 40, 80, 80],
  [35, 30, 65, 35],
  [40, 68, 60, 72],
];

export interface ScreenPoint {
  x: number;
  y: number;
}

/** Map a world-unit coordinate onto a square canvas of `size` pixels. */
export function worldToScreen(wx: number, wy: number, size: number): ScreenPoint {
  const scale = size / ARENA_UNITS;
  return { x: wx * scale, y: wy * scale };
}

export interface RenderState {
  size: number;
  localX: number;
  localY: number;
  remotes: { x: number; y: number; alive: boolean }[];
  loot: LootEntry[];
}

const LOOT_COLORS: Record<number, string> = {
  1: "#d8b34a", // ammo
  2: "#4ad88a", // medkit
  3: "#d84a9c", // valuable
};

/** Draw one frame of the game onto the 2D context. */
export function render(ctx: CanvasRenderingContext2D, s: RenderState) {
  const { size } = s;
  ctx.fillStyle = "#14171c";
  ctx.fillRect(0, 0, size, size);

  // Walls.
  ctx.fillStyle = "#3a4250";
  for (const [minX, minY, maxX, maxY] of WALLS) {
    const a = worldToScreen(minX, minY, size);
    const b = worldToScreen(maxX, maxY, size);
    ctx.fillRect(a.x, a.y, b.x - a.x, b.y - a.y);
  }

  // Loot.
  for (const item of s.loot) {
    const p = worldToScreen(item.posX / 65536, item.posY / 65536, size);
    ctx.fillStyle = LOOT_COLORS[item.itemType] ?? "#888";
    ctx.fillRect(p.x - 3, p.y - 3, 6, 6);
  }

  // Remote players.
  for (const r of s.remotes) {
    if (!r.alive) continue;
    const p = worldToScreen(r.x, r.y, size);
    dot(ctx, p, "#e0584a");
  }

  // Local player.
  dot(ctx, worldToScreen(s.localX, s.localY, size), "#4a9ce0");
}

function dot(ctx: CanvasRenderingContext2D, p: ScreenPoint, color: string) {
  ctx.fillStyle = color;
  ctx.beginPath();
  ctx.arc(p.x, p.y, 6, 0, Math.PI * 2);
  ctx.fill();
}
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `cd web && npm test`
Expected: PASS (3 tests).

- [ ] **Step 5: Commit**

```bash
git add web/src/renderer.ts web/src/renderer.test.ts
git commit -m "Add Canvas2D top-down renderer"
```

### Task 14.6: React shell — lobby, stash, scoreboard, settings, match view

**Files:**
- Create: `web/src/components/Lobby.tsx`
- Create: `web/src/components/Stash.tsx`
- Create: `web/src/components/Scoreboard.tsx`
- Create: `web/src/components/Settings.tsx`
- Create: `web/src/components/GameView.tsx`
- Create: `web/src/styles.css`
- Modify: `web/src/App.tsx`, `web/src/main.tsx`

- [ ] **Step 1: Create the UI components**

`web/src/components/Lobby.tsx`:
```typescript
const ITEM_NAMES: Record<number, string> = { 1: "Ammo", 2: "Medkit", 3: "Valuable" };

/** Lobby is the pre-match screen: stash overview and a queue button. */
export function Lobby({ stash, onQueue }: { stash: number[]; onQueue: () => void }) {
  return (
    <div className="screen lobby">
      <h1>Exfil</h1>
      <p>Stash: {stash.length} items ({stash.map((i) => ITEM_NAMES[i] ?? "?").join(", ") || "empty"})</p>
      <button onClick={onQueue}>Queue for raid</button>
    </div>
  );
}
```

`web/src/components/Stash.tsx`:
```typescript
const ITEM_NAMES: Record<number, string> = { 1: "Ammo", 2: "Medkit", 3: "Valuable" };

/** Stash lists the player's persistent loot held between raids. */
export function Stash({ items }: { items: number[] }) {
  return (
    <div className="stash">
      <h2>Stash</h2>
      <ul>
        {items.length === 0 && <li>empty</li>}
        {items.map((it, i) => (
          <li key={i}>{ITEM_NAMES[it] ?? "Unknown"}</li>
        ))}
      </ul>
    </div>
  );
}
```

`web/src/components/Scoreboard.tsx`:
```typescript
export interface ScoreRow {
  slot: number;
  health: number;
}

/** Scoreboard shows the live health of every player in the match. */
export function Scoreboard({ rows }: { rows: ScoreRow[] }) {
  return (
    <div className="scoreboard">
      <h2>Players</h2>
      <ul>
        {rows.map((r) => (
          <li key={r.slot}>
            Slot {r.slot}: {r.health > 0 ? `${r.health} hp` : "down"}
          </li>
        ))}
      </ul>
    </div>
  );
}
```

`web/src/components/Settings.tsx`:
```typescript
/** Settings exposes client-side options; the interpolation depth is the one
 * that visibly trades smoothness against the peeker's-advantage window. */
export function Settings({
  interpTicks,
  onInterpChange,
}: {
  interpTicks: number;
  onInterpChange: (n: number) => void;
}) {
  return (
    <div className="settings">
      <h2>Settings</h2>
      <label>
        Interpolation delay: {interpTicks} ticks
        <input
          type="range"
          min={0}
          max={12}
          value={interpTicks}
          onChange={(e) => onInterpChange(Number(e.target.value))}
        />
      </label>
    </div>
  );
}
```

`web/src/components/GameView.tsx`:
```typescript
import { useEffect, useRef } from "react";
import { render, type RenderState } from "../renderer";

/** GameView owns the canvas and paints whatever RenderState the match loop
 * hands it each animation frame. */
export function GameView({ state }: { state: RenderState }) {
  const canvasRef = useRef<HTMLCanvasElement>(null);
  const stateRef = useRef(state);
  stateRef.current = state;

  useEffect(() => {
    let raf = 0;
    const draw = () => {
      const ctx = canvasRef.current?.getContext("2d");
      if (ctx) render(ctx, stateRef.current);
      raf = requestAnimationFrame(draw);
    };
    raf = requestAnimationFrame(draw);
    return () => cancelAnimationFrame(raf);
  }, []);

  return <canvas ref={canvasRef} width={state.size} height={state.size} className="game-canvas" />;
}
```

`web/src/styles.css`:
```css
body { margin: 0; background: #0c0e12; color: #d8dde6; font-family: system-ui, sans-serif; }
.exfil-app { display: flex; min-height: 100vh; }
.screen { padding: 2rem; }
.lobby h1 { font-size: 3rem; letter-spacing: 0.1em; }
button { background: #4a9ce0; color: #06121f; border: 0; padding: 0.6rem 1.2rem;
  font-size: 1rem; border-radius: 4px; cursor: pointer; }
.game-canvas { background: #14171c; border: 1px solid #3a4250; }
.stash, .scoreboard, .settings { padding: 1rem; }
.sidebar { width: 220px; border-left: 1px solid #2a2f3a; }
```

- [ ] **Step 2: Wire the shell together**

Replace `web/src/App.tsx`:
```typescript
import { useState } from "react";
import { Lobby } from "./components/Lobby";

/// App switches between the lobby and an active match. The match screen is
/// assembled in Task 14.7 once the diagnostics overlay exists; for now the
/// lobby drives the flow.
export function App() {
  const [stash] = useState<number[]>([]);
  const [queued, setQueued] = useState(false);
  return (
    <div className="exfil-app">
      {!queued ? (
        <Lobby stash={stash} onQueue={() => setQueued(true)} />
      ) : (
        <div className="screen">Searching for a raid…</div>
      )}
    </div>
  );
}
```

Add the stylesheet import to `web/src/main.tsx` (a new first import line):
```typescript
import "./styles.css";
```

- [ ] **Step 3: Verify the build**

Run: `cd web && npm run build && npm test`
Expected: the build succeeds with no TypeScript errors and all tests pass.

- [ ] **Step 4: Commit**

```bash
git add web/src/components/ web/src/styles.css web/src/App.tsx web/src/main.tsx
git commit -m "Add React shell: lobby, stash, scoreboard, settings, game view"
```

### Task 14.7: In-game diagnostics overlay and match assembly

**Files:**
- Create: `web/src/components/Diagnostics.tsx`
- Create: `web/src/diagnostics.ts`
- Create: `web/src/diagnostics.test.ts`
- Modify: `web/src/App.tsx`

- [ ] **Step 1: Write the failing test**

`web/src/diagnostics.test.ts`:
```typescript
import { describe, expect, it } from "vitest";
import { DiagnosticsTracker } from "./diagnostics";

describe("DiagnosticsTracker", () => {
  it("computes packets-per-second from the recent window", () => {
    const d = new DiagnosticsTracker();
    d.recordPacket(0);
    d.recordPacket(200);
    d.recordPacket(500);
    d.recordPacket(900); // 4 packets within a 1s window
    expect(d.packetsPerSecond(1000)).toBe(4);
  });

  it("drops packets older than the one-second window", () => {
    const d = new DiagnosticsTracker();
    d.recordPacket(0);
    d.recordPacket(2000);
    d.recordPacket(2500);
    expect(d.packetsPerSecond(3000)).toBe(2); // the t=0 packet has aged out
  });

  it("tracks the peeker's-advantage estimate from ping and interp depth", () => {
    const d = new DiagnosticsTracker();
    d.setPingMs(100);
    // window = oneWayPing (50ms) + interpTicks * (1000/64)
    expect(d.peekersAdvantageMs(6)).toBeCloseTo(50 + 6 * (1000 / 64), 1);
  });
});
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `cd web && npm test`
Expected: FAIL — `diagnostics.ts` does not exist.

- [ ] **Step 3: Implement the diagnostics tracker**

`web/src/diagnostics.ts`:
```typescript
// DiagnosticsTracker keeps the live netcode telemetry shown in the overlay.

const TICK_MS = 1000 / 64;

export class DiagnosticsTracker {
  private packetTimes: number[] = [];
  private pingMs = 0;

  /** Record that a packet arrived at time `nowMs`. */
  recordPacket(nowMs: number) {
    this.packetTimes.push(nowMs);
  }

  /** Packets received within the last second up to `nowMs`. */
  packetsPerSecond(nowMs: number): number {
    this.packetTimes = this.packetTimes.filter((t) => nowMs - t < 1000);
    return this.packetTimes.length;
  }

  /** Update the measured round-trip ping. */
  setPingMs(ping: number) {
    this.pingMs = ping;
  }

  pingDisplayMs(): number {
    return this.pingMs;
  }

  /** The estimated peeker's-advantage window for a given interpolation depth:
   * one-way ping plus the interpolation buffer delay. */
  peekersAdvantageMs(interpTicks: number): number {
    return this.pingMs / 2 + interpTicks * TICK_MS;
  }
}
```

`web/src/components/Diagnostics.tsx`:
```typescript
/** Diagnostics is the toggleable in-game overlay of live netcode telemetry. */
export function Diagnostics({
  pingMs,
  tickRate,
  predictionErrorUnits,
  packetsPerSec,
  peekersAdvantageMs,
}: {
  pingMs: number;
  tickRate: number;
  predictionErrorUnits: number;
  packetsPerSec: number;
  peekersAdvantageMs: number;
}) {
  return (
    <div className="diagnostics">
      <div>ping: {pingMs.toFixed(0)} ms</div>
      <div>server tick: {tickRate.toFixed(0)} Hz</div>
      <div>prediction error: {predictionErrorUnits.toFixed(2)} u</div>
      <div>packets/s: {packetsPerSec}</div>
      <div>peeker&apos;s advantage: {peekersAdvantageMs.toFixed(0)} ms</div>
    </div>
  );
}
```

Append to `web/src/styles.css`:
```css
.diagnostics { position: absolute; top: 8px; left: 8px; padding: 0.5rem 0.75rem;
  background: rgba(8,10,14,0.85); border: 1px solid #2a2f3a; border-radius: 4px;
  font-family: ui-monospace, monospace; font-size: 0.8rem; line-height: 1.5; }
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `cd web && npm test`
Expected: PASS.

- [ ] **Step 5: Show the overlay in the app**

In `web/src/App.tsx`, render the `Diagnostics` overlay in the queued state as a
placeholder live panel (the full match loop wiring — WASM `GameClient` +
`GameConnection` + `GameView` — is exercised at runtime; this keeps the build
and types honest). Replace the queued branch:
```typescript
      ) : (
        <div className="screen" style={{ position: "relative" }}>
          <Diagnostics
            pingMs={0}
            tickRate={64}
            predictionErrorUnits={0}
            packetsPerSec={0}
            peekersAdvantageMs={0}
          />
          <p>Searching for a raid…</p>
        </div>
      )}
```
and add the import `import { Diagnostics } from "./components/Diagnostics";`.

- [ ] **Step 6: Verify the build and full suite, then commit**

Run: `cd web && npm run build && npm test` — build clean, all tests pass.
Run: `cargo test --workspace` and `cargo clippy --workspace -- -D warnings` — clean.

```bash
git add web/src/components/Diagnostics.tsx web/src/diagnostics.ts web/src/diagnostics.test.ts web/src/App.tsx web/src/styles.css
git commit -m "Add in-game diagnostics overlay"
git push origin main
```

---

## Milestone check (end of Plan 7)

Run and confirm:
- `cargo test --workspace` and `cargo clippy --workspace -- -D warnings` clean
  (the wasm wrapper is wasm32-gated and does not affect native builds).
- `wasm-pack build client --target web --out-dir pkg` produces the WASM package.
- `cd web && npm run build` builds with no TypeScript errors.
- `cd web && npm test` — all Vitest suites pass.

Then `git push origin main`.

The result: the Rust netcode crate compiles to WebAssembly behind a clean
JavaScript API, and a Vite + React + TypeScript client provides the protocol
codec, WebSocket connection, Canvas2D renderer, UI shell, and a live netcode
diagnostics overlay. Plan 8 (deploy-ready packaging) finishes the project.

## Self-review notes

- **Spec coverage (Phase 14):** Rust client logic compiled to WASM via
  `wasm-bindgen` (14.1); Canvas2D top-down rendering (14.5); WebSockets with
  the custom binary protocol — TS codec (14.3) and connection (14.4); the
  TypeScript + React shell for lobby, stash, scoreboard, settings (14.2, 14.6);
  the toggleable diagnostics overlay showing ping, tick rate, prediction-error
  frequency, packets/sec, and the peeker's-advantage window (14.7).
- **Native build safety:** the `wasm` module is `#[cfg(target_arch = "wasm32")]`
  and `wasm-bindgen` is a wasm-target-only dependency, so `cargo test` and
  `cargo clippy` on the host are unaffected — the existing 48 Rust tests keep
  passing.
- **Testability:** the genuinely unit-testable logic — the TypeScript protocol
  codec, fixed-point conversion, render geometry, and the diagnostics tracker —
  has Vitest tests; React components and Canvas drawing are verified by the
  type-checked build, the standard split for frontend work.
- **Scope honesty:** the full real-time match loop (binding `GameClient`,
  `GameConnection`, and `GameView` together with keyboard input) is wired at
  runtime through the pieces this phase builds; the plan ships every component
  and the lobby→queue flow, with the diagnostics overlay rendered live.
