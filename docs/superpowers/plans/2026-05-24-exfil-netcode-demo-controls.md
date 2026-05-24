# Live Netcode Demo Controls Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add two in-game sliders (interpolation-buffer depth, simulated latency) plus real client-side ping measurement so the netcode HUD's peeker's-advantage, ping, and prediction-error react live as a user drags the knobs.

**Architecture:** Pure client-side change (`web/src/`). Ping is measured by timing each input's sequence number against the `ackSeq` already present in every snapshot — the same method the Go harness uses, so no protocol/server change. Latency is injected symmetrically (half each direction) in `GameConnection`. The knobs are held in refs the render loop reads live, so dragging never re-runs the connection effect (avoids a reconnect).

**Tech Stack:** TypeScript, React 18, Vite, Vitest. No Go/Rust changes.

---

## File Structure

| File | Responsibility |
|------|----------------|
| `web/src/diagnostics.ts` | `DiagnosticsTracker`: add input/ack timing → EMA-smoothed real ping |
| `web/src/diagnostics.test.ts` | extend: ping measurement units |
| `web/src/connection.ts` | `scheduleWithLatency` helper + `GameConnection.setSimLatency` + symmetric injection |
| `web/src/connection.test.ts` | extend: latency scheduling units |
| `web/src/components/NetcodeControls.tsx` | new two-slider overlay panel (replaces orphaned `Settings.tsx`) |
| `web/src/components/Settings.tsx` | delete (orphaned, never imported) |
| `web/src/Match.tsx` | ref-backed knobs, panel render, ping wiring; drop `interpTicks` prop |
| `web/src/App.tsx` | drop hardcoded `interpTicks={6}` |

All test commands run from `web/`: `cd ~/projects/exfil/web`.

---

## Task 1: Real ping in DiagnosticsTracker

**Files:**
- Modify: `web/src/diagnostics.ts`
- Test: `web/src/diagnostics.test.ts`

- [ ] **Step 1: Write the failing tests**

Append to `web/src/diagnostics.test.ts` inside the existing `describe("DiagnosticsTracker", ...)` block:

```typescript
  it("measures ping as the RTT from input-sent to its ack", () => {
    const d = new DiagnosticsTracker();
    d.recordInputSent(5, 1000);
    d.recordAck(5, 1080); // acked 80ms later
    expect(d.pingDisplayMs()).toBeCloseTo(80, 1); // first sample sets ping directly
  });

  it("ignores an ack with no matching sent input", () => {
    const d = new DiagnosticsTracker();
    d.recordAck(42, 1000);
    expect(d.pingDisplayMs()).toBe(0); // unchanged
  });

  it("smooths ping toward a steady RTT via EMA", () => {
    const d = new DiagnosticsTracker();
    // First sample seeds at 200ms, then a run of 100ms samples pulls it down.
    d.recordInputSent(1, 0);
    d.recordAck(1, 200);
    for (let seq = 2; seq < 40; seq++) {
      d.recordInputSent(seq, seq * 1000);
      d.recordAck(seq, seq * 1000 + 100);
    }
    expect(d.pingDisplayMs()).toBeCloseTo(100, 0);
  });

  it("prunes sent timestamps at or below the acked seq", () => {
    const d = new DiagnosticsTracker();
    d.recordInputSent(1, 0);
    d.recordInputSent(2, 10);
    d.recordInputSent(3, 20);
    d.recordAck(2, 100); // acks 1 and 2
    // seq 1 was pruned: a late duplicate ack for it must not move ping.
    const before = d.pingDisplayMs();
    d.recordAck(1, 9999);
    expect(d.pingDisplayMs()).toBe(before);
  });
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `npx vitest run src/diagnostics.test.ts`
Expected: FAIL — `recordInputSent`/`recordAck` are not functions.

- [ ] **Step 3: Implement the ping methods**

Edit `web/src/diagnostics.ts`. Add fields after the existing `pingMs` field:

```typescript
  private sentTimes = new Map<number, number>();
  private hasPing = false;
  private readonly emaAlpha = 0.2;
```

Add these methods to the class (e.g. just below `recordPacket`):

```typescript
  /** Record that input `seq` was sent at `nowMs` (for ping measurement). */
  recordInputSent(seq: number, nowMs: number) {
    this.sentTimes.set(seq, nowMs);
  }

  /** Fold the server's `ackSeq` into the measured ping (EMA over RTT) and
   * prune sent timestamps the server has now acknowledged. */
  recordAck(ackSeq: number, nowMs: number) {
    const sent = this.sentTimes.get(ackSeq);
    if (sent !== undefined) {
      const rtt = nowMs - sent;
      this.pingMs = this.hasPing
        ? this.pingMs * (1 - this.emaAlpha) + rtt * this.emaAlpha
        : rtt;
      this.hasPing = true;
    }
    for (const s of this.sentTimes.keys()) {
      if (s <= ackSeq) this.sentTimes.delete(s);
    }
  }
