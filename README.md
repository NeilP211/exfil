# Exfil

**A browser-playable, authoritative-server extraction shooter — built to understand competitive-shooter netcode from the engineer's side.**

64Hz authoritative simulation · client-side prediction & reconciliation · lag-compensated hit registration · delta-compressed snapshots · a *measured* peeker's-advantage window you can tune live in the browser.

![Exfil — a neon-noir firefight: the cyan player lays down tracer fire across the arena, with the live netcode HUD (tick rate, prediction error, peeker's advantage) in the corner.](docs/assets/neon-combat.png)

---

## Why I built it

I play Tarkov, and like everyone who plays it I spent a lot of time complaining about desync and "peeker's advantage." Instead of complaining, I wanted to actually understand the tradeoffs competitive shooters make — tick rate, client prediction, lag compensation, favor-the-shooter vs favor-the-defender — by building the netcode myself. Exfil is a top-down extraction shooter that exists to make those tradeoffs **visible and tunable**.

## What it demonstrates

This is a distributed-systems / real-time-netcode project dressed up as a game. The interesting parts:

- **Authoritative server** — Go, deterministic simulation at a fixed **64Hz** tick, per-client input queues. The server is the single source of truth.
- **Cross-language determinism** — the simulation is implemented **twice** (Rust *and* Go) against a written contract (`protocol/SIMULATION.md`), and CI replays a shared trace to prove both produce **identical per-tick world hashes**. Fixed-point math, seeded PCG32 RNG, no floats in the sim.
- **Client-side prediction + reconciliation** — the Rust client (compiled to **WebAssembly**) applies your input immediately, then replays unacknowledged inputs from the server's corrected state.
- **Lag compensation** — the server keeps a ~1s ring buffer of past world states and rewinds to the shooter's view tick to validate hits (favor-the-shooter), with line-of-sight checks against cover.
- **Bandwidth engineering** — delta-compressed snapshots (only what changed) + interest management (you only receive entities you can see/hear).
- **The headline:** the **peeker's-advantage window is measured**, not hand-waved — and you can move it.

## Feel the netcode yourself

The in-game HUD shows live **ping, server tick, prediction error, packets/sec, and the peeker's-advantage window**. Two sliders let you **inject simulated latency** and **tune the interpolation buffer** in real time — and watch the peeker's-advantage number move as you trade smoothness against fairness. This is the demo equivalent of the interview answer: not "I know what peeker's advantage is," but "here's how tuning the interpolation buffer changes it, in milliseconds."

![Exfil combat close-up: a "-25" damage number over a dissolving scav, a death-particle burst, and a stacked "Scav eliminated" kill feed.](docs/assets/neon-combat-kills.png)

## Measured results

The repo includes a headless verification harness (bot clients with simulated latency) that measures, rather than asserts:

- **64Hz** tick sustained with zero tick drops over a match.
- **Sub-1KB** delta snapshots (P95 ~93 bytes at 6 players with interest management).
- **Lag-compensated hit registration** validated across 50/100/150 ms simulated pings.
- **Peeker's-advantage window** swept across interpolation depth (the gold interview material), persisted to Postgres telemetry.

## Tech stack

| Layer | Tech |
|-------|------|
| Server simulation | **Go** — fixed 64Hz authoritative loop, lag-comp ring buffer, anti-cheat (input/shot validation, rate limiting) |
| Deterministic sim | **Rust** crate (shared) + Go mirror, Q16.16 fixed-point, conformance-tested |
| Client | **Rust → WebAssembly** (prediction, reconciliation, interpolation) |
| Rendering | **Three.js** neon-noir 3D (bloom, tracers, damage numbers, kill feed) |
| Frontend shell | **TypeScript + React + Vite** |
| Protocol | custom **binary WebSocket** protocol, delta-compressed |
| Persistence / infra | **Postgres** (stash, telemetry), **Redis** matchmaker, **Docker**, Prometheus + Grafana |
| CI | GitHub Actions — builds WASM, runs Go (`-race`) + Rust + web tests, cross-language conformance |

## Run it locally

```bash
# 1. Game server (standalone — no DB needed for the core loop)
cd server && go run ./cmd/exfil-server      # listens on :8080

# 2. Web client (in another terminal)
cd web && npm install && npm run dev         # serves http://localhost:5173
```

Open http://localhost:5173, click **Queue for raid**, and fight your way to a green extraction zone. WASD to move, click to shoot, E to grab loot.

```bash
make build   # build the sim crate + Go server
make test    # Go (-race) + Rust + cross-language conformance
```

The verification harness — `cd server && go run ./cmd/harness` — prints the measured snapshot sizes, hit-registration accuracy across ping ranges, and the peeker's-advantage sweep.

## Roadmap — new features coming soon

Exfil is under active development. Next up:

- **Real loot** — functional items you pick up and use, not just markers on the ground.
- **Loot persistence** — a Tarkov-style stash that survives across raids (extract to keep it, die and lose it), backed by Postgres.
- **Multiple maps** — more arenas with distinct layouts and extraction routes.

You already spawn with a four-weapon loadout — pistol, auto rifle, sniper, and shotgun, each with its own range, fire rate, and damage (press 1–4 to switch).

## Engineering notes

- **Deploy-ready:** the server packages as a distroless Docker image for Fly.io; the web client is a static build for Cloudflare Pages. Dockerfiles, `fly.toml`, and Cloudflare config are checked in and build-verified — see [`deploy/README.md`](deploy/README.md).
- **Design docs:** specs and step-by-step implementation plans live in [`docs/superpowers/specs/`](docs/superpowers/specs/) and [`docs/superpowers/plans/`](docs/superpowers/plans/); the deterministic-simulation contract is [`protocol/SIMULATION.md`](protocol/SIMULATION.md).
