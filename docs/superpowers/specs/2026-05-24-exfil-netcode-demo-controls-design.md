# Exfil — Live Netcode Demo Controls · Design

**Date:** 2026-05-24
**Status:** Approved design, pending spec review
**Topic:** In-game knobs (interp-buffer depth + simulated latency) and real ping
measurement, so a viewer can drag a slider and watch the netcode HUD react live.

## 1. Goal & success criteria

The netcode HUD already shows `ping`, `server tick`, `prediction error`,
`packets/s`, and `peeker's advantage`. Today three of those are inert in a local
demo: `ping` is hardcoded to `0` (its setter is never called), the interpolation
buffer is fixed at 6 ticks (`App.tsx:17`), and there is no way to introduce
latency. So the project's headline interview point — *tuning the interpolation
buffer moves the peeker's-advantage window* — is only demonstrable from the Go
CLI harness, not in the playable game.

This change makes that tradeoff **felt in the browser**. Success criteria:

- A control panel inside a match with two live sliders: **interpolation-buffer
  depth** (0–12 ticks) and **simulated latency** (0–200 ms round-trip).
- Dragging either slider updates the HUD's `peeker's advantage` in real time.
- `ping` shows a **real measured** value (input→ack round-trip), reacting to the
  simulated-latency slider.
- Dragging a slider does **not** reconnect or reset the match.
- `prediction error` visibly reacts under injected latency (a free side effect of
  delaying the snapshot stream), reinforcing the prediction/reconciliation story.

Out of scope: any server (Go), Rust/WASM, or wire-protocol change; persisting
control settings; mobile/touch controls; changing the harness.

## 2. Why no protocol/server change is needed

The client already sends sequence-numbered inputs every ~16 ms
(`Match.tsx:240`, `gc.predict()` → `conn.sendInputWithSeq()`), and every delta
snapshot already carries `ackSeq` (decoded at `protocol.ts:120`, exposed on the
TS `DeltaSnapshot` type). That is exactly the signal the Go harness uses to
measure latency (`server/internal/harness/peekers.go:49`,
`measureOneWayLatency`). Measuring ping client-side reuses this existing data, so
the entire feature lives in `web/src/`.

## 3. Components & changes (all in `web/src/`)

### 3.1 Real ping — `diagnostics.ts`
`DiagnosticsTracker` gains input/ack timing:

- `recordInputSent(seq: number, nowMs: number)` — store `seq → nowMs`.
- `recordAck(ackSeq: number, nowMs: number)` — if a send time for `ackSeq` is
  known, `rtt = nowMs − sentAt[ackSeq]`; fold into a smoothed ping via EMA
  (`ping = ping*(1−α) + rtt*α`, α ≈ 0.2); prune send times with seq ≤ ackSeq.
- `setPingMs()` is retained but the EMA path supersedes it; `pingDisplayMs()` and
  `peekersAdvantageMs(interpTicks)` are unchanged — the latter is
  `ping/2 + interpTicks·TICK_MS`, now fed a live `ping`.

**Measurement caveat (documented, not a bug):** snapshots are sent at 20 Hz
(`wsapi.go:22`), so input→ack carries a 0–50 ms quantization floor; with zero
injected latency, ping reads ~25 ms average on localhost. This mirrors the Go
harness's own methodology and is dominated by the latency slider in the demo.

### 3.2 Simulated latency — `connection.ts`
`GameConnection` gains `setSimLatency(ms: number)` storing `simLatencyMs`
(default 0). Latency is injected **symmetrically, half on each direction**, so a
slider value `S` yields round-trip ≈ `S` and one-way ≈ `S/2` (consistent with the
`ping/2` term):

- Outbound: every `ws.send(frame)` is wrapped as
  `setTimeout(() => ws.send(frame), simLatencyMs/2)`. Applies to inputs, shoots,
  pickups, hello, and snapshot-acks.
- Inbound: the `route(frame)` dispatch is wrapped as
  `setTimeout(() => route(frame), simLatencyMs/2)`.

`setTimeout` callbacks with equal delays fire FIFO, so message ordering is
preserved as long as latency isn't changed mid-flight (acceptable for a demo;
a brief ordering blip on a mid-flight change is harmless). When `simLatencyMs`
is 0, sends/dispatch run synchronously (no `setTimeout`) to avoid adding the
quantization floor's cousin — a macrotask hop — on the zero-latency path.

### 3.3 Control panel — `Settings.tsx` → `NetcodeControls.tsx`
Replace the orphaned `Settings.tsx` with `NetcodeControls`, a small overlay panel
rendered inside the match:

- Slider 1: **interpolation delay** 0–12 ticks (label shows ticks and the ms
  equivalent, `ticks·15.6 ms`).
- Slider 2: **simulated latency** 0–200 ms (label shows ms).
- Toggleable via a gear button (and the `O` key); **default visible** so it's
  discoverable in a demo. Positioned to not obscure the arena (e.g. docked
  bottom-left), styled to match the existing neon overlays.

### 3.4 Wiring & the reconnect gotcha — `Match.tsx`, `App.tsx`
`interpTicks` is currently a `Match` prop in the `useEffect` dependency array
(`Match.tsx:403`); driving the slider through it would tear down the WebSocket on
every drag. Fix with a **ref-backed knob** pattern:

- `App.tsx`: stop passing the hardcoded `interpTicks={6}`; `Match` owns its knob
  state and defaults internally.
- `Match.tsx`: hold `interpTicks` and `simLatency` in `useState` for the slider
  UI, mirror each into a `useRef` updated in the slider `onChange`. The render
  loop reads `interpTicksRef.current` (replacing the prop at lines 249, 377); the
  `simLatency` setter calls `connRef.current?.setSimLatency(...)`. The connection
  `useEffect` is keyed on `serverUrl` only — no reconnect on drag.
- Ping wiring: after `gc.predict()` (line ~240) call
  `diag.recordInputSent(seq, performance.now())`; in `onSnapshot` (line ~172)
  call `diag.recordAck(delta.ackSeq, performance.now())`.

No change needed to `Diagnostics.tsx` — it already takes `ping`/`peekers` as
props.

## 4. Data flow (after change)

```
WASD ─► gc.predict() ─► seq ─► diag.recordInputSent(seq,t)
                              └► conn.sendInputWithSeq()  ─(delay S/2)─► server
