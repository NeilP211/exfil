import numpy as np

from exfil_rl.env import EXTRACT_HOLD, FRAME_SKIP, MOVES, ExfilDuelEnv, PADS
from exfil_rl.sim import from_int

IDLE_NOSHOOT = MOVES.index((0, 0)) * 2 + 0
IDLE_SHOOT = MOVES.index((0, 0)) * 2 + 1


def _place(env, slot, x, y):
    env.world.players[slot].pos_x = from_int(x)
    env.world.players[slot].pos_y = from_int(y)


def _idle_opponent(obs):
    return IDLE_NOSHOOT


def test_reset_obs_shape_and_bounds():
    env = ExfilDuelEnv(seed=1)
    obs, info = env.reset(seed=1)
    assert obs.shape == (25,)
    assert env.observation_space.contains(obs)


def test_shot_with_los_damages_enemy():
    env = ExfilDuelEnv(opponent=_idle_opponent, seed=2)
    env.reset(seed=2)
    _place(env, 0, 100, 100)
    _place(env, 1, 130, 100)  # 30u away, clear LoS, in range
    hp_before = env.fighters[1].health
    env.step(IDLE_SHOOT)
    assert env.fighters[1].health < hp_before


def test_no_damage_without_los():
    env = ExfilDuelEnv(opponent=_idle_opponent, seed=3)
    env.reset(seed=3)
    _place(env, 0, 55, 75)
    _place(env, 1, 80, 75)   # grid wall between them
    hp_before = env.fighters[1].health
    env.step(IDLE_SHOOT)
    assert env.fighters[1].health == hp_before


def test_elimination_is_a_win():
    env = ExfilDuelEnv(opponent=_idle_opponent, seed=4)
    env.reset(seed=4)
    _place(env, 0, 100, 100)
    _place(env, 1, 110, 100)
    env.fighters[1].health = 5  # one shot kills
    obs, reward, terminated, truncated, info = env.step(IDLE_SHOOT)
    assert terminated and info["outcome"] == "elim" and info["win"] is True


def test_extraction_is_a_win():
    env = ExfilDuelEnv(opponent=_idle_opponent, seed=5)
    env.reset(seed=5)
    # Park ego on a pad; opponent stays alive but idle at centre (not on a pad,
    # not shooting) so the win can only come from the extraction hold.
    _place(env, 0, int(PADS[0][0]), int(PADS[0][1]))
    _place(env, 1, 18, 18)  # opponent parked far from the central pad
    steps = EXTRACT_HOLD // FRAME_SKIP + 1
    info = {}
    for _ in range(steps):
        obs, reward, terminated, truncated, info = env.step(IDLE_NOSHOOT)
        if terminated:
            break
    assert info["outcome"] == "extract" and info["win"] is True


def test_opponent_can_damage_ego():
    # Opponent that always shoots; ego stands in the open in range.
    env = ExfilDuelEnv(opponent=lambda obs: IDLE_SHOOT, seed=6)
    env.reset(seed=6)
    _place(env, 0, 100, 100)
    _place(env, 1, 125, 100)
    hp_before = env.fighters[0].health
    env.step(IDLE_NOSHOOT)
    assert env.fighters[0].health < hp_before