```

Update the existing `setPingMs` to keep the `hasPing` flag consistent:

```typescript
  setPingMs(ping: number) {
    this.pingMs = ping;
    this.hasPing = true;
  }
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `npx vitest run src/diagnostics.test.ts`
Expected: PASS (all DiagnosticsTracker tests, including the pre-existing ones).

- [ ] **Step 5: Commit**

```bash
cd ~/projects/exfil
git add web/src/diagnostics.ts web/src/diagnostics.test.ts
git commit -m "Measure real ping from input->ack RTT in DiagnosticsTracker"
```

---

## Task 2: Latency scheduling in GameConnection

**Files:**
- Modify: `web/src/connection.ts`
- Test: `web/src/connection.test.ts`

- [ ] **Step 1: Write the failing tests**

Append to `web/src/connection.test.ts` (add `scheduleWithLatency` to the import from `./connection` at the top, and `beforeEach`/`afterEach`/`vi` to the vitest import):

```typescript
import { describe, expect, it, vi, beforeEach, afterEach } from "vitest";
// ...existing imports... plus:
import { scheduleWithLatency } from "./connection";

describe("scheduleWithLatency", () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());

  it("runs synchronously when the delay is zero", () => {
    let ran = false;
    scheduleWithLatency(() => { ran = true; }, 0);
    expect(ran).toBe(true); // no timer advance needed
  });

  it("defers until the delay elapses when positive", () => {
    let ran = false;
    scheduleWithLatency(() => { ran = true; }, 50);
    expect(ran).toBe(false);
    vi.advanceTimersByTime(49);
    expect(ran).toBe(false);
    vi.advanceTimersByTime(1);
    expect(ran).toBe(true);
  });

  it("preserves order for equal delays", () => {
    const order: number[] = [];
    scheduleWithLatency(() => order.push(1), 50);
    scheduleWithLatency(() => order.push(2), 50);
    vi.advanceTimersByTime(50);
    expect(order).toEqual([1, 2]);
  });
});
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `npx vitest run src/connection.test.ts`
Expected: FAIL — `scheduleWithLatency` is not exported.

- [ ] **Step 3: Add the helper and wire it into GameConnection**

In `web/src/connection.ts`, add the exported helper near the top (after the `worldUnits` helper):

```typescript
/** Run `fn` after a one-way network delay. A zero delay runs synchronously so
 * the no-latency path adds no macrotask hop. Equal delays fire FIFO, preserving
 * message order. */
export function scheduleWithLatency(fn: () => void, oneWayMs: number): void {
  if (oneWayMs <= 0) {
    fn();
    return;
  }
  setTimeout(fn, oneWayMs);
}
```

Add a field and setter to `GameConnection` (next to `private seq = 0;`):

```typescript
  private simLatencyMs = 0;

  /** Set the simulated round-trip latency in ms (injected half on each
   * direction). 0 disables injection. */
  setSimLatency(ms: number) {
    this.simLatencyMs = Math.max(0, ms);
  }

  /** Send a frame, applying the outbound half of the simulated latency. */
  private send(frame: Uint8Array) {
    scheduleWithLatency(() => this.ws.send(frame), this.simLatencyMs / 2);
  }
```

Route inbound frames through the inbound half. Change the constructor's
`onopen`/`onmessage` lines:

```typescript
    this.ws.onopen = () => this.send(encodeHello());
    this.ws.onclose = () => this.handlers.onClose();
    this.ws.onmessage = (ev) => {
      const frame = new Uint8Array(ev.data as ArrayBuffer);
      scheduleWithLatency(() => this.route(frame), this.simLatencyMs / 2);
    };
```

Replace every remaining `this.ws.send(...)` with `this.send(...)`:
- in `route`'s snapshot-ack: `this.send(encodeSnapshotAck(d.tick));`
- in `sendInput`: `this.send(encodeInput(this.seq, moveX, moveY));`
- in `sendInputWithSeq`: `this.send(encodeInput(seq, moveX, moveY));`
- in `sendShoot`: `this.send(encodeShoot(this.seq, viewTick, aimX, aimY));`
- in `sendPickup`: `this.send(encodePickup(this.seq, itemId));`

(Leave `this.ws.close()` and `this.ws.binaryType` as direct `ws` access.)

- [ ] **Step 4: Run tests to verify they pass**

Run: `npx vitest run src/connection.test.ts`
Expected: PASS (new `scheduleWithLatency` block + pre-existing helper tests).

- [ ] **Step 5: Commit**

```bash
cd ~/projects/exfil
git add web/src/connection.ts web/src/connection.test.ts
git commit -m "Inject symmetric simulated latency in GameConnection"
```

---

## Task 3: NetcodeControls panel component

**Files:**
- Create: `web/src/components/NetcodeControls.tsx`
- Delete: `web/src/components/Settings.tsx`

- [ ] **Step 1: Create the component**

Create `web/src/components/NetcodeControls.tsx`:

```tsx
/** NetcodeControls is the in-match overlay of live netcode knobs: interpolation
 * depth and simulated latency. Dragging either is reflected immediately in the
 * Diagnostics HUD (peeker's advantage, ping, prediction error). */