server ─(delay S/2)─► route() ─► onSnapshot(delta)
        ├► gc.apply_snapshot()            (prediction/reconciliation)
        └► diag.recordAck(delta.ackSeq,t) ─► EMA ping
render loop ──► peekersAdvantageMs = ping/2 + interpTicksRef·TICK_MS ──► HUD
slider(interp) ─► interpTicksRef ; slider(latency) ─► conn.setSimLatency()
```

## 5. Testing

Per project conventions, build and run the full suite after implementation and
report verified status.

- **New vitest units (`web`):**
  - `DiagnosticsTracker`: `recordInputSent`/`recordAck` produce expected RTT,
    EMA converges toward a steady RTT, send-time map is pruned, and an ack with
    no matching send is ignored.
  - Latency injection: with `simLatencyMs > 0`, a send is deferred and fires
    after ~`S/2` (fake timers); with `0`, it fires synchronously; equal-delay
    sends preserve order.
- **Regression:** existing `web test` (vitest) and `make test` (cargo + Go) must
  stay green — the server and sim are untouched, so `make test` is a guardrail.
- **Browser verification:** launch server + Vite, drive with Playwright, drag
  both sliders, confirm `ping` and `peeker's advantage` change live (and the
  match does not reconnect), and capture a screenshot of the HUD reacting.

## 6. Files touched

| File | Change |
|------|--------|
| `web/src/diagnostics.ts` | input/ack timing → EMA-smoothed real ping |
| `web/src/connection.ts` | `setSimLatency` + symmetric latency injection |
| `web/src/components/Settings.tsx` → `NetcodeControls.tsx` | two-slider control panel |
| `web/src/Match.tsx` | ref-backed knobs, panel render, ping wiring |
| `web/src/App.tsx` | drop hardcoded `interpTicks={6}` |
| `web/src/diagnostics.test.ts`, `web/src/connection.test.ts` | new vitest units |
