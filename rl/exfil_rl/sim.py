"""A Python port of Exfil's deterministic movement core (`sim/src`).

This mirrors `step.rs`, `map.rs`, `fixed.rs`, and `hash.rs` exactly, in
Q16.16 fixed-point with i32/u64 wrapping, so it reproduces the Rust sim
bit-for-bit. ``validate_against_corpus`` replays the cross-language
conformance trace (``protocol/corpus/sim_trace.json``) and checks every
per-tick FNV-1a world hash, which is what the Go and Rust sims are held to.

The RL environment builds its combat/extraction layer on top of this exact
movement model so the agents learn on the real game's physics and maze.
"""

from __future__ import annotations

import json
import struct
from dataclasses import dataclass, field
from pathlib import Path

# ---- fixed-point (Q16.16) -------------------------------------------------

FRAC_BITS = 16
ONE = 1 << FRAC_BITS            # 65536
MOVE_SPEED = 9 << FRAC_BITS     # from_int(9)
DT = 1024                       # 1/64 s in Q16.16
DIAG = 46341                    # ~0.70711
ARENA = 200 << FRAC_BITS
ARENA_ZERO = 0
MAX_PLAYERS = 6

_I32 = 1 << 32
_U64 = (1 << 64) - 1


def _i32(x: int) -> int:
    """Wrap to signed 32-bit, matching Rust ``as i32``."""
    x &= _I32 - 1
    return x - _I32 if x >= (1 << 31) else x


def from_int(n: int) -> int:
    return _i32(n << FRAC_BITS)


def fx_add(a: int, b: int) -> int:
    return _i32(a + b)


def fx_mul(a: int, b: int) -> int:
    # (a*b) >> 16 with arithmetic shift, then truncate to i32.
    return _i32((a * b) >> FRAC_BITS)


def clamp(v: int, lo: int, hi: int) -> int:
    return lo if v < lo else hi if v > hi else v


# ---- map (18 walls, closed-interval point test) ---------------------------

# (min_x, min_y, max_x, max_y) in whole units; stored as raw fixed below.
_WALL_UNITS = [
    (63, 0, 68, 23), (63, 41, 68, 91), (63, 109, 68, 159), (63, 177, 68, 200),
    (132, 0, 137, 23), (132, 41, 137, 91), (132, 109, 137, 159), (132, 177, 137, 200),
    (0, 63, 91, 68), (109, 63, 200, 68),
    (0, 132, 91, 137), (109, 132, 200, 137),
    (82, 82, 92, 92), (108, 108, 118, 118), (28, 28, 40, 40),
    (160, 28, 172, 40), (28, 160, 40, 172), (160, 160, 172, 172),
]
WALLS = [
    (from_int(a), from_int(b), from_int(c), from_int(d)) for (a, b, c, d) in _WALL_UNITS
]


def point_in_wall(x: int, y: int) -> bool:
    for min_x, min_y, max_x, max_y in WALLS:
        if min_x <= x <= max_x and min_y <= y <= max_y:
            return True
    return False


# ---- world state + tick step ----------------------------------------------

@dataclass
class Player:
    occupied: bool = False
    pos_x: int = 0
    pos_y: int = 0
    health: int = 0


@dataclass
class WorldState:
    tick: int = 0
    players: list[Player] = field(default_factory=lambda: [Player() for _ in range(MAX_PLAYERS)])

    def spawn(self, slot: int, x: int = 100, y: int = 100) -> None:
        self.players[slot] = Player(True, from_int(x), from_int(y), 100)


def _axis(v: int, diagonal: bool) -> int:
    if v == 0:
        return 0
    unit = DIAG if diagonal else ONE
    signed = -unit if v < 0 else unit
    return fx_mul(fx_mul(signed, MOVE_SPEED), DT)


def step(world: WorldState, inputs: list[tuple[int, int]]) -> None:
    """Advance one 64Hz tick. ``inputs[slot] = (move_x, move_y)`` in {-1,0,1}."""
    for slot in range(MAX_PLAYERS):
        p = world.players[slot]
        if not p.occupied or p.health <= 0:
            continue
        mx, my = inputs[slot]
        diagonal = mx != 0 and my != 0
        dx = _axis(mx, diagonal)
        dy = _axis(my, diagonal)
        cand_x = clamp(fx_add(p.pos_x, dx), ARENA_ZERO, ARENA)
        if not point_in_wall(cand_x, p.pos_y):
            p.pos_x = cand_x
        cand_y = clamp(fx_add(p.pos_y, dy), ARENA_ZERO, ARENA)
        if not point_in_wall(p.pos_x, cand_y):
            p.pos_y = cand_y
    world.tick = (world.tick + 1) & 0xFFFFFFFF


# ---- FNV-1a world hash (matches hash.rs) ----------------------------------

_FNV_OFFSET = 14695981039346656037
_FNV_PRIME = 1099511628211


def hash_world(world: WorldState) -> int:
    h = _FNV_OFFSET
    payload = bytearray(struct.pack("<I", world.tick))
    for p in world.players:
        payload.append(1 if p.occupied else 0)
        payload += struct.pack("<i", p.pos_x)
        payload += struct.pack("<i", p.pos_y)
        payload += struct.pack("<i", p.health)
    for b in payload:
        h ^= b
        h = (h * _FNV_PRIME) & _U64
    return h


# ---- conformance check against the real Rust sim --------------------------

def validate_against_corpus(path: str | Path) -> int:
    """Replay the determinism corpus and assert every world hash matches.

    Returns the number of ticks validated. Raises AssertionError on the first
    divergence (with the tick index), the same contract the Go sim is held to.
    """
    data = json.loads(Path(path).read_text())
    world = WorldState()
    for slot, (x, y) in enumerate(data["spawns"]):
        world.spawn(slot, x, y)
    frames = data["frames"]
    expected = data["hashes"]
    for tick, frame in enumerate(frames):
        inputs = [(int(mx), int(my)) for mx, my in frame]
        step(world, inputs)
        got = hash_world(world)
        if got != expected[tick]:
            raise AssertionError(
                f"sim diverged at tick {tick}: got {got}, expected {expected[tick]}"
            )
    return len(frames)
