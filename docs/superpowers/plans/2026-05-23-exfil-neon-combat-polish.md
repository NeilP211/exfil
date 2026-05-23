# Neon Combat Polish Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make Exfil's 3D view photograph and play like a real game in a demo clip — neon-noir mood with bloom, two-way tracer crossfire (ranged scavs), draining health bars, dramatic deaths, damage numbers, kill feed, camera shake.

**Architecture:** Frontend `renderer3d.ts` becomes a thin orchestrator over focused pool modules under `web/src/render/three/`. Server gains ranged scavs + a hub shot-log broadcast (`ShotEvents` 0x26) and scav `heading`. Hits/damage/kills/player-facing are derived client-side from existing state. The deterministic Rust↔Go sim/delta path is untouched.

**Tech Stack:** TypeScript + Three.js (incl. `three/examples/jsm` postprocessing) + Vite/Vitest (web); Go + `go test -race` (server); custom binary WS protocol mirrored in `protocol.go`/`protocol.ts`.

Spec: `docs/superpowers/specs/2026-05-23-exfil-neon-combat-polish-design.md`.

---

## Phase 1 — Neon mood + post-FX (frontend-only, no protocol)

Recolor the scene emissive, add a glowing grid + neon wall rims + glowing zones, and a bloom/vignette/CA/FXAA composer. Camera shake scaffold. Verified by screenshot.

### Task 1.1: Post-FX composer module
**Files:** Create `web/src/render/three/postfx.ts`
- Build `class PostFX { constructor(renderer, scene, camera, size); resize(size); render(); setShake(...) }` wrapping `EffectComposer` with `RenderPass` → `UnrealBloomPass(strength 0.8, radius 0.4, threshold 0.6)` → `ShaderPass(Vignette+ChromaticAberration custom shader)` → `ShaderPass(FXAAShader)`.
- Import from `three/examples/jsm/postprocessing/*` and `three/examples/jsm/shaders/*`.
- `renderer3d.ts`: disable `antialias` in `WebGLRenderer`, set clear `#05060a`, route final draw through `PostFX.render()`.
- [ ] Implement, wire into `renderer3d.ts`.
- [ ] `cd web && npm run build` succeeds (typecheck).

### Task 1.2: Neon scene
**Files:** Create `web/src/render/three/scene.ts`; modify `renderer3d.ts` (move static-world construction here)
- `buildScene(scene)` adds: ground `#07090f` + glowing cyan grid (`THREE.GridHelper` or shader), emissive wall bodies `#0c1422` with bright cyan rim (edges via `EdgesGeometry`/`LineSegments` emissive `#2ee6ff`), glowing green extraction slabs `#2bff88`, ambient + key directional light, subtle fog/vignette background.
- Recolor actors emissive: local `#2ee6ff`, enemy `#ff3b54`, scav `#ff2ea0` (apply in actors module next phase; for now recolor existing inline meshes so Phase 1 screenshots show neon).
- [ ] Implement; `npm run build`.

### Task 1.3: Camera module + shake scaffold
**Files:** Create `web/src/render/three/camera.ts`
- `class FollowCamera { camera; update(x, y, dt); addTrauma(amount) }` — trauma decays ~1.5/s, `shake = trauma²` applied as small positional/rotational jitter on top of the existing tilted follow (`pos = (x, 70, y+55)`, lookAt `(x,0,y)`).
- `renderer3d.ts` uses it in `render()`.
- [ ] Implement; `npm run build`.

### Task 1.4: Screenshot verify Phase 1
- [ ] Run app in a real browser (Vite dev + Go server), enter a match, screenshot. Confirm neon mood + bloom read well. Tune bloom/colors. Commit.

---

## Phase 2 — Protocol: scav heading + ShotEvents (Go + web)

