import * as THREE from "three";
import { ARENA_UNITS, EXTRACTION_ZONES, TRACER_LIFETIME, type RenderState } from "../renderer";
import type { GameRenderer } from "./types";

// The map walls, [minX, minY, maxX, maxY] in world units (mirrors SIMULATION.md / renderer.ts).
const WALLS: [number, number, number, number][] = [
  [20, 20, 25, 60],
  [75, 40, 80, 80],
  [35, 30, 65, 35],
  [40, 68, 60, 72],
];

const WALL_HEIGHT = 6;

// Actor (player/scav) capsule dimensions.
const ACTOR_RADIUS = 1.2;
const ACTOR_HEIGHT = 3;
const ACTOR_CENTER_Y = ACTOR_HEIGHT / 2;

// Loot crate colours keyed by itemType (mirrors the Canvas2D palette).
const LOOT_COLORS: Record<number, number> = {
  1: 0xd8b34a, // ammo
  2: 0x4ad88a, // medkit
  3: 0xd84a9c, // valuable
};

/** Renderer3D draws the planar game in tilted-isometric 3D with Three.js. */
export class Renderer3D implements GameRenderer {
  private renderer: THREE.WebGLRenderer;
  private scene = new THREE.Scene();
  private camera: THREE.PerspectiveCamera;
  private raycaster = new THREE.Raycaster();
  private ground = new THREE.Plane(new THREE.Vector3(0, 1, 0), 0);
  private size = 600;

  // Shared geometries/materials reused across pooled meshes.
  private actorGeo = new THREE.CylinderGeometry(ACTOR_RADIUS, ACTOR_RADIUS, ACTOR_HEIGHT, 12);
  private lootGeo = new THREE.BoxGeometry(1.2, 1.2, 1.2);

  // Entity mesh pools. Each frame we acquire what we need and hide leftovers.
  private localPlayer: THREE.Mesh;
  private remotePool: THREE.Mesh[] = [];
  private scavPool: THREE.Mesh[] = [];
  private lootPool: THREE.Mesh[] = [];
  private tracerPool: THREE.Line[] = [];
  private aimMarker: THREE.Mesh;

  constructor(canvas: HTMLCanvasElement) {
    this.renderer = new THREE.WebGLRenderer({ canvas, antialias: true });
    this.renderer.setClearColor(0x0c0e12);

    this.camera = new THREE.PerspectiveCamera(50, 1, 0.1, 500);

    this.scene.add(new THREE.AmbientLight(0xffffff, 0.6));
    const dir = new THREE.DirectionalLight(0xffffff, 0.9);
    dir.position.set(40, 80, 20);
    this.scene.add(dir);

    // Ground (world 0..100 in x and z; centred at 50,0,50).
    const ground = new THREE.Mesh(
      new THREE.PlaneGeometry(ARENA_UNITS, ARENA_UNITS),
      new THREE.MeshStandardMaterial({ color: 0x14171c }),
    );
    ground.rotation.x = -Math.PI / 2;
    ground.position.set(ARENA_UNITS / 2, 0, ARENA_UNITS / 2);
    this.scene.add(ground);

    // Walls (extruded boxes).
    const wallMat = new THREE.MeshStandardMaterial({ color: 0x3a4250 });
    for (const [minX, minY, maxX, maxY] of WALLS) {
      const w = maxX - minX;
      const d = maxY - minY;
      const box = new THREE.Mesh(new THREE.BoxGeometry(w, WALL_HEIGHT, d), wallMat);
      box.position.set(minX + w / 2, WALL_HEIGHT / 2, minY + d / 2);
      this.scene.add(box);
    }

    // Extraction zones (translucent green slabs on the floor). EXTRACTION_ZONES
    // entries are [minX, minY, maxX, maxY] tuples (whole units, see renderer.ts).
    const zoneMat = new THREE.MeshBasicMaterial({
      color: 0x4ad88a, transparent: true, opacity: 0.35,
    });
    for (const [minX, minY, maxX, maxY] of EXTRACTION_ZONES) {
      const w = maxX - minX;
      const d = maxY - minY;
      const slab = new THREE.Mesh(new THREE.BoxGeometry(w, 0.4, d), zoneMat);
      slab.position.set(minX + w / 2, 0.2, minY + d / 2);
      this.scene.add(slab);
    }

    // Local player — one blue capsule, always present.
    this.localPlayer = new THREE.Mesh(
      this.actorGeo,
      new THREE.MeshStandardMaterial({ color: 0x4a9ce0 }),
    );
    this.scene.add(this.localPlayer);

    // Aim marker — a thin torus laid flat on the ground; hidden until aimed.
    this.aimMarker = new THREE.Mesh(
      new THREE.TorusGeometry(1.6, 0.25, 8, 24),
      new THREE.MeshBasicMaterial({ color: 0xd8dde6 }),
    );
    this.aimMarker.rotation.x = -Math.PI / 2;
    this.aimMarker.visible = false;
    this.scene.add(this.aimMarker);
  }

