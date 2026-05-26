"""Opponent policies: a random baseline, a hand-coded scripted baseline, and a
wrapper around a trained model (for self-play and evaluation).

All operate on the env's observation vector so any of them can be dropped into
``ExfilDuelEnv.set_opponent``.
"""

from __future__ import annotations

import numpy as np

from .env import MOVES, N_ACTIONS

# Observation indices we read (see ExfilDuelEnv._observe).
I_ENEMY_ALIVE, I_LOS = 5, 10
I_DX_, I_DY_ = 6, 7
I_COMPASS_X, I_COMPASS_Y = 23, 24  # maze-aware direction to nearest pad


def _move_action(mx: int, my: int, shoot: int) -> int:
    return MOVES.index((mx, my)) * 2 + shoot


def _sign(v: float, thresh: float = 0.02) -> int:
    if v > thresh:
        return 1
    if v < -thresh:
        return -1
    return 0


def random_bot(obs: np.ndarray) -> int:
    return int(np.random.randint(N_ACTIONS))


class ScriptedBot:
    """Approach-and-shoot: chase the enemy and fire when there's line of sight;
    otherwise push toward an extraction pad. A competent non-trivial baseline."""

    def __call__(self, obs: np.ndarray) -> int:
        enemy_alive = obs[I_ENEMY_ALIVE] > 0.5
        los = obs[I_LOS] > 0.5
        if enemy_alive and los:
            # Close in and shoot (combat auto-aims at the visible enemy).
            mx, my = _sign(obs[I_DX_]), _sign(obs[I_DY_])
            return _move_action(mx, my, shoot=1)
        # No shot available: follow the maze-aware compass to an extraction pad.
        mx, my = _sign(obs[I_COMPASS_X]), _sign(obs[I_COMPASS_Y])
        return _move_action(mx, my, shoot=0)


class PolicyBot:
    """Wrap a trained SB3 model as an opponent policy (frozen for self-play)."""

    def __init__(self, model, deterministic: bool = True):
        self.model = model
        self.deterministic = deterministic

    def __call__(self, obs: np.ndarray) -> int:
        action, _ = self.model.predict(obs, deterministic=self.deterministic)
        return int(action)