### Task 2.1: `ScavEntry.heading` round-trip (Go, TDD)
**Files:** Modify `server/internal/protocol/protocol.go` (ScavEntry/ScavState 16→17 bytes), `server/internal/protocol/protocol_test.go`
- [ ] Add failing test: encode a `ScavState` with `Heading` set, decode, assert equal incl. heading.
- [ ] Run `cd server && go test ./internal/protocol/ -run ScavState` → FAIL.
- [ ] Add `Heading uint8` to `ScavEntry`; bump record to 17 bytes (`heading` at `off+16`); update Encode/DecodeScavState sizes/offsets.
- [ ] `go test ./internal/protocol/ -run ScavState` → PASS. Commit.

### Task 2.2: `ShotEvents` message (Go, TDD)
**Files:** Modify `protocol.go` (add `TypeShotEvents = 0x26`, `ShotEvent{FromX,FromY,ToX,ToY int32; ShooterKind uint8}`, `ShotEvents{Shots []ShotEvent}`, Encode/Decode), `protocol_test.go`
- [ ] Failing round-trip test (2 shots, mixed shooterKind).
- [ ] Implement: `[0x26][count]` + count × `[fromX i32][fromY i32][toX i32][toY i32][kind u8]` (17 bytes/shot).
- [ ] Test PASS. Commit.

### Task 2.3: web decoders
**Files:** Modify `web/src/protocol.ts`, `web/src/protocol.test.ts`
- [ ] Add `heading` to `ScavEntry`/`decodeScavState` (17-byte stride); add `TYPE_SHOT_EVENTS = 0x26`, `ShotEvent` interface, `decodeShotEvents`.
- [ ] Vitest round-trip (build bytes matching Go layout, decode, assert). `npm run test` PASS. Commit.

---

## Phase 3 — Server: ranged scavs + shot-log broadcast (Go, TDD)

### Task 3.1: Hub shot-log
**Files:** Modify `server/internal/hub/hub.go`, `hub/hub_test.go`
- [ ] Add `shotLog []protocol.ShotEvent` + `appendShot(...)` + `DrainShots() []protocol.ShotEvent` (mutex-guarded). Test: append 3, drain returns 3 + empties.
- [ ] PASS. Commit.

### Task 3.2: Scav ranged behavior
**Files:** Modify `server/internal/scav/scav.go`, `scav/scav_test.go`
- Add consts `scavShotDamage=8`, `fireCooldown=40`, reuse `shotRange=60`. Add `Heading uint8` to `Scav`. New return type from `Update`: `(attacks []Attack, shots []Shot)` where `Shot{FromX,FromY,ToX,ToY fixedp.Fixed; TargetSlot int}`.
- Logic: if target in aggro & beyond melee & within shotRange & `lineOfSight(s,target)` (sample `sim.PointInWall` ~1u along ray) → on `fireCooldown==0` push Shot toward target, damage target, set cooldown; set `Heading` from atan2(dy,dx) quantized. Melee retained. Wander sets heading from move dir.
- [ ] Tests (deterministic seed): (a) target in range+clear LOS → a shot is produced + target slot damaged within cooldown window; (b) wall between → no shot; (c) point-blank → melee attack, no shot. Update existing `Update` callers/signature.
- [ ] `go test -race ./internal/scav/` PASS. Commit.

### Task 3.3: Wire scav shots + heading into hub & wsapi
**Files:** Modify `hub/hub.go` (`TickScavs` consumes new `Update` return: apply damage, `appendShot`), `ResolveShot`/`ResolveScavShot` append player shot rays; `ScavList` carries heading. Modify `wsapi/wsapi.go` (`scavStateOf` includes heading; after scav msg, encode+write `ShotEvents` from `DrainShots()`).
- [ ] `go test -race ./...` PASS. Commit.

---

## Phase 4 — Frontend combat juice on new data

### Task 4.1: Extend RenderState + Match.tsx derivation
**Files:** Modify `web/src/renderer.ts` (RenderState: `actors: ActorView[]`, `shots: ShotView[]`, `damageEvents`, `deathEvents`; `ActorView{id,kind:'local'|'enemy'|'scav',x,y,heading,health,maxHealth,alive}`), `web/src/Match.tsx`, `web/src/render/types.ts`
- Match.tsx: build `actors` from local player + delta-snapshot remotes (heading from velocity, exact aim for local) + ScavState (heading + health); keep `prevHealth` maps → emit `damageEvents{x,y,amount,kind}` on drops and `deathEvents{kind,id}` on alive→dead; consume `ShotEvents` (skip own slot) → `shots` (+ camera trauma if local shooter); local-player damage → trauma.
- [ ] `npm run build` + vitest for derivation helpers (extract pure fns: `deriveDamageEvents(prev,next)`, `headingFromVelocity`). Commit.

