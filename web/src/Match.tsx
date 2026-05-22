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
import { GameView } from "./components/GameView";
import { Hud } from "./components/Hud";
import { Diagnostics } from "./components/Diagnostics";
import { Scoreboard } from "./components/Scoreboard";
import { Stash } from "./components/Stash";
import { nearestLoot, pixelToWorld } from "./gameHelpers";
import { EXTRACTION_ZONES, pointInZone, TRACER_LIFETIME, type RenderState, type ScavView, type Tracer } from "./renderer";
import type { LootEntry, ScavEntry } from "./protocol";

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

  // Refs hold mutable game state without causing re-renders on every tick.
  const gameClientRef = useRef<import("../../client/pkg/exfil_client.js").GameClient | null>(null);
  const connRef = useRef<GameConnection | null>(null);
  const localSlotRef = useRef<number>(-1);
  const occupiedSlotsRef = useRef<Set<number>>(new Set());
  const lootRef = useRef<LootEntry[]>([]);
  const scavsRef = useRef<ScavEntry[]>([]);
  const tracersRef = useRef<Tracer[]>([]);
  const diagTrackerRef = useRef<DiagnosticsTracker>(new DiagnosticsTracker());

  // Per-slot health map; updated by onSnapshot.
  const healthMapRef = useRef<Map<number, number>>(new Map());

  // Mouse position over the canvas (canvas-relative pixels).
  const mousePxRef = useRef<{ x: number; y: number }>({ x: 0, y: 0 });

  // Key tracking (WASD + pickup).
  const keysRef = useRef<Set<string>>(new Set());

  // Canvas ref for attaching mouse listeners.
  const canvasContainerRef = useRef<HTMLDivElement>(null);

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
        onClose() {
          if (!destroyed) setStatus("disconnected");
        },
      });
      connRef.current = conn;

      // ---- mouse listeners (attached to the canvas container) ----
      const container = canvasContainerRef.current;
      if (container) {
        const onMouseMove = (e: MouseEvent) => {
          const rect = (e.currentTarget as HTMLElement).getBoundingClientRect();
          mousePxRef.current = {
            x: e.clientX - rect.left,
            y: e.clientY - rect.top,
          };
        };

        const onMouseDown = (e: MouseEvent) => {
          if (e.button !== 0) return; // left-click only
          const gc = gameClientRef.current;
          const c = connRef.current;
          if (!gc || !c) return;

          const rect = (e.currentTarget as HTMLElement).getBoundingClientRect();
          const px = e.clientX - rect.left;
          const py = e.clientY - rect.top;
          const mx = pixelToWorld(px, CANVAS_SIZE);
          const my = pixelToWorld(py, CANVAS_SIZE);

          const localX = gc.local_x();
          const localY = gc.local_y();
          const dx = mx - localX;
          const dy = my - localY;

          // Encode direction in Q16.16 (server normalises the vector).
          const aimX = Math.round(dx * FIXED_ONE);
          const aimY = Math.round(dy * FIXED_ONE);
          c.sendShoot(gc.latest_tick(), aimX, aimY);

          // Visual tracer from the player toward the aim point.
          tracersRef.current.push({
            fromX: localX,
            fromY: localY,
            toX: mx,
            toY: my,
            age: 0,
          });
        };

        container.addEventListener("mousemove", onMouseMove);
        container.addEventListener("mousedown", onMouseDown);

        // Store cleanup on the container so we can remove later.
        (container as HTMLDivElement & { _cleanup?: () => void })._cleanup = () => {
          container.removeEventListener("mousemove", onMouseMove);
          container.removeEventListener("mousedown", onMouseDown);
        };
      }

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

          // Aim point in world units from the tracked mouse pixel position.
          const aim = {
            x: pixelToWorld(mousePxRef.current.x, CANVAS_SIZE),
            y: pixelToWorld(mousePxRef.current.y, CANVAS_SIZE),
          };

          // Age tracers and drop expired ones.
          const tracers = tracersRef.current
            .map((t) => ({ ...t, age: t.age + 1 }))
            .filter((t) => t.age < TRACER_LIFETIME);
          tracersRef.current = tracers;

          // Objective banner when standing in an open extraction zone.
          setInExtract(
            EXTRACTION_ZONES.some((z) => pointInZone(localX, localY, z)),
          );

          setRenderState({
            size: CANVAS_SIZE,
            localX,
            localY,
            remotes,
            loot: lootRef.current,
            scavs,
            aim,
            tracers,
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
      const container = canvasContainerRef.current;
      if (container) {
        (container as HTMLDivElement & { _cleanup?: () => void })._cleanup?.();
      }
      if (hitNoteTimerRef.current !== null) clearTimeout(hitNoteTimerRef.current);
      connRef.current?.close();
      connRef.current = null;
      gameClientRef.current?.free();
      gameClientRef.current = null;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [serverUrl, interpTicks]);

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
        <GameView state={renderState} />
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
