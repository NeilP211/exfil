const ITEM_NAMES: Record<number, string> = { 1: "Ammo", 2: "Medkit", 3: "Valuable" };

/** Stash lists the player's persistent loot held between raids. */
export function Stash({ items }: { items: number[] }) {
  return (
    <div className="stash">
      <h2>Stash</h2>
      <ul>
        {items.length === 0 && <li>empty</li>}
        {items.map((it, i) => (
          <li key={i}>{ITEM_NAMES[it] ?? "Unknown"}</li>
        ))}
      </ul>
    </div>
  );
}
