"""ExfilDuelEnv: a 1v1 extraction-shooter RL environment built on the real
deterministic movement sim.

Two players spawn in opposite corners of the maze. Each tick they move (the
bit-exact sim) and may fire a hitscan shot that only connects with
line-of-sight and within range. Standing inside an extraction pad for a hold
window wins the raid; so does eliminating the opponent. The raid timer ends it
as a draw.

The environment is single-agent from the learner's view: the opponent is any
``policy(obs) -> action`` injected via ``set_opponent`` (random/scripted/a
frozen snapshot of the learner for self-play).
"""

from __future__ import annotations

import math
from dataclasses import dataclass
from typing import Callable

import gymnasium as gym
import numpy as np
from gymnasium import spaces

from . import geometry as geo
from .navfield import NavField
from .sim import ONE, WorldState, from_int, step

# 9 move options over {-1,0,1}^2.
MOVES = [(mx, my) for my in (-1, 0, 1) for mx in (-1, 0, 1)]
N_ACTIONS = len(MOVES) * 2  # x2 for shoot / hold-fire

MAX_HEALTH = 100
SHOOT_RANGE = 70.0
SHOOT_DAMAGE = 14.0
FRAME_SKIP = 4               # agent decides every 4 sim ticks
RAID_TICKS = 1280            # 20s at 64Hz -> 320 decisions
EXTRACT_HOLD = 48            # ~0.75s of holding a pad
PAD_RADIUS = 14.0

SPAWNS = [(18.0, 18.0), (182.0, 182.0)]   # opposite corners, clear of walls
# A single contested extraction pad in the centre room: both players must
# converge on it, so fights over the exit actually decide the raid.
PADS = [(100.0, 100.0)]

# Static maze-aware distance field to the nearest pad (built once).
NAVFIELD = NavField(PADS, PAD_RADIUS)

Policy = Callable[[np.ndarray], int]


@dataclass
class Fighter:
    slot: int
    health: float = MAX_HEALTH
    alive: bool = True
    extracted: bool = False
    hold: int = 0
    aim: float = 0.0  # last-faced angle, updated from movement


def _random_opponent(obs: np.ndarray) -> int:
    return np.random.randint(N_ACTIONS)


