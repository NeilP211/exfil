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
