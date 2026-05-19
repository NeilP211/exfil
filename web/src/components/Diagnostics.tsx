/** Diagnostics is the toggleable in-game overlay of live netcode telemetry. */
export function Diagnostics({
  pingMs,
  tickRate,
  predictionErrorUnits,
  packetsPerSec,
  peekersAdvantageMs,
}: {
  pingMs: number;
  tickRate: number;
  predictionErrorUnits: number;
  packetsPerSec: number;
  peekersAdvantageMs: number;
}) {
  return (
    <div className="diagnostics">
      <div>ping: {pingMs.toFixed(0)} ms</div>
      <div>server tick: {tickRate.toFixed(0)} Hz</div>
      <div>prediction error: {predictionErrorUnits.toFixed(2)} u</div>
      <div>packets/s: {packetsPerSec}</div>
      <div>peeker&apos;s advantage: {peekersAdvantageMs.toFixed(0)} ms</div>
    </div>
  );
}
