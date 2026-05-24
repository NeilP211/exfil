// DiagnosticsTracker keeps the live netcode telemetry shown in the overlay.

const TICK_MS = 1000 / 64;

export class DiagnosticsTracker {
  private packetTimes: number[] = [];
  private pingMs = 0;
  private sentTimes = new Map<number, number>();
  private hasPing = false;
  private readonly emaAlpha = 0.2;

  /** Record that a packet arrived at time `nowMs`. */
  recordPacket(nowMs: number) {
    this.packetTimes.push(nowMs);
  }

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

  /** Packets received within the last second up to `nowMs`. */
  packetsPerSecond(nowMs: number): number {
    this.packetTimes = this.packetTimes.filter((t) => nowMs - t <= 1000);
    return this.packetTimes.length;
  }

  /** Update the measured round-trip ping. */
  setPingMs(ping: number) {
    this.pingMs = ping;
    this.hasPing = true;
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
