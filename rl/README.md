# Exfil RL: self-play agents on the real game sim

Reinforcement-learning agents that learn to play Exfil raids, trained on the
**actual deterministic simulation** the game ships, not a toy reimplementation.

## The point: train on the real physics

Exfil's movement is a deterministic Q16.16 fixed-point sim (`sim/`), held to a
cross-language conformance corpus (`protocol/corpus/sim_trace.json`: 2000
ticks of inputs and the per-tick FNV-1a world hashes the Go and Rust sims must
reproduce). `exfil_rl/sim.py` ports that movement to Python and is validated
**bit-exact** against the corpus:

```bash
python -m exfil_rl.cli validate-sim
# OK: 2000 ticks reproduced bit-exact vs the Rust sim
```

So the maze, the wall collisions, and the movement the agents learn on are the
same ones the live game runs. The combat/extraction objective layer (hitscan
with line-of-sight, extraction-hold pads, a raid timer) is built on top in
`env.py`.

## The task

A 1v1 extraction duel on the 3x3-room maze:

- **Move** the real sim (9 directions) and **fire** a hitscan shot that only
  connects with **line of sight** and within range (analytic ray-vs-AABB over
  the 18 walls).
- **Win** by holding an extraction pad for the hold window, or by eliminating
  the opponent. The raid timer ends it as a draw.
- **Observation** (25-d): own pose/health, extraction progress, nearest-enemy
  relative position + line-of-sight, vector to the nearest pad, 8 wall raycast
  "cover" sensors, and a maze-aware nav compass toward the objective.
- **Reward:** damage dealt/taken, elimination, extraction, and potential-based
  shaping toward the pad (telescoping, so it guides exploration without
  changing the optimum).

## Self-play curriculum

PPO (Stable-Baselines3) trained through a curriculum that stabilizes self-play:

1. **vs random** - learn to move, shoot, and extract
2. **vs a scripted approach-and-shoot bot** - learn to win a real fight
3. **vs its current self** - climb past the scripted ceiling

## Results

Win rate over 200 raids per opponent (`exfil-rl eval`), after 1M steps:

| opponent | win rate | how it wins |
|---|---|---|
| random | **100%** (200/200) | reaches the contested pad and extracts |
| scripted approach-and-shoot | **100%** (200/200) | out-fights it: **196** wins by elimination |

The win modes matter: against a passive opponent the agent extracts, and
against the aggressive scripted bot it wins firefights. That robustness came
from the curriculum. A naive policy trained only to rush the exit hit 100% vs
random but **just 11.5% vs the scripted aggressor** (it got shot on the way
in); ending training on the **mixed opponent pool** (random + scripted + self,
sampled per episode) pushed that to 100% by teaching it to use line of sight,
trade fire, and deny the exit.

## From policy to enemy AI

The trained policy does not stay in a notebook - it **drives the scavs in the
live game**. `export_policy.py` dumps the actor MLP to a compact JSON
(`server/internal/scav/policy.json`); the Go server embeds it and runs inference
natively (three matmuls + argmax, no Python at runtime). A server-side **vision +
memory** layer makes the scavs fair to fight:

- **acquire only on line of sight** (no wallhack), keep tracking your last-known
  position for ~5s after you break LoS, then give up after ~7s blind;
- **corner-anchored roaming** when they have no target, so each scav patrols the
  room it spawned in and the central spawn area stays clear;
- a few seconds of **spawn protection** so you never load straight into a crossfire.

```bash
python -m exfil_rl.export_policy models/ppo_exfil.zip server/internal/scav/policy.json
```

## Run it

```bash
python -m venv .venv && .venv/bin/pip install -e '.[dev]'
python -m exfil_rl.cli validate-sim                 # bit-exact vs Rust sim
python -m exfil_rl.cli train --timesteps 500000     # PPO + self-play curriculum
python -m exfil_rl.cli eval --model models/ppo_exfil.zip --episodes 300
python -m pytest                                    # 24 tests
```

## Layout

```
exfil_rl/
  sim.py        bit-exact Python port of the deterministic movement core
  geometry.py   line-of-sight + analytic wall raycasts (combat layer)
  env.py        Gymnasium 1v1 extraction-duel env (combat, extraction, reward)
  bots.py       random / scripted / frozen-policy opponents
  train.py      PPO with the self-play opponent curriculum
  evaluate.py   win-rate evaluation vs baselines
  export_policy.py  dump the trained actor MLP to JSON for the Go game server
tests/          sim conformance, geometry, env mechanics, bots
```