### Task 4.2: ActorPool (capsule + emissive + facing wedge + health bar + flash + dissolve)
**Files:** Create `web/src/render/three/actors.ts`; modify `renderer3d.ts`
- `class ActorPool { sync(actors, damageEvents, deathEvents, dt) }` — pooled capsule per id; emissive by kind; child facing wedge rotated to heading; billboard health bar (canvas-texture or quad pair, green→amber→red); hit-flash on matching damageEvent (emissive→white 120ms); death-dissolve on deathEvent (0.5s scale/fade/flash then release).
- [ ] Implement; `npm run build`; screenshot a hit. Commit.

### Task 4.3: TracerPool + muzzle flash
**Files:** Create `web/src/render/three/tracers.ts`; modify `renderer3d.ts`
- `class TracerPool { spawn(shot); update(dt) }` — bloomed line, tint by shooterKind (cyan/magenta), fade over lifetime; additive muzzle-flash sprite at origin ~80ms.
- Match.tsx `shots` → `spawn`. Keep local predicted tracer.
- [ ] Implement; `npm run build`; screenshot crossfire. Commit.

### Task 4.4: ParticlePool
**Files:** Create `web/src/render/three/particles.ts`; modify `renderer3d.ts`
- `class ParticlePool { emit(kind:'spark'|'death'|'dust', x, y); update(dt) }` — pooled additive points. Impact sparks at shot endpoints, death burst on deathEvent, subtle dust under moving actors.
- [ ] Implement; `npm run build`; screenshot. Commit.

---

## Phase 5 — Damage numbers + kill feed

### Task 5.1: DamageNumberPool
**Files:** Create `web/src/render/three/damageNumbers.ts`; modify `renderer3d.ts`
- `class DamageNumberPool { spawn(x,y,amount,color); update(dt) }` — billboarded canvas-texture sprite, rises + fades ~0.8s. White for enemy damage, red for local-player damage. Fed from `damageEvents`.
- [ ] Implement; `npm run build`; screenshot. Commit.

### Task 5.2: Kill feed HUD
**Files:** Modify `web/src/components/Hud.tsx` (or create `KillFeed.tsx`), `Match.tsx`
- React list fed by `deathEvents` → entries ("Scav eliminated" / "Player Slot N eliminated"), newest on top, fade after a few seconds.
- [ ] Implement; `npm run build`; screenshot. Commit.

---

## Phase 6 — Full verification + tuning

- [ ] Run full app in a real browser; stage a firefight; capture stills/short clip; confirm crossfire, health bars, deaths, damage numbers, kill feed all read.
- [ ] Tune bloom strength/threshold + palette for the best frame.
- [ ] Refresh README screenshots.
- [ ] Final: `cd server && go test -race ./...`; `cd web && npm run build && npm run test`; Rust `cargo test && cargo clippy -- -D warnings` **iff** protocol-rs touched (confirm it isn't). Report verified status.
- [ ] Commit; push branch `neon-combat-polish`.

---

## Self-review notes
- **Spec coverage:** art direction → 1.2/4.2; protocol (scav heading, ShotEvents, no player-heading wire) → Phase 2; ranged scavs + LOS + heading → 3.2; client-derived hits/deaths/facing → 4.1; all effects (bloom, grid, rims, zones, health bars, facing wedge, hit flash, dissolve, tracers, muzzle, sparks, dust, damage numbers, kill feed, shake) → 1.x/4.x/5.x; testing → each task + Phase 6. Covered.
- **Determinism:** no task touches `sim` tick/delta player record. Confirmed.
- **Rust:** no task modifies protocol-rs; Phase 6 confirms input/delta codecs unaffected.
