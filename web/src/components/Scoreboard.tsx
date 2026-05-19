export interface ScoreRow {
  slot: number;
  health: number;
}

/** Scoreboard shows the live health of every player in the match. */
export function Scoreboard({ rows }: { rows: ScoreRow[] }) {
  return (
    <div className="scoreboard">
      <h2>Players</h2>
      <ul>
        {rows.map((r) => (
          <li key={r.slot}>
            Slot {r.slot}: {r.health > 0 ? `${r.health} hp` : "down"}
          </li>
        ))}
      </ul>
    </div>
  );
}
