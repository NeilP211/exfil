// Client-side weapon loadout. Damage and range are enforced authoritatively by
// the server (server/internal/weapon); this table mirrors range + spread so the
// tracer fan matches, and adds the client-only feel (fire cadence, full-auto).

export interface WeaponMeta {
  id: number;
  name: string;
  /** Minimum ms between shots. */
  fireMs: number;
  /** True ⇒ holding fire keeps shooting; false ⇒ one shot per click. */
  auto: boolean;
  /** Pellets per shot (>1 ⇒ a spread). */
  pellets: number;
  /** Half-angle of the pellet fan, in degrees. */
  spreadDeg: number;
  /** Tracer length in world units (mirrors server range). */
  range: number;
}

// Order matches the server's weapon ids and the 1–4 selection keys.
export const WEAPONS: WeaponMeta[] = [
  { id: 0, name: "Pistol", fireMs: 280, auto: false, pellets: 1, spreadDeg: 0, range: 55 },
  { id: 1, name: "Auto Rifle", fireMs: 95, auto: true, pellets: 1, spreadDeg: 0, range: 70 },
  { id: 2, name: "Sniper", fireMs: 1100, auto: false, pellets: 1, spreadDeg: 0, range: 150 },
  { id: 3, name: "Shotgun", fireMs: 750, auto: false, pellets: 7, spreadDeg: 9, range: 34 },
];

/** Unit pellet directions for a shot aimed along (aimDx, aimDy), matching the
 * server's fan so the drawn tracers line up with the authoritative pellets. */
export function pelletDirs(aimDx: number, aimDy: number, w: WeaponMeta): { dx: number; dy: number }[] {
  const base = Math.atan2(aimDy, aimDx);
  const out: { dx: number; dy: number }[] = [];
  for (let i = 0; i < w.pellets; i++) {
    let off = 0;
    if (w.pellets > 1) {
      off = (-w.spreadDeg + (2 * w.spreadDeg * i) / (w.pellets - 1)) * (Math.PI / 180);
    }
    const a = base + off;
    out.push({ dx: Math.cos(a), dy: Math.sin(a) });
  }
  return out;
}
