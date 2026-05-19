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
});
