export interface ScoreRow {
  slot: number;
  health: number;
}

/** Scoreboard shows the live health of every player in the match. The local
 * player is labelled "You"; others are "Player N" (the raw server slot index is
 * an internal detail and never shown). */
export function Scoreboard({ rows, localSlot }: { rows: ScoreRow[]; localSlot: number }) {
  return (
    <div className="scoreboard">
      <h2>Players</h2>
      <ul>
        {rows.map((r) => {
          const who = r.slot === localSlot ? "You" : `Player ${r.slot + 1}`;
          return (
            <li key={r.slot}>
              {who} — {r.health > 0 ? `${r.health} HP` : "down"}
            </li>
          );
        })}
      </ul>
    </div>
  );
}
