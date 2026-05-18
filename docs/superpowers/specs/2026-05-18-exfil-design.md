# Exfil — Authoritative Server Extraction Shooter

**Design spec — 2026-05-18**

Project 3 in Neil's portfolio series (after Crypt and FitGraph). A browser-based
top-down extraction shooter for 4–6 players, built to explore competitive-shooter
netcode tradeoffs from the engineer's side: tick rate, lag compensation,
client-side prediction, favor-the-shooter vs favor-the-defender, and the
peeker's-advantage window.

## 1. Goal and resume framing

The point of the project is not the game — it is the netcode. The deliverable is
an honest, measured exploration of authoritative-server shooter architecture:

- An authoritative Go server running a deterministic simulation at a fixed 64Hz
  tick rate.
- A Rust client (compiled to WebAssembly) that predicts locally and reconciles
  against authoritative server state.
- Server-side lag compensation: a ring buffer of recent world states for shot
  rewinding, so hits are validated against what the shooter actually saw.
- Quantified results: peeker's-advantage window in milliseconds, hit-registration
  accuracy across simulated ping ranges, delta-snapshot sizes, tick stability.

Everything is verified by an automated harness — there are no human playtests in
the acceptance criteria.

## 2. Scope decisions

Settled with the user during brainstorming:

- **Deployment:** deploy-*ready*, not deployed. The repo ships multi-stage
  Dockerfiles, a Fly.io `fly.toml`, Cloudflare Pages config, and GitHub Actions
  that build the WASM artifact and run all tests. The actual `fly deploy` /
  Pages publish is left as documented commands; no cloud accounts, tokens, or
  billing are required.
- **AI scavs:** stretch goal, not core. Core ships player-only matches. The
  verification harness uses scripted headless bot clients, not in-game NPCs.
- **Repo:** single monorepo at `~/projects/exfil`, private GitHub repo under
  `NeilP211`. Commit and push after every phase.

### Out of scope (documented stretch goals)

AI scavs wandering the map; audio occlusion around walls; server-side replay /
spectator system; multi-map rotation; WebTransport (QUIC) transport instead of
WebSockets. None of these are built in the core; they are listed here so the
architecture leaves room for them but does not implement them.

## 3. Key architectural decision: cross-language determinism

The server simulation is Go and the client prediction simulation is Rust. Both
must be deterministic and both use fixed-point math. Two implementations of the
same physics in two languages is the classic drift trap: if they do not agree
bit-for-bit, client prediction produces a stream of micro-corrections instead of
clean reconciliation.

**Chosen approach — two implementations, one contract, conformance-tested:**

1. A written **simulation contract** (`protocol/SIMULATION.md`) fixes every
   detail that determinism depends on: Q16.16 fixed-point format and rounding,
   exact order of integration and collision resolution, the named RNG algorithm
   (PCG32) and how it is seeded, and tick semantics.
2. The simulation is implemented twice: in Go (`server`) and in Rust (the `sim`
   crate, shared by both the WASM client and the native bot clients).
3. A versioned **conformance corpus** maps `(seed, initial_state, input_stream)`
   to a per-tick sequence of state hashes. CI replays the corpus against *both*
   implementations; any divergence fails the build.

This keeps both the Go and the Rust resume signals intact, makes the determinism
work explicit and testable, and the conformance harness is itself strong
interview material.

**Rejected alternative:** a single Rust simulation core called from the Go
server via cgo. Rejected because it weakens the "authoritative Go server" story
and cgo calls in a 64Hz hot loop are awkward and add FFI overhead.

## 4. Repository layout

```
exfil/
  sim/            Rust crate — deterministic simulation core (WASM + native)
  client/         Rust — prediction, reconciliation, interpolation, Canvas2D render
  server/         Go — 64Hz tick loop, lag compensation, interest mgmt, hit reg
  protocol/       binary protocol spec, SIMULATION.md, Go & Rust codecs, corpus
  matchmaker/     Go service + Redis queue / active-match registry
  web/            TypeScript + React shell — lobby, stash, scoreboard, settings
  harness/        headless bot clients + latency injection + measurement
  db/             Postgres schema + migrations
  deploy/         multi-stage Dockerfiles, fly.toml, Cloudflare Pages config
  observability/  Prometheus config, Grafana dashboards, OpenTelemetry wiring
  docs/           specs and plans
```

