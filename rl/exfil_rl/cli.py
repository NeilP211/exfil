"""Command-line entry point for Exfil RL.

  python -m exfil_rl.cli validate-sim         # bit-exact check vs the Rust sim
  python -m exfil_rl.cli train --timesteps 400000
  python -m exfil_rl.cli eval --model models/ppo_exfil.zip --episodes 300
"""

from __future__ import annotations

import argparse
from pathlib import Path


def main(argv=None) -> int:
    parser = argparse.ArgumentParser(prog="exfil-rl")
    sub = parser.add_subparsers(dest="cmd", required=True)

    sub.add_parser("validate-sim", help="Replay the determinism corpus")

    p_train = sub.add_parser("train", help="Train PPO with self-play curriculum")
    p_train.add_argument("--timesteps", type=int, default=400_000)
    p_train.add_argument("--seed", type=int, default=0)
    p_train.add_argument("--name", default="ppo_exfil")

    p_eval = sub.add_parser("eval", help="Win rate vs random and scripted baselines")
    p_eval.add_argument("--model", required=True)
    p_eval.add_argument("--episodes", type=int, default=300)

    args = parser.parse_args(argv)

    if args.cmd == "validate-sim":
        from .sim import validate_against_corpus

        corpus = Path(__file__).resolve().parents[2] / "protocol" / "corpus" / "sim_trace.json"
        n = validate_against_corpus(corpus)
        print(f"OK: {n} ticks reproduced bit-exact vs the Rust sim")
        return 0

    if args.cmd == "train":
        from .evaluate import evaluate
        from .train import train
        from .bots import PolicyBot, ScriptedBot, random_bot
        from stable_baselines3 import PPO

        path = train(timesteps=args.timesteps, seed=args.seed, save_name=args.name)
        print(f"saved model -> {path}")
        ego = PolicyBot(PPO.load(path))
        print("vs random  :", evaluate(ego, random_bot, episodes=200))
        print("vs scripted:", evaluate(ego, ScriptedBot(), episodes=200))
        return 0

    if args.cmd == "eval":
        from .evaluate import evaluate
        from .train import load
        from .bots import ScriptedBot, random_bot

        ego = load(args.model)
        print("vs random  :", evaluate(ego, random_bot, episodes=args.episodes))
        print("vs scripted:", evaluate(ego, ScriptedBot(), episodes=args.episodes))
        return 0

    return 1


if __name__ == "__main__":
    raise SystemExit(main())
