// Match — the live game loop component.
//
// Mount it with a server URL and it will:
//   1. Dynamically import + init the WASM client crate.
//   2. Open a GameConnection and handshake.
//   3. Run a ~16 ms input loop that reads WASD, calls gameClient.predict(),
//      and sends the seq-aligned frame via conn.sendInputWithSeq().
//   4. Drive a requestAnimationFrame render loop that feeds GameView.
//   5. Show the Diagnostics overlay with live telemetry.
//   6. Send shoot on left-click (aim toward mouse cursor).
//   7. Send pickup on E/F (nearest loot within 3 wu).
//   8. Display live health scoreboard and local inventory sidebar.

import { useCallback, useEffect, useRef, useState } from "react";
import { GameConnection, FIXED_ONE } from "./connection";
import { DiagnosticsTracker } from "./diagnostics";
import { GameView, type GameViewHandle } from "./components/GameView";
import { Hud } from "./components/Hud";
import { Diagnostics } from "./components/Diagnostics";
import { NetcodeControls } from "./components/NetcodeControls";
import { Scoreboard } from "./components/Scoreboard";
import { Stash } from "./components/Stash";
import { nearestLoot, renderTickFor } from "./gameHelpers";
import { WEAPONS, pelletDirs } from "./weapons";
import { AudioEngine } from "./audio";
import {
  EXTRACTION_ZONES, pointInZone, clipRayToWalls,
  PLAYER_MAX_HEALTH, SCAV_MAX_HEALTH,
  type RenderState,
  type ActorView, type ShotView, type DamageEvent, type DeathEvent,
} from "./renderer";
import { SHOOTER_SCAV, type LootEntry, type ScavEntry, type ShotEvent } from "./protocol";

const MAX_SLOTS = 8; // must cover any server slot index
const CANVAS_SIZE = 600;
const PICKUP_RANGE_WU = 3; // world units

interface MatchProps {
  serverUrl: string;
  onExit: () => void;
}

interface DiagState {
  pingMs: number;
  packetsPerSec: number;
  predictionError: number;
  peekersAdvantageMs: number;
}