The `sim` and `client` Rust code lives in a Cargo workspace. `server` and
`matchmaker` are Go modules. `web` is a standalone TypeScript/React app.

## 5. Component design

### 5.1 Simulation core (`sim`, Rust)

Pure, deterministic, no I/O. Owns the world-state types (players, projectiles,
loot, map geometry), fixed-point math, deterministic RNG, movement integration,
and collision resolution. Compiled to WASM for the browser client and natively
for the bot clients and tests. Has no concept of networking — it advances a
`WorldState` by one tick given a set of per-player inputs.

### 5.2 Authoritative server (`server`, Go)

- **Tick loop:** fixed 64Hz timestep (15.625 ms). Drains each client's input
  queue in sequence-number order, advances the authoritative `WorldState` one
  tick via the Go simulation, and records the new state.
- **World-state ring buffer:** retains the last ~1 second of world states (64+
  ticks) for lag-compensated hit validation.
- **Input queue per client:** inputs arrive over WebSocket tagged with sequence
  numbers; the loop consumes them deterministically.
- **Hit registration:** on a shot, rewind world state to the shooter's perceived
  time (their interpolated view), validate the shot ray geometrically against
  rewound entity positions, apply damage, broadcast a hit event.
- **Interest management:** per client, filter the world to entities within that
  client's vision cone or audio range before snapshotting.
