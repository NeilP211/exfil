/** Settings exposes client-side options; the interpolation depth is the one
 * that visibly trades smoothness against the peeker's-advantage window. */
export function Settings({
  interpTicks,
  onInterpChange,
}: {
  interpTicks: number;
  onInterpChange: (n: number) => void;
}) {
  return (
    <div className="settings">
      <h2>Settings</h2>
      <label>
        Interpolation delay: {interpTicks} ticks
        <input
          type="range"
          min={0}
          max={12}
          value={interpTicks}
          onChange={(e) => onInterpChange(Number(e.target.value))}
        />
      </label>
    </div>
  );
}