export function Match({ serverUrl, onExit }: MatchProps) {
  const [renderState, setRenderState] = useState<RenderState>({
    size: CANVAS_SIZE,
    localX: 50,
    localY: 50,
    loot: [],
    aim: null,
    actors: [],
    shots: [],
    damageEvents: [],
    deathEvents: [],
  });

  // True while the local player stands in an extraction zone.
  const [inExtract, setInExtract] = useState(false);
  // Server-authoritative extraction hold progress (0..1).
  const [extractProgress, setExtractProgress] = useState(0);
  // Set once the local player is eliminated; drives the death overlay + auto
  // return to the lobby.
  const [dead, setDead] = useState(false);
  const deadRef = useRef(false);

  const [diagState, setDiagState] = useState<DiagState>({
    pingMs: 0,
    packetsPerSec: 0,
    predictionError: 0,
    peekersAdvantageMs: 0,
  });

  const [status, setStatus] = useState<"loading" | "connecting" | "playing" | "disconnected">("loading");

  // Scoreboard: slot -> health (updated from snapshots).
  const [scoreRows, setScoreRows] = useState<{ slot: number; health: number }[]>([]);

  // Inventory: list of item-type ids for the local player.
  const [inventory, setInventory] = useState<number[]>([]);

  // Live netcode knobs. State drives the slider UI; refs are read by the render
  // loop / connection so dragging never re-runs the connection effect.
  const [interpTicks, setInterpTicks] = useState(6);
  const interpTicksRef = useRef(6);
  const [simLatencyMs, setSimLatencyMs] = useState(0);

  const changeInterp = useCallback((n: number) => {
    interpTicksRef.current = n;
    setInterpTicks(n);
  }, []);
  const changeLatency = useCallback((n: number) => {
    connRef.current?.setSimLatency(n);
    setSimLatencyMs(n);
  }, []);

  // Weapon loadout. State drives the HUD; refs are read by the fire path so
  // switching/firing never re-runs the connection effect.
  const [weapon, setWeapon] = useState(0);
  const weaponRef = useRef(0);
  const mouseDownRef = useRef(false);
  const lastFireRef = useRef(0);
  const selectWeapon = useCallback((id: number) => {
    weaponRef.current = id;
    setWeapon(id);
  }, []);

  // Audio: procedural SFX + ambience. Created on mount, resumed on first gesture.
  const audioRef = useRef<AudioEngine | null>(null);
  const [soundOn, setSoundOn] = useState(true);
  const scavNearRef = useRef<Set<number>>(new Set()); // scavs that have "discovered" us
  const prevInvLenRef = useRef(0); // inventory size, to detect pickups
  const extractedRef = useRef(false); // guard so the extract chime/exit fires once
  const toggleSound = useCallback(() => {
    setSoundOn((on) => {
      audioRef.current?.setMuted(on); // on → muting
      return !on;
    });
  }, []);

  // Transient hit notification: "Hit slot N" shown briefly.
  const [hitNote, setHitNote] = useState<string | null>(null);
  const hitNoteTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  // Kill feed: recent eliminations, newest last; entries fade out by age.
  const [killFeed, setKillFeed] = useState<{ key: number; text: string; born: number }[]>([]);
  const killCounterRef = useRef(0);

  // Refs hold mutable game state without causing re-renders on every tick.
  const gameClientRef = useRef<import("../../client/pkg/exfil_client.js").GameClient | null>(null);
  const connRef = useRef<GameConnection | null>(null);
  const localSlotRef = useRef<number>(-1);
  const occupiedSlotsRef = useRef<Set<number>>(new Set());
  const lootRef = useRef<LootEntry[]>([]);
  const scavsRef = useRef<ScavEntry[]>([]);
  const diagTrackerRef = useRef<DiagnosticsTracker>(new DiagnosticsTracker());

  // Combat-effect derivation state (for the 3D renderer).
  // Broadcast scav shots + the local player's own shots, drained each frame.
  const shotQueueRef = useRef<ShotView[]>([]);
  // Per-actor history for deriving damage/death events and velocity-based facing.
  const prevHealthRef = useRef<Map<string, number>>(new Map());
  const aliveKeysRef = useRef<Set<string>>(new Set());
  const prevPosRef = useRef<Map<string, { x: number; y: number }>>(new Map());
  const headingRef = useRef<Map<string, number>>(new Map());

  // Per-slot health map; updated by onSnapshot.
  const healthMapRef = useRef<Map<number, number>>(new Map());

  // Mouse position over the canvas (canvas-relative pixels).
  const mousePxRef = useRef<{ x: number; y: number }>({ x: 0, y: 0 });

  // Key tracking (WASD + pickup).
  const keysRef = useRef<Set<string>>(new Set());

  // Canvas ref for attaching mouse listeners.
  const canvasContainerRef = useRef<HTMLDivElement>(null);

  // Imperative handle to the renderer (for screen→world aim mapping).
  const gameViewRef = useRef<GameViewHandle>(null);

  // Show a transient hit notification for 1.5 s.
  const showHit = useCallback((note: string) => {
    setHitNote(note);
    if (hitNoteTimerRef.current !== null) clearTimeout(hitNoteTimerRef.current);
    hitNoteTimerRef.current = setTimeout(() => setHitNote(null), 1500);
  }, []);

  // Fire the current weapon: rate-limited by the weapon's cadence, sends an
  // authoritative shoot, and draws the pellet tracer(s) clipped at walls. Used
  // by both the click handler (semi) and the auto-fire loop (full-auto held).
  const fireWeapon = useCallback(() => {
    const gc = gameClientRef.current;
    const c = connRef.current;
    if (!gc || !c) return;
    const hp = healthMapRef.current.get(localSlotRef.current);
    if (hp !== undefined && hp <= 0) return; // downed: can't shoot
    const w = WEAPONS[weaponRef.current];
    const now = performance.now();
    if (now - lastFireRef.current < w.fireMs) return; // respect fire rate
    const world = gameViewRef.current?.screenToWorld(mousePxRef.current.x, mousePxRef.current.y);
    if (!world) return;
    const localX = gc.local_x();
    const localY = gc.local_y();
    const aimDx = world.x - localX;
    const aimDy = world.y - localY;
    if (aimDx === 0 && aimDy === 0) return;
    lastFireRef.current = now;

    c.sendShoot(
      renderTickFor(gc.latest_tick(), interpTicksRef.current), // the tick remotes were drawn at
      Math.round(aimDx * FIXED_ONE),
      Math.round(aimDy * FIXED_ONE),
      weaponRef.current,
    );

    audioRef.current?.gun(weaponRef.current);

    // Draw one tracer per pellet, clipped at the first wall it hits.
    let hitWall = false;
    for (const dir of pelletDirs(aimDx, aimDy, w)) {
      const fullX = localX + dir.dx * w.range;
      const fullY = localY + dir.dy * w.range;
      const end = clipRayToWalls(localX, localY, fullX, fullY);
      if (end.x !== fullX || end.y !== fullY) hitWall = true; // clipped ⇒ struck cover
      shotQueueRef.current.push({ fromX: localX, fromY: localY, toX: end.x, toY: end.y, kind: "player" });
    }
    if (hitWall) audioRef.current?.hitWall();
  }, []);

  useEffect(() => {
    let inputIntervalId: ReturnType<typeof setInterval> | null = null;
    let rafId: number | null = null;
    let destroyed = false;
    audioRef.current = new AudioEngine();

    // Browsers start audio suspended until a user gesture — kick it (and the
    // ambient bed) awake on the first key/mouse interaction in the match.
    const wakeAudio = () => {
      const a = audioRef.current;
      if (!a) return;
      a.resume();
      a.startAmbience();
    };

    // ---- key listeners ----
    const onKeyDown = (e: KeyboardEvent) => {
      wakeAudio();
      keysRef.current.add(e.code);

      // Weapon select on 1–4.
      if (e.code >= "Digit1" && e.code <= "Digit4") {
        selectWeapon(Number(e.code.slice(5)) - 1);
        return;
      }

      // Pickup on E or F.
      if (e.code === "KeyE" || e.code === "KeyF") {
        const gc = gameClientRef.current;
        const conn = connRef.current;
        if (!gc || !conn) return;
        const localX = gc.local_x();
        const localY = gc.local_y();
        const nearest = nearestLoot(lootRef.current, localX, localY, PICKUP_RANGE_WU);
        if (nearest !== null) {
          conn.sendPickup(nearest.id);
        }
      }
    };
    const onKeyUp = (e: KeyboardEvent) => keysRef.current.delete(e.code);
    window.addEventListener("keydown", onKeyDown);
    window.addEventListener("keyup", onKeyUp);

    // ---- async startup ----
    async function start() {
      // 1. Load and init WASM.
      const wasmModule = await import("../../client/pkg/exfil_client.js");
      await wasmModule.default();
      if (destroyed) return;

      setStatus("connecting");

      // 2. Open connection.
      const diag = diagTrackerRef.current;
      const conn = new GameConnection(serverUrl, {
        onWelcome(slot, _tick) {
          if (destroyed) return;
          localSlotRef.current = slot;
          gameClientRef.current = new wasmModule.GameClient(slot);
          occupiedSlotsRef.current = new Set([slot]);
          setStatus("playing");
        },
        onSnapshot(_frame, delta) {
          if (destroyed || !gameClientRef.current) return;
          gameClientRef.current.apply_snapshot(_frame);
          diag.recordAck(delta.ackSeq, performance.now());
          diag.recordPacket(performance.now());
          // Track which slots are currently occupied and update health.
          const hmap = healthMapRef.current;
          for (const p of delta.changed) {
            if (p.health > 0) {
              occupiedSlotsRef.current.add(p.slot);
            }
            hmap.set(p.slot, p.health);
          }
          for (const slot of delta.removed) {
            occupiedSlotsRef.current.delete(slot);
            hmap.delete(slot);
          }
          // Derive sorted scoreboard rows from the map.
          const rows = Array.from(hmap.entries())
            .map(([slot, health]) => ({ slot, health }))
            .sort((a, b) => a.slot - b.slot);
          setScoreRows(rows);
        },
        onHit(hit) {
          if (destroyed) return;
          showHit(`Hit slot ${hit.target} (${hit.damage} dmg, ${hit.targetHealth} hp left)`);
        },
        onLoot(items) {
          lootRef.current = items;
        },
        onInventory(items) {
          if (destroyed) return;
          if (items.length > prevInvLenRef.current) audioRef.current?.pickup();
          prevInvLenRef.current = items.length;
          setInventory(items);
        },
        onScavs(scavs) {
          scavsRef.current = scavs;
        },
        onExtraction(state) {
          if (destroyed) return;
          setExtractProgress(state.progress);
          if (state.done && !extractedRef.current) {
            extractedRef.current = true;
            audioRef.current?.extractComplete();
            setTimeout(() => { if (!destroyed) onExit(); }, 450); // let the chime ring
          }
        },
        onShotEvents(shots: ShotEvent[]) {
          if (shots.length > 0) audioRef.current?.scavShot();
          for (const s of shots) {
            shotQueueRef.current.push({
              fromX: s.fromX / FIXED_ONE,
              fromY: s.fromY / FIXED_ONE,
              toX: s.toX / FIXED_ONE,
              toY: s.toY / FIXED_ONE,
              kind: s.shooterKind === SHOOTER_SCAV ? "scav" : "player",
            });
          }
        },
        onClose() {
          if (!destroyed) setStatus("disconnected");
        },
      });
      connRef.current = conn;

      // Canvas mouse listeners (aim + shoot) are attached in a separate effect
      // keyed on the "playing" status — at this point in startup the canvas
      // container is not mounted yet, so its ref would be null here.

      // 3. Input loop ~16 ms.
      inputIntervalId = setInterval(() => {
        const gc = gameClientRef.current;
        const c = connRef.current;
        if (!gc || !c) return;
        // Downed players are frozen server-side; stop sending movement too.
        const hp = healthMapRef.current.get(localSlotRef.current);
        if (hp !== undefined && hp <= 0) return;
        const keys = keysRef.current;
        let moveX = 0;
        let moveY = 0;
        if (keys.has("KeyA") || keys.has("ArrowLeft")) moveX -= 1;
        if (keys.has("KeyD") || keys.has("ArrowRight")) moveX += 1;
        if (keys.has("KeyW") || keys.has("ArrowUp")) moveY -= 1;
        if (keys.has("KeyS") || keys.has("ArrowDown")) moveY += 1;
        const seq = gc.predict(moveX, moveY);
        c.sendInputWithSeq(seq, moveX, moveY);
        diag.recordInputSent(seq, performance.now());

        // Full-auto: keep firing while the mouse is held.
        if (mouseDownRef.current && WEAPONS[weaponRef.current].auto) fireWeapon();
      }, 16);

      // 4. rAF render loop.
      const tick = () => {
        if (destroyed) return;
        const gc = gameClientRef.current;
        if (gc) {
          const renderTick = renderTickFor(gc.latest_tick(), interpTicksRef.current);
          const localSlot = localSlotRef.current;

          const now = performance.now();
          const diagT = diagTrackerRef.current;

          const localX = gc.local_x();
          const localY = gc.local_y();

          // Aim point in world units, from the tracked mouse pixel via a ground
          // raycast.
          const aimWorld = gameViewRef.current?.screenToWorld(
            mousePxRef.current.x,
            mousePxRef.current.y,
          );
          const aim = aimWorld ?? null;

          // Objective banner when standing in an open extraction zone.
          setInExtract(
            EXTRACTION_ZONES.some((z) => pointInZone(localX, localY, z)),
          );

          // ---- Actor-centric view + combat-effect derivation (3D) ----
          const headingFromVelocity = (key: string, x: number, y: number): number => {
            const prev = prevPosRef.current.get(key);
            if (prev) {
              const dx = x - prev.x;
              const dy = y - prev.y;
              if (dx * dx + dy * dy > 1e-4) {
                const h = Math.atan2(dy, dx);
                headingRef.current.set(key, h);
                return h;
              }
            }
            return headingRef.current.get(key) ?? 0;
          };

          const actors: ActorView[] = [];

          const localHeading = aim
            ? Math.atan2(aim.y - localY, aim.x - localX)
            : headingRef.current.get("local") ?? 0;
          headingRef.current.set("local", localHeading);
          const localHealth = healthMapRef.current.get(localSlot) ?? PLAYER_MAX_HEALTH;
          if (localHealth <= 0 && !deadRef.current) {
            deadRef.current = true;
            setDead(true); // eliminated — trigger the death overlay
          }
          actors.push({
            id: "local", kind: "local", x: localX, y: localY, heading: localHeading,
            health: localHealth, maxHealth: PLAYER_MAX_HEALTH, alive: localHealth > 0,
          });

          for (let s = 0; s < MAX_SLOTS; s++) {
            if (s === localSlot || !occupiedSlotsRef.current.has(s)) continue;
            const key = `enemy:${s}`;
            const x = gc.remote_x(s, renderTick);
            const y = gc.remote_y(s, renderTick);
            const health = healthMapRef.current.get(s) ?? PLAYER_MAX_HEALTH;
            actors.push({
              id: key, kind: "enemy", x, y, heading: headingFromVelocity(key, x, y),
              health, maxHealth: PLAYER_MAX_HEALTH, alive: health > 0,
            });
          }

          for (const sc of scavsRef.current) {
            actors.push({
              id: `scav:${sc.id}`, kind: "scav",
              x: sc.posX / FIXED_ONE, y: sc.posY / FIXED_ONE,
              heading: (sc.heading / 256) * Math.PI * 2,
              health: sc.health, maxHealth: SCAV_MAX_HEALTH, alive: sc.health > 0,
            });
          }

          // Derive damage + death events by diffing against the previous frame.
          const damageEvents: DamageEvent[] = [];
          const deathEvents: DeathEvent[] = [];
          const seen = new Set<string>();
          for (const a of actors) {
            seen.add(a.id);
            const prevH = prevHealthRef.current.get(a.id);
            if (prevH !== undefined && a.health < prevH) {
              damageEvents.push({ id: a.id, x: a.x, y: a.y, amount: prevH - a.health, targetKind: a.kind });
            }
            if (prevH !== undefined && prevH > 0 && !a.alive) {
              deathEvents.push({ id: a.id, kind: a.kind, x: a.x, y: a.y });
            }
            prevHealthRef.current.set(a.id, a.health);
          }
          // Scavs that vanished from the list are dead (the server drops them).
          for (const key of aliveKeysRef.current) {
            if (seen.has(key) || !key.startsWith("scav:")) continue;
            const p = prevPosRef.current.get(key) ?? { x: 50, y: 50 };
            deathEvents.push({ id: key, kind: "scav", x: p.x, y: p.y });
            prevHealthRef.current.delete(key);
          }
          aliveKeysRef.current = new Set(actors.filter((a) => a.alive).map((a) => a.id));
          for (const a of actors) prevPosRef.current.set(a.id, { x: a.x, y: a.y });

          // ---- audio cues derived from this frame's combat events ----
          const audio = audioRef.current;
          if (audio) {
            if (damageEvents.some((d) => d.targetKind === "scav")) audio.hitScav();
            if (damageEvents.some((d) => d.targetKind === "local")) audio.playerHurt();
            if (deathEvents.some((d) => d.kind === "scav")) audio.scavKill();
            // A scav coming close "discovers" you: one alert per scav, with
            // hysteresis so it doesn't retrigger while it hovers at the edge.
            const near = scavNearRef.current;
            for (const sc of scavsRef.current) {
              if (sc.health <= 0) continue;
              const sx = sc.posX / FIXED_ONE;
              const sy = sc.posY / FIXED_ONE;
              const dd = (sx - localX) ** 2 + (sy - localY) ** 2;
              if (dd < 45 * 45 && !near.has(sc.id)) {
                near.add(sc.id);
                audio.scavAlert();
              } else if (dd > 55 * 55 && near.has(sc.id)) {
                near.delete(sc.id);
              }
            }
          }

          // Drain queued shots (broadcast scav shots + local player shots).
          const shots = shotQueueRef.current;
          shotQueueRef.current = [];

          // Kill feed entries for any deaths this frame.
          if (deathEvents.length > 0) {
            const adds = deathEvents.map((d) => ({
              key: killCounterRef.current++,
              text:
                d.kind === "scav" ? "Scav eliminated"
                : d.kind === "enemy" ? "Enemy down"
                : "You were eliminated",
              born: now,
            }));
            setKillFeed((prev) => [...prev, ...adds].slice(-6));
          }

          setRenderState({
            size: CANVAS_SIZE,
            localX,
            localY,
            loot: lootRef.current,
            aim,
            actors,
            shots,
            damageEvents,
            deathEvents,
          });

          setDiagState({
            pingMs: diagT.pingDisplayMs(),
            packetsPerSec: diagT.packetsPerSecond(now),
            predictionError: gc.last_correction(),
            peekersAdvantageMs: diagT.peekersAdvantageMs(interpTicksRef.current),
          });
        }
        rafId = requestAnimationFrame(tick);
      };
      rafId = requestAnimationFrame(tick);
    }

    start().catch((err) => {
      console.error("[Match] startup error:", err);
      if (!destroyed) setStatus("disconnected");
    });

    return () => {
      destroyed = true;
      window.removeEventListener("keydown", onKeyDown);
      window.removeEventListener("keyup", onKeyUp);
      if (inputIntervalId !== null) clearInterval(inputIntervalId);
      if (rafId !== null) cancelAnimationFrame(rafId);
      if (hitNoteTimerRef.current !== null) clearTimeout(hitNoteTimerRef.current);
      connRef.current?.close();
      connRef.current = null;
      gameClientRef.current?.free();
      gameClientRef.current = null;
      audioRef.current?.dispose();
      audioRef.current = null;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [serverUrl]);

  // Attach the canvas aim/shoot mouse listeners once the match is playing, so
  // the canvas container actually exists when we wire them.
  useEffect(() => {
    if (status !== "playing") return;
    const container = canvasContainerRef.current;
    if (!container) return;

    const onMouseMove = (e: MouseEvent) => {
      const rect = container.getBoundingClientRect();
      mousePxRef.current = { x: e.clientX - rect.left, y: e.clientY - rect.top };
    };

    const onMouseDown = (e: MouseEvent) => {
      if (e.button !== 0) return; // left-click only
      audioRef.current?.resume();
      audioRef.current?.startAmbience();
      const rect = container.getBoundingClientRect();
      mousePxRef.current = { x: e.clientX - rect.left, y: e.clientY - rect.top };
      mouseDownRef.current = true; // full-auto weapons keep firing in the loop
      fireWeapon();
    };
    const onMouseUp = (e: MouseEvent) => {
      if (e.button === 0) mouseDownRef.current = false;
    };

    container.addEventListener("mousemove", onMouseMove);
    container.addEventListener("mousedown", onMouseDown);
    // Listen on window so releasing off-canvas still stops full-auto fire.
    window.addEventListener("mouseup", onMouseUp);
    return () => {
      container.removeEventListener("mousemove", onMouseMove);
      container.removeEventListener("mousedown", onMouseDown);
      window.removeEventListener("mouseup", onMouseUp);
    };
  }, [status, fireWeapon]);

  // Age out kill-feed entries after a few seconds.
  useEffect(() => {
    const id = setInterval(() => {
      setKillFeed((prev) => prev.filter((e) => performance.now() - e.born < 4000));
    }, 1000);
    return () => clearInterval(id);
  }, []);

  // On death, play the death tone, show the overlay briefly, then return to lobby.
  useEffect(() => {
    if (!dead) return;
    audioRef.current?.playerDeath();
    const id = setTimeout(() => onExit(), 2800);
    return () => clearTimeout(id);
  }, [dead, onExit]);

  if (status === "loading" || status === "connecting") {
    return (
      <div className="screen" style={{ position: "relative" }}>
        <p>{status === "loading" ? "Loading game engine…" : "Connecting to server…"}</p>
        <button onClick={onExit}>Cancel</button>
      </div>
    );
  }

  if (status === "disconnected") {
    return (
      <div className="screen" style={{ position: "relative" }}>
        <p>Disconnected from server.</p>
        <button onClick={onExit}>Back to lobby</button>
      </div>
    );
  }

  return (
    <div className="screen" style={{ position: "relative", display: "flex", flexDirection: "row", gap: "0", padding: 0, height: "100vh", width: "100%" }}>
      {/* Canvas area — fills the viewport beside the sidebar */}
      <div
        ref={canvasContainerRef}
        style={{ position: "relative", flex: 1, minWidth: 0, height: "100%", cursor: "crosshair" }}
      >
        <GameView ref={gameViewRef} state={renderState} />
        {(inExtract || extractProgress > 0) && (
          <div
            style={{
              position: "absolute",
              top: 16,
              left: "50%",
              transform: "translateX(-50%)",
              background: "rgba(6,18,15,0.9)",
              color: "#9af6c0",
              padding: "6px 14px",
              borderRadius: 4,
              fontFamily: "ui-monospace, monospace",
              fontSize: "0.85rem",
              fontWeight: 600,
              pointerEvents: "none",
              whiteSpace: "nowrap",
              textAlign: "center",
              border: "1px solid rgba(74,216,138,0.6)",
            }}
          >
            {extractProgress > 0
              ? `EXTRACTING… ${Math.round(extractProgress * 100)}%`
              : "Standing in EXTRACT — hold position"}
            <div
              style={{
                marginTop: 5,
                width: 180,
                height: 6,
                background: "rgba(74,216,138,0.2)",
                borderRadius: 3,
                overflow: "hidden",
              }}
            >
              <div
                style={{
                  width: `${Math.round(extractProgress * 100)}%`,
                  height: "100%",
                  background: "#4ad88a",
                }}
              />
            </div>
          </div>
        )}
        {hitNote && (
          <div
            style={{
              position: "absolute",
              bottom: 16,
              left: "50%",
              transform: "translateX(-50%)",
              background: "rgba(200,60,60,0.85)",
              color: "#fff",
              padding: "4px 12px",
              borderRadius: 4,
              fontFamily: "ui-monospace, monospace",
              fontSize: "0.85rem",
              pointerEvents: "none",
              whiteSpace: "nowrap",
            }}
          >
            {hitNote}
          </div>
        )}
        <button
          onClick={onExit}
          style={{ position: "absolute", top: 8, right: 8, zIndex: 10 }}
        >
          Exit
        </button>
        {killFeed.length > 0 && (
          <div
            style={{
              position: "absolute",
              top: 48,
              right: 8,
              display: "flex",
              flexDirection: "column",
              gap: 4,
              alignItems: "flex-end",
              pointerEvents: "none",
            }}
          >
            {killFeed.map((e) => {
              const isLocal = e.text.startsWith("You");
              return (
                <div
                  key={e.key}
                  style={{
                    background: "rgba(8,10,16,0.72)",
                    color: isLocal ? "#ff6a6a" : "#ff6ad5",
                    border: `1px solid ${isLocal ? "rgba(255,80,80,0.5)" : "rgba(255,46,160,0.5)"}`,
                    padding: "2px 8px",
                    borderRadius: 3,
                    fontFamily: "ui-monospace, monospace",
                    fontSize: "0.78rem",
                    whiteSpace: "nowrap",
                  }}
                >
                  {e.text}
                </div>
              );
            })}
          </div>
        )}
        {/* Weapon loadout bar (1–4 to switch). */}
        <div
          style={{
            position: "absolute",
            bottom: 8,
            left: 8,
            display: "flex",
            gap: 6,
            fontFamily: "ui-monospace, monospace",
            fontSize: "0.72rem",
            pointerEvents: "none",
          }}
        >
          {WEAPONS.map((w) => {
            const active = w.id === weapon;
            return (
              <div
                key={w.id}
                style={{
                  padding: "3px 8px",
                  borderRadius: 4,
                  border: `1px solid ${active ? "#2ee6ff" : "rgba(120,140,160,0.35)"}`,
                  background: active ? "rgba(46,230,255,0.18)" : "rgba(8,10,16,0.6)",
                  color: active ? "#cfe9ff" : "#8a93a3",
                  fontWeight: active ? 700 : 400,
                }}
              >
                {w.id + 1} {w.name}
              </div>
            );
          })}
        </div>
        {dead && (
          <div
            style={{
              position: "absolute",
              inset: 0,
              display: "flex",
              flexDirection: "column",
              alignItems: "center",
              justifyContent: "center",
              gap: 8,
              background: "rgba(6,8,12,0.66)",
              fontFamily: "ui-monospace, monospace",
              pointerEvents: "none",
            }}
          >
            <div style={{ color: "#ff5a5a", fontSize: "2rem", fontWeight: 700, letterSpacing: "0.08em" }}>
              YOU WERE ELIMINATED
            </div>
            <div style={{ color: "#9aa3b2", fontSize: "0.9rem" }}>Returning to lobby…</div>
          </div>
        )}
        <Hud />
      </div>

      {/* Sidebar */}
      <div className="sidebar" style={{ display: "flex", flexDirection: "column" }}>
        <Scoreboard rows={scoreRows} localSlot={localSlotRef.current} />
        <Stash items={inventory} />
        <div className="netcode-panel">
          <h2>Netcode</h2>
          <Diagnostics
            pingMs={diagState.pingMs}
            tickRate={64}
            predictionErrorUnits={diagState.predictionError}
            packetsPerSec={diagState.packetsPerSec}
            peekersAdvantageMs={diagState.peekersAdvantageMs}
          />
          <NetcodeControls
            interpTicks={interpTicks}
            onInterpChange={changeInterp}
            simLatencyMs={simLatencyMs}
            onLatencyChange={changeLatency}
          />
          <button
            onClick={toggleSound}
            style={{ marginTop: 10, fontSize: "0.72rem", padding: "0.35rem 0.7rem" }}
          >
            {soundOn ? "🔊 Sound: On" : "🔇 Sound: Off"}
          </button>
        </div>
        <div style={{ padding: "0.5rem 1rem", fontSize: "0.75rem", color: "#666", marginTop: "auto" }}>
          <p style={{ margin: "0 0 2px" }}>LMB — shoot</p>
          <p style={{ margin: "0 0 2px" }}>WASD — move</p>
          <p style={{ margin: "0 0 2px" }}>1–4 — switch weapon</p>
          <p style={{ margin: 0 }}>E / F — pickup</p>
        </div>
      </div>
    </div>
  );
}
