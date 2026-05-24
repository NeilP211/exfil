/** NetcodeControls is the sidebar panel of live netcode knobs: interpolation
 * depth and simulated latency. Dragging either is reflected immediately in the
 * Diagnostics readout (peeker's advantage, ping, prediction error). */
const TICK_MS = 1000 / 64;

export function NetcodeControls({
  interpTicks,
  onInterpChange,
  simLatencyMs,
  onLatencyChange,
}: {
  interpTicks: number;
  onInterpChange: (n: number) => void;
  simLatencyMs: number;
  onLatencyChange: (n: number) => void;
}) {
  return (
    <div
      style={{
        display: "flex",
        flexDirection: "column",
        gap: 8,
        fontFamily: "ui-monospace, monospace",
        fontSize: "0.72rem",
        color: "#cfe9ff",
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
          style={{ width: "100%" }}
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
          style={{ width: "100%" }}
        />
      </label>
    </div>
  );
}
