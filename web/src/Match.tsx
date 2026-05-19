// Match — the live game loop component.
//
// Mount it with a server URL and it will:
//   1. Dynamically import + init the WASM client crate.
//   2. Open a GameConnection and handshake.
//   3. Run a ~16 ms input loop that reads WASD, calls gameClient.predict(),
//      and sends the seq-aligned frame via conn.sendInputWithSeq().
//   4. Drive a requestAnimationFrame render loop that feeds GameView.
//   5. Show the Diagnostics overlay with live telemetry.

import { useEffect, useRef, useState } from "react";
import { GameConnection } from "./connection";
import { DiagnosticsTracker } from "./diagnostics";
import { GameView } from "./components/GameView";
import { Diagnostics } from "./components/Diagnostics";
import type { RenderState } from "./renderer";
import type { LootEntry } from "./protocol";

const MAX_SLOTS = 8; // must cover any server slot index
const CANVAS_SIZE = 600;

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
  });

  const [diagState, setDiagState] = useState<DiagState>({
    pingMs: 0,
    packetsPerSec: 0,
    predictionError: 0,
    peekersAdvantageMs: 0,
  });

  const [status, setStatus] = useState<"loading" | "connecting" | "playing" | "disconnected">("loading");

  // Refs hold mutable game state without causing re-renders on every tick.
  const gameClientRef = useRef<import("../../client/pkg/exfil_client.js").GameClient | null>(null);
  const connRef = useRef<GameConnection | null>(null);
  const localSlotRef = useRef<number>(-1);
  const occupiedSlotsRef = useRef<Set<number>>(new Set());
  const lootRef = useRef<LootEntry[]>([]);
  const diagTrackerRef = useRef<DiagnosticsTracker>(new DiagnosticsTracker());

  // Key tracking (WASD).
  const keysRef = useRef<Set<string>>(new Set());

  useEffect(() => {
    let inputIntervalId: ReturnType<typeof setInterval> | null = null;
    let rafId: number | null = null;
    let destroyed = false;

    // ---- key listeners ----
    const onKeyDown = (e: KeyboardEvent) => keysRef.current.add(e.code);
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
        onSnapshot(frame, delta) {
          if (destroyed || !gameClientRef.current) return;
          gameClientRef.current.apply_snapshot(frame);
          diag.recordPacket(performance.now());
          // Track which slots are currently occupied.
          for (const p of delta.changed) {
            if (p.health > 0) {
              occupiedSlotsRef.current.add(p.slot);
            }
          }
          for (const slot of delta.removed) {
            occupiedSlotsRef.current.delete(slot);
          }
        },
        onHit(_hit) {
          // Future: show hit indicator.
        },
        onLoot(items) {
          lootRef.current = items;
        },
        onInventory(_items) {
          // Future: pass to stash overlay.
        },
        onClose() {
          if (!destroyed) setStatus("disconnected");
        },
      });
      connRef.current = conn;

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
          const diag = diagTrackerRef.current;

          setRenderState({
            size: CANVAS_SIZE,
            localX: gc.local_x(),
            localY: gc.local_y(),
            remotes,
            loot: lootRef.current,
          });

          setDiagState({
            pingMs: diag.pingDisplayMs(),
            packetsPerSec: diag.packetsPerSecond(now),
            predictionError: gc.last_correction(),
            peekersAdvantageMs: diag.peekersAdvantageMs(interpTicks),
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
    <div className="screen" style={{ position: "relative" }}>
      <GameView state={renderState} />
      <Diagnostics
        pingMs={diagState.pingMs}
        tickRate={64}
        predictionErrorUnits={diagState.predictionError}
        packetsPerSec={diagState.packetsPerSec}
        peekersAdvantageMs={diagState.peekersAdvantageMs}
      />
      <button
        onClick={onExit}
        style={{ position: "absolute", top: 8, right: 8, zIndex: 10 }}
      >
        Exit
      </button>
    </div>
  );
}
