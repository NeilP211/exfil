# Exfil

An authoritative-server top-down extraction shooter, built to explore
competitive-shooter netcode: 64Hz tick rate, client-side prediction,
server reconciliation, lag compensation, and the peeker's-advantage window.

- **Server:** Go, deterministic simulation at a fixed 64Hz tick.
- **Client:** Rust compiled to WebAssembly — prediction & reconciliation.
- **Protocol:** custom binary WebSocket protocol with delta-compressed snapshots.

See `docs/superpowers/specs/` for the design and `docs/superpowers/plans/`
for the implementation plans.

## Build

```
make build   # build sim crate + Go server
make test    # run all tests
```
