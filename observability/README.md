# Observability

The Exfil server exposes Prometheus metrics at `/metrics` (port 8080).

- `exfil_ticks_total` — authoritative ticks executed
- `exfil_tick_drops_total` — ticks that fell a full interval behind
- `exfil_snapshot_bytes` — delta-snapshot size histogram
- `exfil_hits_total` — validated lag-compensated hits

`docker compose up -d prometheus grafana` starts Prometheus (scraping the
server) and Grafana. Import `grafana-dashboard.json` in Grafana to see tick
rate, tick drops, P95 snapshot size, and hit rate.

The verification harness (`go run ./server/cmd/harness`) measures snapshot
size, hit-registration accuracy across simulated pings, and the
peeker's-advantage window; with `EXFIL_DATABASE_URL` set it stores the results
in the Postgres `telemetry` table for long-term comparison.
