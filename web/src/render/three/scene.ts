import * as THREE from "three";
import { ARENA_UNITS, EXTRACTION_ZONES } from "../../renderer";

// The map walls, [minX, minY, maxX, maxY] in world units (mirrors
// SIMULATION.md / the Go gamemap / sim/src/map.rs — SIM_VERSION 4): a 3x3 grid
// of rooms with doorway gaps + interior cover pillars (a maze to peek through).
const WALLS: [number, number, number, number][] = [
  [63, 0, 68, 23],
  [63, 41, 68, 91],
  [63, 109, 68, 159],
  [63, 177, 68, 200],
  [132, 0, 137, 23],
  [132, 41, 137, 91],
  [132, 109, 137, 159],
  [132, 177, 137, 200],
  [0, 63, 91, 68],
  [109, 63, 200, 68],
  [0, 132, 91, 137],
  [109, 132, 200, 137],
  [82, 82, 92, 92],
  [108, 108, 118, 118],
  [28, 28, 40, 40],
  [160, 28, 172, 40],
  [28, 160, 40, 172],
  [160, 160, 172, 172],
];

const WALL_HEIGHT = 6;

// Neon-noir palette (see the design spec).
export const COLORS = {
  background: 0x05060a,
  ground: 0x07090f,
  grid: 0x1c6f86,
  wallBody: 0x0c1422,
  wallRim: 0x2ee6ff,
  zone: 0x2bff88,
  localPlayer: 0x2ee6ff,
  enemyPlayer: 0xff3b54,
  scav: 0xff2ea0,
  tracerPlayer: 0x9ff6ff,
  tracerScav: 0xff8ad8,
  aim: 0xd8f6ff,
  lootAmmo: 0xe0c24a,
  lootMedkit: 0x4ad88a,
  lootValuable: 0xb06bff,
} as const;

/**
 * buildNeonWorld populates `scene` with the static world: a near-black floor
 * with a glowing grid, dark walls trimmed with bright emissive rims, glowing
 * extraction slabs, and lighting. Everything bright is tuned to be picked up by
 * the bloom pass.
 */
export function buildNeonWorld(scene: THREE.Scene): void {
  scene.background = new THREE.Color(COLORS.background);
  scene.fog = new THREE.FogExp2(COLORS.background, 0.009);

  scene.add(new THREE.AmbientLight(0xffffff, 0.35));
  const key = new THREE.DirectionalLight(0xbfe9ff, 0.7);
  key.position.set(40, 90, 20);
  scene.add(key);

  // Ground.
  const ground = new THREE.Mesh(
    new THREE.PlaneGeometry(ARENA_UNITS, ARENA_UNITS),
    new THREE.MeshStandardMaterial({ color: COLORS.ground, roughness: 0.95, metalness: 0.1 }),
  );
  ground.rotation.x = -Math.PI / 2;
  ground.position.set(ARENA_UNITS / 2, 0, ARENA_UNITS / 2);
  scene.add(ground);

  // Glowing grid just above the floor.
  const grid = new THREE.GridHelper(ARENA_UNITS, ARENA_UNITS / 5, COLORS.grid, COLORS.grid);
  grid.position.set(ARENA_UNITS / 2, 0.02, ARENA_UNITS / 2);
  const gridMat = grid.material as THREE.LineBasicMaterial;
  gridMat.transparent = true;
  gridMat.opacity = 0.32;
  scene.add(grid);

  // Walls: dark body + bright emissive edge rim (the rim is what blooms).
  const wallMat = new THREE.MeshStandardMaterial({
    color: COLORS.wallBody, roughness: 0.6, metalness: 0.3,
  });
  const rimMat = new THREE.LineBasicMaterial({ color: COLORS.wallRim });
  for (const [minX, minY, maxX, maxY] of WALLS) {
    const w = maxX - minX;
    const d = maxY - minY;
    const geo = new THREE.BoxGeometry(w, WALL_HEIGHT, d);
    const box = new THREE.Mesh(geo, wallMat);
    box.position.set(minX + w / 2, WALL_HEIGHT / 2, minY + d / 2);
    scene.add(box);
    const rim = new THREE.LineSegments(new THREE.EdgesGeometry(geo), rimMat);
    rim.position.copy(box.position);
    scene.add(rim);
  }

  // Extraction zones: bright translucent green slabs (basic material → blooms).
  const zoneMat = new THREE.MeshBasicMaterial({
    color: COLORS.zone, transparent: true, opacity: 0.42,
  });
  for (const [minX, minY, maxX, maxY] of EXTRACTION_ZONES) {
    const w = maxX - minX;
    const d = maxY - minY;
    const slab = new THREE.Mesh(new THREE.BoxGeometry(w, 0.4, d), zoneMat);
    slab.position.set(minX + w / 2, 0.2, minY + d / 2);
    scene.add(slab);
  }
}
