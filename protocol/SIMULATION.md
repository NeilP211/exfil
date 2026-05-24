# Exfil Simulation Contract

This document fixes every detail the deterministic simulation depends on.
The Rust (`sim` crate) and Go (`server`) implementations MUST both obey it.
A change here is a breaking change and bumps `SIM_VERSION`.

`SIM_VERSION = 3`

## Fixed-point math

All positions, velocities, and scalars are **Q16.16 fixed-point**: a signed
32-bit integer where the low 16 bits are fractional. One whole unit = 65536.

- Add / subtract: native `i32` wrapping arithmetic.
- Multiply: `((a as i64) * (b as i64)) >> 16`, truncated toward zero, cast `i32`.
- Divide: `(((a as i64) << 16) / (b as i64))`, truncated toward zero, cast `i32`.

Overflow wraps (two's complement). The simulation must never rely on overflow.

## RNG

PCG32 (`pcg_oneseq` / XSH-RR 64->32 variant). State is a `u64`. Multiplier is
`6364136223846793005`. The increment is fixed at `1442695040888963407`.

Seeding: `state = 0`; step once; `state = state.wrapping_add(seed)`; step once.

Output: `xorshifted = (((state >> 18) ^ state) >> 27) as u32`,
`rot = (state >> 59) as u32`, result `= xorshifted.rotate_right(rot)`.

## World

The arena is a rectangle from `(0,0)` to `(ARENA_W, ARENA_H)` in whole units,
both equal to `200`. Players are points clamped to `[0, ARENA_*]`.

`MAX_PLAYERS = 6`. `WorldState.players` is a fixed slot array indexed `0..6`.
Iteration over players is always ascending slot order.

## Tick

`TICK_HZ = 64`. One tick advances `dt = 1/64` second. Movement per tick:

1. For each player slot `0..6` in ascending order, if the slot is occupied:
   a. Read its `PlayerInput` (move axes each in `{-1, 0, +1}`).
   b. `vel = normalize(move) * MOVE_SPEED`, where `MOVE_SPEED = 9` units/sec.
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

## Map walls (SIM_VERSION 3)

The arena contains a fixed set of axis-aligned wall rectangles. A player may
not occupy a point strictly inside a wall. Eight segments form an outer ring
around a central spawn room (interior ~`[58,142]^2`) with four ~16u-wide
doorway gaps (north/south/east/west) to peek around. Walls, in whole units as
`[min_x, min_y, max_x, max_y]`:

1. `[50, 50, 58, 92]`    — top-left vertical
2. `[50, 50, 92, 58]`    — top-left horizontal
3. `[142, 50, 150, 92]`  — top-right vertical
4. `[108, 50, 150, 58]`  — top-right horizontal
5. `[50, 108, 58, 150]`  — bottom-left vertical
6. `[50, 142, 92, 150]`  — bottom-left horizontal
7. `[142, 108, 150, 150]` — bottom-right vertical
8. `[108, 142, 150, 150]` — bottom-right horizontal

The arena centre `(100, 100)` — the player spawn point — is clear of all walls.

### Collision (replaces the clamp step of movement)

After computing the movement delta for a tick, position is updated
axis-separately so players slide along walls:

1. `cand_x = clamp(pos.x + dx, 0, ARENA)`. If `(cand_x, pos.y)` is inside any
   wall, discard it: `cand_x = pos.x`.
2. `cand_y = clamp(pos.y + dy, 0, ARENA)`. If `(cand_x, cand_y)` is inside any
   wall, discard it: `cand_y = pos.y`.
3. `pos = (cand_x, cand_y)`.

A point is "inside" a wall when `min_x <= x <= max_x` and
`min_y <= y <= max_y` (closed interval, all in fixed-point).
