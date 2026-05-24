# Exfil

An authoritative-server top-down extraction shooter, built to explore
competitive-shooter netcode: 64Hz tick rate, client-side prediction,
server reconciliation, lag compensation, and the peeker's-advantage window.

![Exfil — a neon-noir firefight: the cyan player lays down tracer fire across the arena, with the live netcode HUD (tick rate, prediction error, peeker's advantage) in the corner.](docs/assets/neon-combat.png)

- **Server:** Go, deterministic simulation at a fixed 64Hz tick.
- **Client:** Rust compiled to WebAssembly — prediction & reconciliation.
- **Protocol:** custom binary WebSocket protocol with delta-compressed snapshots.

See `docs/superpowers/specs/` for the design and `docs/superpowers/plans/`
for the implementation plans.

## In motion

Ranged scavs return fire, health bars drain, floating damage numbers pop, and
the kill feed stacks up — all derived client-side from the authoritative
delta-snapshot stream, then drawn with bloom, neon tracers, and death dissolves.

![Exfil combat close-up: a "-25" damage number over a dissolving scav, a death-particle burst, and a stacked "Scav eliminated" kill feed.](docs/assets/neon-combat-kills.png)

## Build

```
make build   # build sim crate + Go server
make test    # run all tests
```

## Deployment

The project is deploy-ready — see [`deploy/README.md`](deploy/README.md). The
game server packages as a distroless Docker image for Fly.io; the web client
is a static build for Cloudflare Pages. Both Dockerfiles, `fly.toml`, and the
Cloudflare Pages config are checked in and build-verified.