const TICK_MS = 1000 / 64;

export function NetcodeControls({
  interpTicks,
  onInterpChange,
  simLatencyMs,
  onLatencyChange,
  visible,
  onToggle,
}: {
  interpTicks: number;
  onInterpChange: (n: number) => void;
  simLatencyMs: number;
  onLatencyChange: (n: number) => void;
  visible: boolean;
  onToggle: () => void;
}) {
  return (
    <div
      style={{
        position: "absolute",
        bottom: 8,
        left: 8,
        zIndex: 10,
        display: "flex",
        flexDirection: "column",
        gap: 6,
        alignItems: "flex-start",
        fontFamily: "ui-monospace, monospace",
        fontSize: "0.75rem",
      }}
    >
      <button onClick={onToggle} style={{ alignSelf: "flex-start" }}>
        {visible ? "⚙ hide netcode" : "⚙ netcode"}
      </button>
      {visible && (
        <div
          style={{
            background: "rgba(8,10,16,0.78)",
            border: "1px solid rgba(46,230,255,0.4)",
            borderRadius: 4,
            padding: "8px 10px",
            color: "#cfe9ff",
            display: "flex",
            flexDirection: "column",
            gap: 8,
            minWidth: 200,
          }}
        >
          <label style={{ display: "flex", flexDirection: "column", gap: 2 }}>
            interp delay: {interpTicks} ticks ({(interpTicks * TICK_MS).toFixed(0)} ms)
            <input
              type="range"
              min={0}
              max={12}
              value={interpTicks}
              onChange={(e) => onInterpChange(Number(e.target.value))}
            />
          </label>
          <label style={{ display: "flex", flexDirection: "column", gap: 2 }}>
            simulated latency: {simLatencyMs} ms
            <input
              type="range"
              min={0}
              max={200}
              step={10}
              value={simLatencyMs}
              onChange={(e) => onLatencyChange(Number(e.target.value))}
            />
          </label>
        </div>
      )}
    </div>
  );
}
```

- [ ] **Step 2: Delete the orphaned Settings component**

Run: `git rm web/src/components/Settings.tsx`

Verify nothing imports it: `grep -rn "components/Settings" web/src` → expected: no matches.

- [ ] **Step 3: Type-check**

Run: `npx tsc -b`
Expected: no errors (the new component compiles; nothing references the deleted file).

- [ ] **Step 4: Commit**

```bash
cd ~/projects/exfil
git add web/src/components/NetcodeControls.tsx
git commit -m "Add NetcodeControls overlay; remove orphaned Settings"
```

---

## Task 4: Wire knobs and ping into Match

**Files:**
- Modify: `web/src/Match.tsx`
- Modify: `web/src/App.tsx`

- [ ] **Step 1: Drop the hardcoded interpTicks prop in App.tsx**

In `web/src/App.tsx`, change the `<Match .../>` element to pass only `serverUrl` and `onExit`:

```tsx
        <Match
          serverUrl={serverUrl}
          onExit={() => setInMatch(false)}
        />
