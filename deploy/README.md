# Deployment

Exfil is **deploy-ready**: every artifact and config below is checked in and
verified to build. The actual deploy commands are documented, not run — they
need cloud accounts and tokens.

## Components

| Component   | Artifact            | Target            |
|-------------|---------------------|-------------------|
| Game server | `Dockerfile`        | Fly.io            |
| Web client  | `web/Dockerfile`    | Cloudflare Pages  |

## Game server → Fly.io

The server is a distroless Docker image built from the repo-root `Dockerfile`.

```
docker build -t exfil-server .              # build locally
fly auth login                              # one-time
fly deploy                                  # uses fly.toml
```

`fly.toml` runs the server on `shared-cpu-1x` in `iad` with a `/healthz`
check; Fly's multi-region scaling (`fly scale count`, `fly regions add`)
places instances close to players for low ping.

## Web client → Cloudflare Pages

The client is a static Vite build.

```
cd web && npm run build                     # produces web/dist
wrangler pages deploy dist                  # uses web/wrangler.toml
```

Alternatively, point a Cloudflare Pages project at this repo with build
command `npm run build`, root directory `web`, output directory `dist`.

The web client also has its own `web/Dockerfile` (nginx) for container-based
hosting.

## Dependencies

`docker compose up -d postgres redis` brings up the Postgres stash and the
Redis matchmaker locally; `docker compose up -d prometheus grafana` adds
observability. In production, point `EXFIL_DATABASE_URL` and `EXFIL_REDIS_ADDR`
at managed instances.

## CI

GitHub Actions (`.github/workflows/ci.yml`) builds and tests on every push:
the `rust` and `go` jobs run the full test suites (Go with `-race` and live
Postgres/Redis services), `wasm` builds the WebAssembly artifact, and `web`
builds and tests the client.
