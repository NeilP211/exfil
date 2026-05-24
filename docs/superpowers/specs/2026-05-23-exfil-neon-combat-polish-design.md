# Exfil — Neon Combat Polish · Design

**Date:** 2026-05-23
**Status:** Approved design, pending spec review
**Topic:** 3D renderer + scav-AI polish, optimized for a demo clip / screenshots

## 1. Goal & success criteria

Make the 3D view photograph and play like a real game in a 15–30s clip. A viewer
should instantly read **who is fighting whom, who is winning, and who just died**.

Concretely, the polished build delivers:

- A neon-noir scene with real glow (bloom) that looks good in a still frame.
- Two-way tracer crossfire — players **and** scavs shoot.
- Health bars over every actor, visibly draining under fire.
- Dramatic deaths (dissolve + particle burst), muzzle flashes, impact sparks,
  floating damage numbers, a kill feed, and subtle camera shake.

Out of scope: recording/producing the clip itself (Neil captures), networking/
deploy work, balance tuning beyond what reads well on camera, and any change to
the deterministic Rust↔Go simulation contract.

## 2. Art direction (locked): Neon Noir

Maximally-separated hues for instant readability, everything emissive so bloom
makes it glow:

| Element            | Color        | Notes                                    |
|--------------------|--------------|------------------------------------------|
| Background / clear | `#05060a`    | near-black                               |
| Ground             | `#07090f`    | + faint glowing cyan grid, radial vignette |
| Walls              | body `#0c1422` | emissive cyan rim `#2ee6ff`            |
| Extraction zones   | `#2bff88`    | emissive green slab                      |
| Local player       | `#2ee6ff`    | cyan, emissive                           |
| Enemy players      | `#ff3b54`    | hot red, emissive                        |
| Scavs              | `#ff2ea0`    | magenta, emissive                        |
| Player tracers     | cyan-white   | bloomed                                  |
| Scav tracers       | magenta-white| bloomed (so the *source* of fire reads) |
| Loot: ammo/medkit/valuable | gold / green / `#b06bff` | emissive; valuable→purple to avoid clashing with scav magenta |

## 3. Protocol changes (minimal; deterministic sim/delta path untouched)

Verified against `server/internal/protocol/protocol.go`, `web/src/protocol.ts`,
and `server/internal/wsapi/wsapi.go`.

1. **Scav health — no change.** `ScavEntry`/`ScavState` already carry `Health`
   (16-byte record); `web/src/protocol.ts decodeScavState` already decodes it.
   Work is purely client-side: thread it into `ScavView`/`RenderState`.

2. **Scav heading — add `heading u8` to `ScavEntry`.** `ScavState` (type `0x25`)
   is a standalone full-state message, so this is a localized 16→17-byte record
   change in `protocol.go` (Encode/DecodeScavState) and `protocol.ts`
   (decodeScavState). Heading = quantized angle (0–255 ↦ 0–2π), direction to the
   scav's current target, or last move direction when wandering.

3. **Shot events — new message `TypeShotEvents = 0x26`.** Broadcast each
   snapshot tick alongside scav state:
   `[0x26][count]` then `count ×` `[fromX i32][fromY i32][toX i32][toY i32][shooterKind u8]`
   (shooterKind: 0 = player, 1 = scav). Carries every shot fired since the last
   broadcast (players + scavs, hits **and** misses) so all clients render tracers
   and muzzle flashes. The server accumulates shots in a hub-level, mutex-guarded
   log drained per broadcast tick; the local client ignores events whose shooter
   is itself (it already drew its predicted tracer).

4. **Player heading — derived client-side, no protocol change** (deviation from
   the approved "heading byte for all actors"; see §9). Local player facing is
   exact from its own aim; remote-player facing is inferred from velocity
   (movement direction between snapshots), holding the last heading when idle.
   Rationale: accurate *player* heading would require threading aim through the
   `Input` message and the sim-coupled delta-snapshot path (and the Rust input
   codec) for marginal benefit with 1–2 human players in a top-down view. Scav
   heading — the AI showpiece — is transmitted accurately (item 2).

5. **Hits / damage / kills — derived client-side, no protocol change.** The
   client compares consecutive states: a player/scav health drop = a hit of that
   magnitude at that actor's position (→ hit flash + damage number); an
   alive→dead transition = a death (→ dissolve + particle burst + kill-feed
   entry). Player health comes from the existing delta snapshot; scav health from
   `ScavState`.