```

- [ ] **Step 2: Update Match props and add knob state/refs**

In `web/src/Match.tsx`:

Remove `interpTicks` from `MatchProps`:

```tsx
interface MatchProps {
  serverUrl: string;
  onExit: () => void;
}
```

Change the function signature:

```tsx
export function Match({ serverUrl, onExit }: MatchProps) {
```

Add the import near the other component imports:

```tsx
import { NetcodeControls } from "./components/NetcodeControls";
```

Add state, refs, and change handlers near the other `useState` hooks (after `inventory`):

```tsx
  // Live netcode knobs. State drives the slider UI; refs are read by the render
  // loop / connection so dragging never re-runs the connection effect.
  const [interpTicks, setInterpTicks] = useState(6);
  const interpTicksRef = useRef(6);
  const [simLatencyMs, setSimLatencyMs] = useState(0);
  const [controlsVisible, setControlsVisible] = useState(true);

  const changeInterp = useCallback((n: number) => {
    interpTicksRef.current = n;
    setInterpTicks(n);
  }, []);
  const changeLatency = useCallback((n: number) => {
    connRef.current?.setSimLatency(n);
    setSimLatencyMs(n);
  }, []);
```

- [ ] **Step 3: Read knobs from the ref and wire ping recording**

In the render loop, replace the two uses of the old `interpTicks` prop:
- line ~249: `const renderTick = gc.latest_tick() - interpTicksRef.current;`
- line ~377: `peekersAdvantageMs: diagT.peekersAdvantageMs(interpTicksRef.current),`

In the input loop (`setInterval`, ~line 240), record the send time right after `predict`:

```tsx
        const seq = gc.predict(moveX, moveY);
        c.sendInputWithSeq(seq, moveX, moveY);
        diag.recordInputSent(seq, performance.now());
```

In `onSnapshot` (~line 174), record the ack right after applying the snapshot:

```tsx
          gameClientRef.current.apply_snapshot(_frame);
          diag.recordAck(delta.ackSeq, performance.now());
          diag.recordPacket(performance.now());
```

- [ ] **Step 4: Remove interpTicks from the connection effect deps**

Change the dependency array of the main `useEffect` (the one that ends ~line 403) from `[serverUrl, interpTicks]` to:

```tsx
  }, [serverUrl]);
```

- [ ] **Step 5: Render the NetcodeControls panel**

Inside the canvas-area `<div ref={canvasContainerRef} ...>`, next to `<Diagnostics .../>`, add:

```tsx
        <NetcodeControls
          interpTicks={interpTicks}
          onInterpChange={changeInterp}
          simLatencyMs={simLatencyMs}
          onLatencyChange={changeLatency}
          visible={controlsVisible}
          onToggle={() => setControlsVisible((v) => !v)}
        />
```

- [ ] **Step 6: Type-check and run the full web test suite**

Run: `cd ~/projects/exfil/web && npx tsc -b && npx vitest run`
Expected: tsc clean; all vitest suites PASS.

- [ ] **Step 7: Commit**

```bash
cd ~/projects/exfil
git add web/src/Match.tsx web/src/App.tsx
git commit -m "Wire live interp/latency knobs and real ping into Match"
```

---

## Task 5: Full build, test, and browser verification

**Files:** none (verification only)

- [ ] **Step 1: Full web build**

Run: `cd ~/projects/exfil/web && npm run build`
Expected: `npm run wasm` (rebuilds the Rust client), `tsc -b`, and `vite build` all succeed with no errors.

- [ ] **Step 2: Run the whole repo test suite**

Run: `cd ~/projects/exfil && make test`
Expected: `cargo test` and `go test ./...` both PASS — the server/sim are untouched, so this is a regression guardrail.

- [ ] **Step 3: Launch and drive in a browser**

Start the server and dev server (background), open `http://localhost:5173/`, click "Queue for raid", then with the NetcodeControls panel visible:
- Drag **simulated latency** to ~150 ms; confirm `ping` climbs toward ~150 ms and `peeker's advantage` rises accordingly within a second or two.
- Drag **interp delay** across its range; confirm `peeker's advantage` tracks `ping/2 + interp·15.6 ms` and the match does **not** reconnect (no "Connecting…" flash, scoreboard persists).

Capture a screenshot of the HUD reacting at high latency for the record.

- [ ] **Step 4: Report verified status**

Summarize: tsc/vitest result, `make test` result, and the observed live HUD behavior with the screenshot.

---

## Self-Review

**Spec coverage:**
- Real ping (spec §3.1) → Task 1. EMA + pruning + quantization caveat covered.
- Simulated latency (§3.2) → Task 2, symmetric half-each-direction, zero-path synchronous.
- Control panel (§3.3) → Task 3, two sliders + toggle, default visible.
- Reconnect gotcha + wiring (§3.4) → Task 4, ref-backed knobs, deps reduced to `[serverUrl]`, ping recording wired.
- App drops hardcoded prop (§6) → Task 4 Step 1.
- Testing (§5) → Tasks 1–2 units; Task 5 full build + `make test` + browser drive + screenshot.

**Placeholder scan:** No TBD/TODO/"handle edge cases"; every code step shows full code.

**Type consistency:** `recordInputSent(seq, nowMs)`, `recordAck(ackSeq, nowMs)`, `pingDisplayMs()`, `peekersAdvantageMs(interpTicks)`, `scheduleWithLatency(fn, oneWayMs)`, `setSimLatency(ms)`, `NetcodeControls` prop names (`interpTicks`, `onInterpChange`, `simLatencyMs`, `onLatencyChange`, `visible`, `onToggle`), and `changeInterp`/`changeLatency` handlers are used consistently across Tasks 1–4. `delta.ackSeq` matches `DeltaSnapshot` (`protocol.ts:93`).
