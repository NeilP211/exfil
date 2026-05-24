import { describe, expect, it } from "vitest";
import { DiagnosticsTracker } from "./diagnostics";

describe("DiagnosticsTracker", () => {
  it("computes packets-per-second from the recent window", () => {
    const d = new DiagnosticsTracker();
    d.recordPacket(0);
    d.recordPacket(200);
    d.recordPacket(500);
    d.recordPacket(900); // 4 packets within a 1s window
    expect(d.packetsPerSecond(1000)).toBe(4);
  });

  it("drops packets older than the one-second window", () => {
    const d = new DiagnosticsTracker();
    d.recordPacket(0);
    d.recordPacket(2000);
    d.recordPacket(2500);
    expect(d.packetsPerSecond(3000)).toBe(2); // the t=0 packet has aged out
  });

  it("tracks the peeker's-advantage estimate from ping and interp depth", () => {
    const d = new DiagnosticsTracker();
    d.setPingMs(100);
    // window = oneWayPing (50ms) + interpTicks * (1000/64)
    expect(d.peekersAdvantageMs(6)).toBeCloseTo(50 + 6 * (1000 / 64), 1);
  });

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
});
