import numpy as np

from exfil_rl.bots import ScriptedBot, random_bot
from exfil_rl.env import MOVES, N_ACTIONS, ExfilDuelEnv


def test_random_bot_in_range():
    obs = np.zeros(25, dtype=np.float32)
    for _ in range(50):
        a = random_bot(obs)
        assert 0 <= a < N_ACTIONS


def test_scripted_bot_shoots_when_los():
    bot = ScriptedBot()
    obs = np.zeros(25, dtype=np.float32)
    obs[5] = 1.0   # enemy alive
    obs[10] = 1.0  # line of sight
    obs[6], obs[7] = 0.2, 0.0  # enemy to the right
    action = bot(obs)
    assert action % 2 == 1  # shoot bit set


def test_scripted_bot_seeks_pad_without_los():
    bot = ScriptedBot()
    obs = np.zeros(25, dtype=np.float32)
    obs[5] = 1.0   # enemy alive
    obs[10] = 0.0  # no LoS
    obs[23], obs[24] = -0.7, 0.7  # compass points up-left toward a pad
    action = bot(obs)
    assert action % 2 == 0           # not shooting
    assert MOVES[action // 2] == (-1, 1)  # moves along the compass


def test_scripted_bot_drives_env():
    # A scripted-vs-scripted raid should terminate with a defined outcome.
    env = ExfilDuelEnv(opponent=ScriptedBot(), seed=7)
    obs, _ = env.reset(seed=7)
    bot = ScriptedBot()
    done = False
    info = {}
    steps = 0
    while not done and steps < 1000:
        obs, _, terminated, truncated, info = env.step(bot(obs))
        done = terminated or truncated
        steps += 1
    assert done and info["outcome"] in {"extract", "elim", "dead", "timeout"}
