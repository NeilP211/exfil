"""Evaluate a policy by win rate against an opponent over many raids."""

from __future__ import annotations

from collections import Counter
from typing import Callable

import numpy as np

from .env import ExfilDuelEnv

Policy = Callable[[np.ndarray], int]


def play_episode(ego: Policy, opponent: Policy, seed: int) -> dict:
    env = ExfilDuelEnv(opponent=opponent, seed=seed)
    obs, _ = env.reset(seed=seed)
    done = False
    while not done:
        action = ego(obs)
        obs, _, terminated, truncated, info = env.step(action)
        done = terminated or truncated
    return info


def evaluate(ego: Policy, opponent: Policy, episodes: int = 200, seed: int = 0) -> dict:
    outcomes: Counter = Counter()
    wins = 0
    for i in range(episodes):
        info = play_episode(ego, opponent, seed=seed + i)
        outcomes[info["outcome"]] += 1
        wins += int(info.get("win", False))
    return {
        "episodes": episodes,
        "win_rate": round(wins / episodes, 4),
        "outcomes": dict(outcomes),
    }
