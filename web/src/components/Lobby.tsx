const ITEM_NAMES: Record<number, string> = { 1: "Ammo", 2: "Medkit", 3: "Valuable" };

/** Lobby is the pre-match screen: stash overview and a queue button. */
export function Lobby({ stash, onQueue }: { stash: number[]; onQueue: () => void }) {
  return (
    <div className="screen lobby">
      <h1>Exfil</h1>
      <p>Stash: {stash.length} items ({stash.map((i) => ITEM_NAMES[i] ?? "?").join(", ") || "empty"})</p>
      <button onClick={onQueue}>Queue for raid</button>
    </div>
  );
}