  resize(size: number): void {
    this.size = size;
    this.renderer.setSize(size, size, false);
    this.camera.aspect = 1;
    this.camera.updateProjectionMatrix();
  }

  render(state: RenderState): void {
    // Tilted follow camera: high, behind (+z), looking at the player.
    const px = state.localX;
    const pz = state.localY;
    this.camera.position.set(px, 70, pz + 55);
    this.camera.lookAt(px, 0, pz);

    this.updateEntities(state);

    this.renderer.render(this.scene, this.camera);
  }

  screenToWorld(pxPixel: number, pyPixel: number): { x: number; y: number } | null {
    const ndc = new THREE.Vector2(
      (pxPixel / this.size) * 2 - 1,
      -((pyPixel / this.size) * 2 - 1),
    );
    this.raycaster.setFromCamera(ndc, this.camera);
    const hit = new THREE.Vector3();
    if (this.raycaster.ray.intersectPlane(this.ground, hit)) {
      return { x: hit.x, y: hit.z };
    }
    return null;
  }

  /** Grow `pool` to index `i` if needed (creating via `factory`) and return the
   * mesh at that index, marking it visible. */
  private acquire<T extends THREE.Object3D>(pool: T[], i: number, factory: () => T): T {
    let obj = pool[i];
    if (!obj) {
      obj = factory();
      pool[i] = obj;
      this.scene.add(obj);
    }
    obj.visible = true;
    return obj;
  }

  /** Hide every pool entry from index `from` onward (leftovers this frame). */
  private hideFrom(pool: THREE.Object3D[], from: number): void {
    for (let i = from; i < pool.length; i++) pool[i].visible = false;
  }

  private updateEntities(state: RenderState): void {
    // Local player.
    this.localPlayer.position.set(state.localX, ACTOR_CENTER_Y, state.localY);

    // Remotes — red capsules, only the live ones.
    let ri = 0;
    for (const r of state.remotes) {
      if (!r.alive) continue;
      const mesh = this.acquire(this.remotePool, ri++, () =>
        new THREE.Mesh(this.actorGeo, new THREE.MeshStandardMaterial({ color: 0xe0584a })),
      );
      mesh.position.set(r.x, ACTOR_CENTER_Y, r.y);
    }
    this.hideFrom(this.remotePool, ri);

    // Scavs — orange capsules, only the live ones.
    let si = 0;
    for (const sc of state.scavs) {
      if (!sc.alive) continue;
      const mesh = this.acquire(this.scavPool, si++, () =>
        new THREE.Mesh(this.actorGeo, new THREE.MeshStandardMaterial({ color: 0xe08a2a })),
      );
      mesh.position.set(sc.x, ACTOR_CENTER_Y, sc.y);
    }
    this.hideFrom(this.scavPool, si);

    // Loot — small crates coloured by itemType. Positions are raw Q16.16.
    let li = 0;
    for (const item of state.loot) {
      const mesh = this.acquire(this.lootPool, li++, () =>
        new THREE.Mesh(this.lootGeo, new THREE.MeshStandardMaterial({ color: 0x888888 })),
      );
      (mesh.material as THREE.MeshStandardMaterial).color.setHex(
        LOOT_COLORS[item.itemType] ?? 0x888888,
      );
      mesh.position.set(item.posX / 65536, 0.6, item.posY / 65536);
    }
    this.hideFrom(this.lootPool, li);

    // Tracers — yellow lines from shooter to target, fading by age.
    let ti = 0;
    for (const t of state.tracers) {
      const alpha = Math.max(0, 1 - t.age / TRACER_LIFETIME);
      if (alpha <= 0) continue;
      const line = this.acquire(this.tracerPool, ti++, () => {
        const geo = new THREE.BufferGeometry().setFromPoints([
          new THREE.Vector3(),
          new THREE.Vector3(),
        ]);
        const mat = new THREE.LineBasicMaterial({ color: 0xffec96, transparent: true });
        return new THREE.Line(geo, mat);
      });
      const pos = line.geometry.attributes.position as THREE.BufferAttribute;
      pos.setXYZ(0, t.fromX, 1.5, t.fromY);
      pos.setXYZ(1, t.toX, 1.5, t.toY);
      pos.needsUpdate = true;
      (line.material as THREE.LineBasicMaterial).opacity = alpha;
    }
    this.hideFrom(this.tracerPool, ti);

    // Aim marker — flat ring on the ground at the aim point.
    if (state.aim) {
      this.aimMarker.visible = true;
      this.aimMarker.position.set(state.aim.x, 0.05, state.aim.y);
    } else {
      this.aimMarker.visible = false;
    }
  }

  dispose(): void {
    this.renderer.dispose();
    this.scene.traverse((obj) => {
      if (obj instanceof THREE.Mesh || obj instanceof THREE.Line) {
        obj.geometry.dispose();
        const m = obj.material;
        if (Array.isArray(m)) m.forEach((x) => x.dispose());
        else m.dispose();
      }
    });
  }
}