**Determinism:** none of the above touches sim tick hashes, `sim.PlayerState`, or
the delta encoder's player record. Scavs remain outside the deterministic sim.

## 4. Server changes (Go)

- **`scav/scav.go` — ranged combat.** When a player is within `aggroRadius`
  (22u), beyond `attackRadius` (2u), within `shotRange` (60u), and has
  line-of-sight, the scav fires on a fire cooldown. LOS = sample `sim.PointInWall`
  along the ray (≈1u steps) to the target. Accuracy/spread rolls use the existing
  seeded `simrng.Pcg32` so behavior stays reproducible. Hits apply `scavShotDamage`
  to the target player; melee at point-blank is retained. Track `Heading` per scav
  (toward target, else last move dir). `Update` returns fired shots alongside
  attacks.
- **`hub/hub.go` — `TickScavs`.** Collect scav shots, apply player damage via
  `DamagePlayer`, and append shots to the hub shot-log for broadcast. Add a
  mutex-guarded `[]ShotEvent` log with append (from scav ticks and from player
  `ResolveShot`) and a `DrainShots()` used by the writer loop.
- **`wsapi/wsapi.go`.** Extend `scavStateOf` to include `Heading`; after the scav
  message, encode and write a `ShotEvents` message from `DrainShots()`.
- **Player shots into the log.** `ResolveShot` / `ResolveScavShot` record the
  player's shot ray (origin = shooter pos, end = aim-clamped endpoint) into the
  shot-log so remote clients see player tracers too.

## 5. Frontend architecture (`web/src/render/`)

Split so each module has one purpose and is independently understandable; the
current 238-line `renderer3d.ts` becomes a thin orchestrator. `renderer2d.ts`
stays untouched as the `V`-toggle fallback. The `GameRenderer` interface
(`render/types.ts`) gains whatever the orchestrator needs to receive effect
events (extended `RenderState`).

```
render/renderer3d.ts        orchestrator: owns scene + pools + postfx + camera; render(state)
render/three/scene.ts       static world: neon grid floor, walls + emissive rims, glowing zones, lights, vignette bg
render/three/actors.ts      ActorPool: capsule + emissive-by-kind + facing wedge + health-bar billboard
                            + hit-flash timer + death-dissolve animation
render/three/tracers.ts     TracerPool: bloomed line segments (age fade) + muzzle-flash sprites
render/three/particles.ts   ParticlePool: impact sparks, death bursts, movement dust (pooled)
render/three/damageNumbers.ts  DamageNumberPool: billboarded rising/fading "-25" sprites
render/three/postfx.ts      EffectComposer: RenderPass → UnrealBloomPass → vignette → chromatic aberration → FXAA
render/three/camera.ts      FollowCamera: follow target + trauma-based shake
```

(Health-bar construction lives inside `actors.ts` rather than its own module to
keep the count sane.) Kill feed is a React HUD component (extend `Hud.tsx` or add
`KillFeed.tsx`), fed kill events from `Match.tsx`.

Post stack uses `three/examples/jsm` modules (already shipped with `three`, no new
dependency): `EffectComposer`, `RenderPass`, `UnrealBloomPass` (strength ≈0.8,
radius ≈0.4, threshold ≈0.6), `ShaderPass` for vignette + subtle chromatic
aberration (≈0.0015), and `FXAAShader`/`SMAAPass`. `WebGLRenderer` MSAA
(`antialias`) is disabled in favor of FXAA/SMAA in the composer.

## 6. RenderState & data flow

`Match.tsx` becomes the effect-derivation hub:

- **Inputs:** delta snapshot (player pos + health), `ScavState` (scav pos +
  health + heading), `ShotEvents` (shots this tick).
- **Derivation:** keep `prevHealth` maps (per player slot, per scav id). On
  decrease → push a damage event `{x, y, amount, targetKind}`. On alive→dead →
  push a death/kill event. Compute remote-player heading from position deltas.
- **Output `RenderState`** (extended): `actors` (id, kind ∈ {local, enemy, scav},
  x, y, heading, health, maxHealth, alive), `shots` (this tick), `damageEvents`,
  `deathEvents`, plus existing `loot`, `aim`, `size`. The renderer advances its
  effect pools by frame `dt`; transient effects (tracers, flashes, damage numbers,
  dissolves, particles) own their own lifetimes inside the pools.
