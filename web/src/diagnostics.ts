// DiagnosticsTracker keeps the live netcode telemetry shown in the overlay.

const TICK_MS = 1000 / 64;

export class DiagnosticsTracker {
  private packetTimes: number[] = [];
  private pingMs = 0;

  /** Record that a packet arrived at time `nowMs`. */
  recordPacket(nowMs: number) {
    this.packetTimes.push(nowMs);
  }

  /** Packets received within the last second up to `nowMs`. */
  packetsPerSecond(nowMs: number): number {
    this.packetTimes = this.packetTimes.filter((t) => nowMs - t <= 1000);
    return this.packetTimes.length;
  }

  /** Update the measured round-trip ping. */
  setPingMs(ping: number) {
    this.pingMs = ping;
  }

  pingDisplayMs(): number {
    return this.pingMs;
  }

  /** The estimated peeker's-advantage window for a given interpolation depth:
   * one-way ping plus the interpolation buffer delay. */
  peekersAdvantageMs(interpTicks: number): number {
    return this.pingMs / 2 + interpTicks * TICK_MS;
  }
}
