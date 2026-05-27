"""Export a trained PPO policy to a small JSON the Go server can run natively.

The policy is a tiny MLP: obs(25) -> [128 tanh] -> [128 tanh] -> logits(18),
then argmax. No obs normalization is used (training never wrapped VecNormalize),
so inference in Go is just three matmuls. Writes the weights to
``server/internal/scav/policy.json`` so the game server embeds it.

Usage: python -m exfil_rl.export_policy [model.zip] [out.json]
"""

from __future__ import annotations

import json
import sys
from pathlib import Path

from stable_baselines3 import PPO


def export(model_path: str, out_path: str) -> None:
    model = PPO.load(model_path)
    sd = model.policy.state_dict()
    # Confirm the structure (printed so we can eyeball it).
    keys = [k for k in sd if "weight" in k or "bias" in k]
    print("state_dict tensors:")
    for k in keys:
        print(f"  {k}: {tuple(sd[k].shape)}")

    # The policy path: shared/pi extractor then the action head.
    prefixes = ["mlp_extractor.policy_net.0", "mlp_extractor.policy_net.2", "action_net"]
    activations = ["tanh", "tanh", "none"]
    layers = []
    for prefix, act in zip(prefixes, activations):
        w = sd[f"{prefix}.weight"].cpu().numpy()  # [out, in]
        b = sd[f"{prefix}.bias"].cpu().numpy()     # [out]
        layers.append(
            {"in": int(w.shape[1]), "out": int(w.shape[0]),
             "w": w.tolist(), "b": b.tolist(), "act": act}
        )

    obs_dim = layers[0]["in"]
    n_actions = layers[-1]["out"]
    payload = {"obs_dim": obs_dim, "n_actions": n_actions, "layers": layers}
    Path(out_path).write_text(json.dumps(payload))
    print(f"wrote {out_path}: obs_dim={obs_dim} n_actions={n_actions} "
          f"layers={[ (l['in'], l['out']) for l in layers ]}")


if __name__ == "__main__":
    model = sys.argv[1] if len(sys.argv) > 1 else "models/ppo_exfil.zip"
    here = Path(__file__).resolve().parents[2]  # exfil/
    default_out = here / "server" / "internal" / "scav" / "policy.json"
    out = sys.argv[2] if len(sys.argv) > 2 else str(default_out)
    export(model, out)