class ExfilDuelEnv(gym.Env):
    metadata = {"render_modes": []}

    def __init__(self, opponent: Policy | None = None, seed: int | None = None):
        super().__init__()
        self.opponent: Policy = opponent or _random_opponent
        self.opponent_pool: list[Policy] | None = None
        self.action_space = spaces.Discrete(N_ACTIONS)
        # obs dims: own(4) + time(1) + enemy(6) + extract(4) + sensors(8) + nav_compass(2) = 25
        self.observation_space = spaces.Box(low=-2.0, high=2.0, shape=(25,), dtype=np.float32)
        self._rng = np.random.default_rng(seed)
        self.world = WorldState()
        self.fighters: list[Fighter] = []
        self.ticks = 0
        self._prev_pad_dist = 0.0

    # ---- setup ----------------------------------------------------------

    def set_opponent(self, policy: Policy) -> None:
        self.opponent_pool = None
        self.opponent = policy

    def set_opponent_pool(self, policies: list[Policy]) -> None:
        """Sample a fresh opponent from this pool at the start of each episode,
        so the policy must stay robust to every opponent type."""
        self.opponent_pool = list(policies)

    def reset(self, *, seed=None, options=None):
        super().reset(seed=seed)
        if seed is not None:
            self._rng = np.random.default_rng(seed)
        if self.opponent_pool:
            self.opponent = self.opponent_pool[int(self._rng.integers(len(self.opponent_pool)))]
        self.world = WorldState()
        self.fighters = [Fighter(slot=i) for i in range(2)]
        # Small spawn jitter so episodes are not identical.
        for i, (sx, sy) in enumerate(SPAWNS):
            jx = float(self._rng.uniform(-6, 6))
            jy = float(self._rng.uniform(-6, 6))
            self.world.spawn(i, int(round(sx + jx)), int(round(sy + jy)))
        self.ticks = 0
        ex, ey = self._pos(0)
        self._prev_pad_dist = NAVFIELD.distance_units(ex, ey)
        return self._observe(0), {}

    # ---- helpers --------------------------------------------------------

    def _pos(self, slot: int) -> tuple[float, float]:
        p = self.world.players[slot]
        return geo.to_units(p.pos_x), geo.to_units(p.pos_y)

    def _nearest_pad(self, x: float, y: float):
        best, best_d = PADS[0], 1e9
        for pad in PADS:
            d = geo.distance(x, y, *pad)
            if d < best_d:
                best, best_d = pad, d
        return best, best_d

    def _observe(self, me: int) -> np.ndarray:
        them = 1 - me
        mx, my = self._pos(me)
        ex, ey = self._pos(them)
        f_me, f_them = self.fighters[me], self.fighters[them]

        pad, pad_d = self._nearest_pad(mx, my)
        in_pad = 1.0 if pad_d <= PAD_RADIUS else 0.0

        dx, dy = ex - mx, ey - my
        dist = math.hypot(dx, dy)
        los = 1.0 if (f_them.alive and geo.has_line_of_sight(mx, my, ex, ey)) else 0.0

        sensors = [
            geo.raycast_distance(mx, my, a) / geo.ARENA_UNITS
            for a in np.linspace(0, 2 * math.pi, 8, endpoint=False)
        ]
        # Exit compass: maze-aware direction toward the nearest pad.
        gx, gy = NAVFIELD.gradient(mx, my)

        obs = [
            mx / 200.0, my / 200.0, f_me.health / MAX_HEALTH, f_me.hold / EXTRACT_HOLD,
            1.0 - self.ticks / RAID_TICKS,
            1.0 if f_them.alive else 0.0, dx / 200.0, dy / 200.0,
            min(dist / 283.0, 1.0), f_them.health / MAX_HEALTH, los,
            (pad[0] - mx) / 200.0, (pad[1] - my) / 200.0, min(pad_d / 283.0, 1.0), in_pad,
            *sensors, gx, gy,
        ]
        return np.asarray(obs, dtype=np.float32)

    def _resolve_shot(self, shooter: int) -> float:
        """Apply one hitscan shot from ``shooter`` at the opponent. Returns
        damage dealt."""
        target = 1 - shooter
        f_s, f_t = self.fighters[shooter], self.fighters[target]
        if not f_s.alive or not f_t.alive:
            return 0.0
        sx, sy = self._pos(shooter)
        tx, ty = self._pos(target)
        dist = geo.distance(sx, sy, tx, ty)
        if dist > SHOOT_RANGE or not geo.has_line_of_sight(sx, sy, tx, ty):
            return 0.0
        # Linear range falloff: full damage close, half at max range.
        dmg = SHOOT_DAMAGE * (1.0 - 0.5 * dist / SHOOT_RANGE)
        f_t.health -= dmg
        self.world.players[target].health = int(max(f_t.health, 0))
        if f_t.health <= 0:
            f_t.alive = False
        return dmg

    # ---- step -----------------------------------------------------------

    def step(self, action: int):
        ego, opp = 0, 1
        opp_action = int(self.opponent(self._observe(opp))) if self.fighters[opp].alive else 0

        ego_move, ego_shoot = MOVES[action // 2], action % 2
        opp_move, opp_shoot = MOVES[opp_action // 2], opp_action % 2

        damage_dealt = damage_taken = 0.0

        for _ in range(FRAME_SKIP):
            inputs = [(0, 0), (0, 0)]
            if self.fighters[ego].alive and not self.fighters[ego].extracted:
                inputs[ego] = ego_move
            if self.fighters[opp].alive and not self.fighters[opp].extracted:
                inputs[opp] = opp_move
            step(self.world, inputs)
            self.ticks += 1

            # Shots resolve once per decision (on the first sub-tick).
            if _ == 0:
                if ego_shoot:
                    damage_dealt += self._resolve_shot(ego)
                if opp_shoot:
                    damage_taken += self._resolve_shot(opp)

            # Extraction hold accounting, per sub-tick.
            for fi in self.fighters:
                if not fi.alive or fi.extracted:
                    continue
                px, py = self._pos(fi.slot)
                _, pad_d = self._nearest_pad(px, py)
                fi.hold = fi.hold + 1 if pad_d <= PAD_RADIUS else 0
                if fi.hold >= EXTRACT_HOLD:
                    fi.extracted = True

        # ---- reward + outcome ----
        # Potential-based shaping toward the nearest extraction pad. It
        # telescopes to 0.01*(start_dist - end_dist), so it guides exploration
        # without changing the optimal policy and cannot be farmed by pacing.
        ego_x, ego_y = self._pos(ego)
        cur_pad_dist = NAVFIELD.distance_units(ego_x, ego_y)
        shaping = 0.01 * (self._prev_pad_dist - cur_pad_dist)
        self._prev_pad_dist = cur_pad_dist

        reward = 0.01 * damage_dealt - 0.005 * damage_taken - 0.0005 + shaping
        terminated = False
        truncated = False
        outcome = "ongoing"

        if self.fighters[ego].extracted:
            reward += 2.0
            terminated, outcome = True, "extract"
        elif not self.fighters[ego].alive:
            reward -= 1.0
            terminated, outcome = True, "dead"
        elif not self.fighters[opp].alive:
            reward += 1.0
            terminated, outcome = True, "elim"
        elif self.fighters[opp].extracted:
            reward -= 1.0
            terminated, outcome = True, "lost_race"  # opponent took the exit first
        elif self.ticks >= RAID_TICKS:
            truncated, outcome = True, "timeout"  # a draw, no bonus

        info = {"outcome": outcome}
        if terminated or truncated:
            info["win"] = outcome in ("extract", "elim")
            info["is_success"] = info["win"]
        return self._observe(ego), float(reward), terminated, truncated, info