- **Camera shake:** own-fire adds small trauma; local-player damage adds larger
  trauma + a brief screen vignette pulse + red damage numbers.

Local player's own shots: keep the existing client-side predicted tracer; ignore
the echoed `ShotEvents` entry for own slot to avoid doubles.

## 7. Effects catalog (concrete)

- **Health bar:** thin billboard above each actor, green→amber→red by fraction,
  dark backing; hidden at full health for the local player optional.
- **Facing wedge:** a small emissive nose/triangle on the capsule rotated to
  `heading`.
- **Hit flash:** actor emissive spikes to white for ~120ms on taking damage.
- **Death:** ~0.5s dissolve (scale-down + fade + emissive flash) + particle burst,
  then the actor is removed from the pool; kill-feed entry appended.
- **Muzzle flash:** bright additive sprite at the shooter origin for ~80ms per shot.
- **Tracer:** bloomed line, source-tinted (cyan = player, magenta = scav), fades
  over `TRACER_LIFETIME`.
- **Impact spark:** small particle burst at a shot's endpoint.
- **Movement dust:** subtle low-alpha particles under moving actors.
- **Damage numbers:** rise + fade over ~0.8s; white for enemy damage, red for
  damage to the local player.
- **Camera shake:** trauma model (`shake = trauma²`, trauma decays ~1.5/s).
- **Kill feed:** corner HUD list, newest on top, entries fade after a few seconds
  ("Scav eliminated", "Player Slot N eliminated"). Killer attribution is omitted
  (derived from death transitions, not a server kill event).

## 8. Testing & verification

Per Neil's working prefs, build + run the full suite after each phase and report
verified status.

- **Go** `go test -race ./...`: scav ranged behavior is deterministic via seed —
  fires when target in range + LOS, does **not** fire when a wall blocks LOS,
  melee at point-blank; `ScavState` round-trip with `heading`; `ShotEvents`
  encode/decode round-trip; shot-log drain semantics.
- **Rust** `cargo test` + `clippy -D warnings`: only if `protocol-rs`/
  `exfil-client` touches a changed message. Expected untouched (changes are scav
  state, a new server→client message, and client-derived effects); confirm in the
  plan that the Rust input/delta codecs are unaffected.
- **Web** vitest: health-delta → damage/death event derivation; heading
  quantize/dequantize; remote-heading-from-velocity; `ShotEvents` decode; tracer
  aging. Pure-GL visuals (bloom, particles, dissolve) are verified by running the
  app, not unit-tested.
- **Visual** (3D needs a real browser, mirroring the Crypt constraint): run the
  app in a real browser, screenshot the neon scene and an active firefight,
  confirm crossfire tracers / health bars / deaths / damage numbers / kill feed,
  tune bloom + colors, and refresh README stills.

## 9. Open decision flagged for review

**Player facing accuracy.** The approved design said "heading byte in protocol for
all actors." After reading the codec, accurate *player* heading is architecturally
expensive (Input message + Rust input codec + sim-coupled delta path), while scav
heading is cheap and standalone. §3 resolves this by transmitting **scav** heading
accurately and **deriving player** heading client-side (exact for the local
player, velocity-inferred for remotes). If pixel-accurate remote-player facing is
wanted, the localized addition is: `heading u8` on `Input` (client computes from
aim) + a standalone `PlayerFacing` (0x27) broadcast + matching Rust input encode.
Default unless you say otherwise: client-derived.

## 10. Phasing (handed to writing-plans)

1. Frontend neon mood: `scene.ts` (grid, neon rims, glowing zones, vignette bg),
   `postfx.ts` (bloom + vignette + CA + FXAA), `camera.ts` shake scaffold,
   emissive recolor of existing actors. Visual-only, no protocol. → screenshot.
2. Protocol: `ScavEntry.heading`, new `ShotEvents` (0x26) across `protocol.go` +
   `protocol.ts`; hub shot-log + drain; wsapi wiring. Round-trip tests.
3. Server ranged scavs: shooting + LOS + heading + retained melee, deterministic
   Go tests.
4. Frontend combat juice on the new data: `actors.ts` (facing wedge, health bars,
   hit flash, death dissolve), `tracers.ts` (bloomed tracers + muzzle flash),
   `particles.ts` (sparks, death burst, dust).
5. `damageNumbers.ts` + kill feed (derived from health deltas / death transitions).
6. Full-app visual verification in a real browser, tuning, README stills, final
   suite run.
```