- **Anti-cheat:** reject impossible movement (speed / teleport validation
  against the simulation's movement limits), validate every shot geometrically,
  rate-limit inputs per tick.

### 5.3 Client (`client`, Rust → WASM + native)

- **Prediction:** local player input is applied immediately to a predicted
  `WorldState` using the `sim` crate; each input carries a sequence number and
  is buffered until acknowledged.
- **Reconciliation:** on an authoritative snapshot, the client snaps the local
  player to the corrected state and replays all still-unacked inputs through the
  simulation from there.
- **Interpolation buffer:** remote entities are rendered ~100 ms in the past for
  visual smoothness, with an extrapolation fallback when packets are lost.
- **Render:** Canvas2D top-down view, plus a toggleable diagnostics overlay.
- **Native build:** the same crate compiles without the render layer as a
  headless bot client for the harness.

### 5.4 Binary protocol (`protocol`)

Custom binary wire protocol with framed messages. Input messages (client →
server) carry sequence number and input bitfield/axes. Snapshot messages
(server → client) are **delta-compressed**: the server diffs the current state
against the last snapshot that client acknowledged and sends only the changed
fields, targeting under 1 KB per snapshot at 6 players with interest management
on. Codecs are implemented in both Go and Rust and verified against a shared
conformance corpus.

### 5.5 Matchmaker (`matchmaker`, Go + Redis)

Holds the matchmaking queue and the active-match registry in Redis. Queue →
matchmaker assigns players to a game server → players load → match runs →
players extract or die → results are written to Postgres → players return to the
lobby.

### 5.6 Persistence (`db`, Postgres)

Tables for player stash, per-raid inventory, match history, item catalog, and
long-term telemetry (peeker's-advantage measurements, hit-reg accuracy
distributions). Raid outcome determines carry-over: extract keeps loot, death
loses it. Persistence survives server restarts (verified by integration test).

### 5.7 Web shell (`web`, TypeScript + React)

Lobby, stash UI, scoreboard, and settings. Hosts the Canvas2D game canvas and
loads the WASM client. The in-game diagnostics overlay shows live ping, server
tick rate, prediction-error frequency, packets/sec in and out, and the current
peeker's-advantage window.

## 6. Verification strategy

There are no human playtests in the acceptance criteria. The `client` crate
compiles both to WASM (browser) and natively (headless bot). The harness spawns
the real Go server plus N native bot clients over real WebSockets, injects
latency / jitter / packet loss per connection, runs scripted scenarios, and
measures:

- **Peeker's-advantage window** — a scripted defender-behind-cover vs peeker
  scenario; the harness measures the millisecond gap between when each side
  first sees the other. The interpolation-buffer size is swept and the effect on
  the window is charted. This is the headline result.
- **Hit-registration accuracy** — 10,000+ recorded shots at 50 / 100 / 150 ms
  simulated ping, compared against geometric ground truth.
- **Delta-snapshot size** — the instrumented server asserts P95 snapshot size
  under 1 KB at 6 clients with interest management enabled.
- **Tick stability** — a 10-minute, 6-player match asserts zero tick drops.
- **Deterministic simulation** — 10,000+ recorded input streams are replayed and
  asserted to produce identical per-tick state hashes, against both the Go and
  the Rust implementations.

Results are exported as Prometheus metrics, visualized in Grafana, and written
to Postgres for long-term comparison. OpenTelemetry traces cover the server.

## 7. Target numbers (acceptance criteria)

- Sustained 64Hz server tick rate with 6 players, zero tick drops over a
  10-minute match.
- P95 input-to-acknowledgment under 50 ms on a local network.
- Delta snapshots under 1 KB per tick at 6 players with interest management on.
- Hit-registration accuracy verified across 10,000+ recorded shots at 50 / 100 /
  150 ms simulated ping.
- A measured peeker's-advantage window, in milliseconds, with a chart of how
  interpolation-buffer tuning moves it.
- Persistent inventory survives a server restart (write inventory → restart →
  read inventory integration test).
- 10,000+ replayed tick streams with zero state divergence across both
  implementations.
- Prediction divergence frequency measured at 100 ms+ simulated ping (proxy for
  "playable feel").

## 8. Phase breakdown

Each phase ends with a build, the full test suite, a reported verified build
status, and a commit + push. Each phase is explained in a few bullets and waits
for explicit "go ahead" before building.

0. Repo scaffold — Cargo + Go workspaces, web app skeleton, Docker Compose, CI
   skeleton, README, GitHub repo created and pushed.
1. Simulation contract (`SIMULATION.md`) + deterministic `sim` crate —
   fixed-point math, PCG32 RNG, world-state types, movement integration.
2. Go authoritative 64Hz tick loop + per-client input queue + deterministic
   replay test.
3. Binary protocol — message framing, input / snapshot messages, Go and Rust
   codecs, conformance corpus.
4. WebSocket transport + connection lifecycle (handshake, join, leave).
5. Client prediction (Rust, native + WASM builds) — predicted movement, input
   sequence numbers, send loop.
6. Server reconciliation — client buffers unacked inputs and replays them from
   the corrected authoritative state.
7. Delta-compressed snapshots — per-client baseline diffing and ack tracking.
8. Interest management — vision-cone and audio-range filtering per client.
9. Remote-entity interpolation buffer + extrapolation fallback for packet loss.
10. Shooting + server-side lag compensation — world-state ring buffer, rewind to
    shooter's perceived time, geometric hit validation, hit events, damage.
11. Loot system — server-authoritative item spawns, proximity- and
    inventory-space-validated pickup.
12. One designed map — multiple cover positions, high-risk/high-reward loot
    zones, multiple extraction points with timed availability.
13. Match lifecycle + Postgres persistence (stash, inventory, match history,
    item catalog) + matchmaker service + Redis queue and registry.
14. React shell + Canvas2D render loop + WASM client integration + in-game
    diagnostics overlay.
15. Anti-cheat — movement validation, shot validation, input rate limiting.
16. Verification harness + Prometheus / Grafana / OpenTelemetry + telemetry
    written to Postgres.
17. Deploy-ready packaging — multi-stage Dockerfiles, `fly.toml`, Cloudflare
    Pages config, finalized GitHub Actions building WASM and running Go, Rust,
    and deterministic-simulation tests.

## 9. Risks

- **Cross-language sim drift** — mitigated by the simulation contract and the
  CI conformance corpus (Section 3). This is the highest-risk item.
- **Rust → WASM toolchain friction** — the `client` crate is structured so the
  simulation and netcode are testable natively; only the render layer is
  WASM-specific.
- **Scope** — 17 phases is large. The phase order is chosen so each phase builds
  on a tested foundation, and verification (Phase 16) can measure earlier
  subsystems incrementally rather than only at the end.
