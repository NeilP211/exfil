"""Train a PPO agent on ExfilDuelEnv with a self-play opponent curriculum.

Curriculum:
  phase 1 (0-25%)    vs a random opponent  -- learn to move, shoot, extract
  phase 2 (25-50%)   vs the scripted bot   -- learn to survive an aggressor
  phase 3 (50-100%)  vs a mixed pool (random + scripted + current self,
                     sampled per episode)  -- stay robust to every opponent,
                     including itself, instead of overfitting one

Run: python -m exfil_rl.cli train --timesteps 800000
"""

from __future__ import annotations

from pathlib import Path

from stable_baselines3 import PPO
from stable_baselines3.common.callbacks import BaseCallback
from stable_baselines3.common.monitor import Monitor
from stable_baselines3.common.vec_env import DummyVecEnv

from .bots import PolicyBot, ScriptedBot, random_bot
from .env import ExfilDuelEnv

MODEL_DIR = Path(__file__).resolve().parent.parent / "models"


class OpponentCurriculum(BaseCallback):
    def __init__(self, total_timesteps: int):
        super().__init__()
        self.total = total_timesteps
        self.phase = 0  # 0 random, 1 scripted, 2 self

    def _set(self, policy) -> None:
        self.training_env.env_method("set_opponent", policy)

    def _on_step(self) -> bool:
        frac = self.num_timesteps / self.total
        if self.phase == 0 and frac >= 0.25:
            self.phase = 1
            self._set(ScriptedBot())
        elif self.phase == 1 and frac >= 0.5:
            self.phase = 2
            # Mixed pool sampled per episode: random + scripted + current self.
            self.training_env.env_method(
                "set_opponent_pool", [random_bot, ScriptedBot(), PolicyBot(self.model)]
            )
        return True


def make_env(seed: int = 0):
    return Monitor(ExfilDuelEnv(opponent=random_bot, seed=seed))


def train(timesteps: int = 400_000, seed: int = 0, save_name: str = "ppo_exfil") -> Path:
    env = DummyVecEnv([lambda: make_env(seed)])
    model = PPO(
        "MlpPolicy",
        env,
        n_steps=2048,
        batch_size=256,
        gamma=0.995,
        gae_lambda=0.95,
        ent_coef=0.01,
        learning_rate=3e-4,
        policy_kwargs={"net_arch": [128, 128]},
        seed=seed,
        verbose=0,
    )
    model.learn(timesteps, callback=OpponentCurriculum(timesteps), progress_bar=False)
    MODEL_DIR.mkdir(exist_ok=True)
    path = MODEL_DIR / save_name
    model.save(path)
    return path.with_suffix(".zip")


def load(path: str | Path) -> PolicyBot:
    return PolicyBot(PPO.load(path))
