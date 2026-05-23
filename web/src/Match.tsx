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
import { Scoreboard } from "./components/Scoreboard";
import { Stash } from "./components/Stash";
import { nearestLoot } from "./gameHelpers";
import {
  EXTRACTION_ZONES, pointInZone, TRACER_LIFETIME,
  PLAYER_MAX_HEALTH, SCAV_MAX_HEALTH,
  type RenderState, type ScavView, type Tracer,
  type ActorView, type ShotView, type DamageEvent, type DeathEvent,
} from "./renderer";
import type { RendererMode } from "./render/types";
import { SHOOTER_SCAV, type LootEntry, type ScavEntry, type ShotEvent } from "./protocol";

const MAX_SLOTS = 8; // must cover any server slot index
const CANVAS_SIZE = 600;
const PICKUP_RANGE_WU = 3; // world units

interface MatchProps {
  serverUrl: string;
  interpTicks: number;
  onExit: () => void;
}

interface DiagState {
  pingMs: number;
  packetsPerSec: number;
  predictionError: number;
  peekersAdvantageMs: number;
}

export function Match({ serverUrl, interpTicks, onExit }: MatchProps) {
  const [renderState, setRenderState] = useState<RenderState>({
    size: CANVAS_SIZE,
    localX: 50,
    localY: 50,
    remotes: [],
    loot: [],
    scavs: [],
    aim: null,
    tracers: [],
    actors: [],
    shots: [],
    damageEvents: [],
    deathEvents: [],
  });

  // True while the local player stands in an extraction zone.
  const [inExtract, setInExtract] = useState(false);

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
  const tracersRef = useRef<Tracer[]>([]);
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

  // Imperative handle to the active renderer (for screen→world aim mapping).
  const gameViewRef = useRef<GameViewHandle>(null);

  // Active render backend; toggled at runtime with the V key. Defaults to the
  // tilted-isometric 3D renderer, with the Canvas2D view as a fallback.
  const [renderMode, setRenderMode] = useState<RendererMode>("3d");

  // Show a transient hit notification for 1.5 s.
  const showHit = useCallback((note: string) => {
    setHitNote(note);
    if (hitNoteTimerRef.current !== null) clearTimeout(hitNoteTimerRef.current);
    hitNoteTimerRef.current = setTimeout(() => setHitNote(null), 1500);
  }, []);

  useEffect(() => {
    let inputIntervalId: ReturnType<typeof setInterval> | null = null;
    let rafId: number | null = null;
    let destroyed = false;

    // ---- key listeners ----
    const onKeyDown = (e: KeyboardEvent) => {
      keysRef.current.add(e.code);

      // Toggle between the 2D and 3D renderers on V.
      if (e.code === "KeyV") {
        setRenderMode((m) => (m === "2d" ? "3d" : "2d"));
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
          if (!destroyed) setInventory(items);
        },
        onScavs(scavs) {
          scavsRef.current = scavs;
        },
        onShotEvents(shots: ShotEvent[]) {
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
        const keys = keysRef.current;
        let moveX = 0;
        let moveY = 0;
        if (keys.has("KeyA") || keys.has("ArrowLeft")) moveX -= 1;
        if (keys.has("KeyD") || keys.has("ArrowRight")) moveX += 1;
        if (keys.has("KeyW") || keys.has("ArrowUp")) moveY -= 1;
        if (keys.has("KeyS") || keys.has("ArrowDown")) moveY += 1;
        const seq = gc.predict(moveX, moveY);
        c.sendInputWithSeq(seq, moveX, moveY);
      }, 16);

      // 4. rAF render loop.
      const tick = () => {
        if (destroyed) return;
        const gc = gameClientRef.current;
        if (gc) {
          const renderTick = gc.latest_tick() - interpTicks;
          const localSlot = localSlotRef.current;
          const remotes: { x: number; y: number; alive: boolean }[] = [];
          for (let s = 0; s < MAX_SLOTS; s++) {
            if (s === localSlot) continue;
            if (!occupiedSlotsRef.current.has(s)) continue;
            remotes.push({
              x: gc.remote_x(s, renderTick),
              y: gc.remote_y(s, renderTick),
              alive: true,
            });
          }

          const now = performance.now();
          const diagT = diagTrackerRef.current;

          const localX = gc.local_x();
          const localY = gc.local_y();

          // Living scavs, converted from raw Q16.16 to world units.
          const scavs: ScavView[] = scavsRef.current.map((sc) => ({
            x: sc.posX / FIXED_ONE,
            y: sc.posY / FIXED_ONE,
            alive: sc.health > 0,
          }));

          // Aim point in world units, mapped from the tracked mouse pixel by
          // the active renderer (a ground raycast in 3D, the linear map in 2D).
          const aimWorld = gameViewRef.current?.screenToWorld(
            mousePxRef.current.x,
            mousePxRef.current.y,
          );
          const aim = aimWorld ?? null;

          // Age tracers and drop expired ones.
          const tracers = tracersRef.current
            .map((t) => ({ ...t, age: t.age + 1 }))
            .filter((t) => t.age < TRACER_LIFETIME);
          tracersRef.current = tracers;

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
            remotes,
            loot: lootRef.current,
            scavs,
            aim,
            tracers,
            actors,
            shots,
            damageEvents,
            deathEvents,
          });

          setDiagState({
            pingMs: diagT.pingDisplayMs(),
            packetsPerSec: diagT.packetsPerSecond(now),
            predictionError: gc.last_correction(),
            peekersAdvantageMs: diagT.peekersAdvantageMs(interpTicks),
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
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [serverUrl, interpTicks]);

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
      const gc = gameClientRef.current;
      const c = connRef.current;
      if (!gc || !c) return;

      const rect = container.getBoundingClientRect();
      // Map the click to a world-ground point via the active renderer (a ground
      // raycast in 3D, the linear pixel map in 2D). Null means the click missed
      // the ground (only possible in 3D); ignore the shot in that case.
      const world = gameViewRef.current?.screenToWorld(e.clientX - rect.left, e.clientY - rect.top);
      if (!world) return;

      const localX = gc.local_x();
      const localY = gc.local_y();

      // Encode the aim direction in Q16.16 (the server normalises it).
      const aimX = Math.round((world.x - localX) * FIXED_ONE);
      const aimY = Math.round((world.y - localY) * FIXED_ONE);
      c.sendShoot(gc.latest_tick(), aimX, aimY);

      // Visual tracer from the player toward the aim point: the 2D renderer
      // reads `tracers`; the 3D renderer's TracerPool reads the shot queue.
      tracersRef.current.push({ fromX: localX, fromY: localY, toX: world.x, toY: world.y, age: 0 });
      shotQueueRef.current.push({ fromX: localX, fromY: localY, toX: world.x, toY: world.y, kind: "player" });
    };

    container.addEventListener("mousemove", onMouseMove);
    container.addEventListener("mousedown", onMouseDown);
    return () => {
      container.removeEventListener("mousemove", onMouseMove);
      container.removeEventListener("mousedown", onMouseDown);
    };
  }, [status]);

  // Age out kill-feed entries after a few seconds.
  useEffect(() => {
    const id = setInterval(() => {
      setKillFeed((prev) => prev.filter((e) => performance.now() - e.born < 4000));
    }, 1000);
    return () => clearInterval(id);
  }, []);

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
    <div className="screen" style={{ position: "relative", display: "flex", flexDirection: "row", gap: "0", padding: 0 }}>
      {/* Canvas area */}
      <div
        ref={canvasContainerRef}
        style={{ position: "relative", flexShrink: 0, cursor: "crosshair" }}
      >
        <GameView ref={gameViewRef} state={renderState} mode={renderMode} />
        {inExtract && (
          <div
            style={{
              position: "absolute",
              top: 16,
              left: "50%",
              transform: "translateX(-50%)",
              background: "rgba(74,216,138,0.9)",
              color: "#06121f",
              padding: "4px 12px",
              borderRadius: 4,
              fontFamily: "ui-monospace, monospace",
              fontSize: "0.85rem",
              fontWeight: 600,
              pointerEvents: "none",
              whiteSpace: "nowrap",
            }}
          >
            Standing in EXTRACT — hold position
          </div>
        )}
        <Diagnostics
          pingMs={diagState.pingMs}
          tickRate={64}
          predictionErrorUnits={diagState.predictionError}
          packetsPerSec={diagState.packetsPerSec}
          peekersAdvantageMs={diagState.peekersAdvantageMs}
        />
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
        <Hud />
      </div>

      {/* Sidebar */}
      <div className="sidebar" style={{ display: "flex", flexDirection: "column" }}>
        <Scoreboard rows={scoreRows} />
        <Stash items={inventory} />
        <div style={{ padding: "0.5rem 1rem", fontSize: "0.75rem", color: "#666", marginTop: "auto" }}>
          <p style={{ margin: "0 0 2px" }}>LMB — shoot</p>
          <p style={{ margin: "0 0 2px" }}>WASD — move</p>
          <p style={{ margin: 0 }}>E / F — pickup</p>
        </div>
      </div>
    </div>
  );
}
