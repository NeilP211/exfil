import * as THREE from "three";
import { TRACER_LIFETIME, type RenderState } from "../renderer";
import type { GameRenderer } from "./types";
import { FollowCamera } from "./three/camera";
import { PostFX } from "./three/postfx";
import { buildNeonWorld, COLORS } from "./three/scene";

// Actor (player/scav) capsule dimensions.
const ACTOR_RADIUS = 1.2;
const ACTOR_HEIGHT = 3;
const ACTOR_CENTER_Y = ACTOR_HEIGHT / 2;

// Loot crate colours keyed by itemType (neon palette).
const LOOT_COLORS: Record<number, number> = {
  1: COLORS.lootAmmo,
  2: COLORS.lootMedkit,
  3: COLORS.lootValuable,
};

/** Renderer3D draws the planar game in tilted-isometric 3D with Three.js,
 * graded through a neon-noir post-processing stack. */
export class Renderer3D implements GameRenderer {
  private renderer: THREE.WebGLRenderer;
  private scene = new THREE.Scene();
  private follow = new FollowCamera();
  private postfx: PostFX;
  private raycaster = new THREE.Raycaster();
  private ground = new THREE.Plane(new THREE.Vector3(0, 1, 0), 0);
  private size = 600;
  private lastT = performance.now();

  // Shared geometries reused across pooled meshes.
  private actorGeo = new THREE.CylinderGeometry(ACTOR_RADIUS, ACTOR_RADIUS, ACTOR_HEIGHT, 16);
  private lootGeo = new THREE.BoxGeometry(1.2, 1.2, 1.2);

  // Entity mesh pools. Each frame we acquire what we need and hide leftovers.
  private localPlayer: THREE.Mesh;
  private remotePool: THREE.Mesh[] = [];
  private scavPool: THREE.Mesh[] = [];
  private lootPool: THREE.Mesh[] = [];
  private tracerPool: THREE.Line[] = [];
  private aimMarker: THREE.Mesh;

  constructor(canvas: HTMLCanvasElement) {
    this.renderer = new THREE.WebGLRenderer({ canvas, antialias: false });
    this.renderer.setClearColor(COLORS.background);

    buildNeonWorld(this.scene);

    // Local player — emissive cyan capsule, always present.
    this.localPlayer = new THREE.Mesh(this.actorGeo, this.actorMaterial(COLORS.localPlayer));
    this.scene.add(this.localPlayer);

    // Aim marker — a bright thin torus laid flat on the ground; hidden until aimed.
    this.aimMarker = new THREE.Mesh(
      new THREE.TorusGeometry(1.6, 0.22, 8, 24),
      new THREE.MeshBasicMaterial({ color: COLORS.aim }),
    );
    this.aimMarker.rotation.x = -Math.PI / 2;
    this.aimMarker.visible = false;
    this.scene.add(this.aimMarker);

    this.postfx = new PostFX(this.renderer, this.scene, this.follow.camera, this.size);
  }

  /** An emissive standard material in the given hue (bright enough to bloom). */
  private actorMaterial(hex: number): THREE.MeshStandardMaterial {
    return new THREE.MeshStandardMaterial({
      color: hex,
      emissive: hex,
      emissiveIntensity: 1.1,
      roughness: 0.4,
      metalness: 0.2,
    });
  }

  resize(size: number): void {
    this.size = size;
    this.renderer.setSize(size, size, false);
    this.follow.resize(1);
    this.postfx.resize(size);
  }

  render(state: RenderState): void {
    const now = performance.now();
    const dt = Math.min(0.05, (now - this.lastT) / 1000);
    this.lastT = now;

    this.follow.update(state.localX, state.localY, dt);
    this.updateEntities(state);
    this.postfx.render();
  }

  screenToWorld(pxPixel: number, pyPixel: number): { x: number; y: number } | null {
    const ndc = new THREE.Vector2(
      (pxPixel / this.size) * 2 - 1,
      -((pyPixel / this.size) * 2 - 1),
    );
    this.raycaster.setFromCamera(ndc, this.follow.camera);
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
        new THREE.Mesh(this.actorGeo, this.actorMaterial(COLORS.enemyPlayer)),
      );
      mesh.position.set(r.x, ACTOR_CENTER_Y, r.y);
    }
    this.hideFrom(this.remotePool, ri);

    // Scavs — magenta capsules, only the live ones.
    let si = 0;
    for (const sc of state.scavs) {
      if (!sc.alive) continue;
      const mesh = this.acquire(this.scavPool, si++, () =>
        new THREE.Mesh(this.actorGeo, this.actorMaterial(COLORS.scav)),
      );
      mesh.position.set(sc.x, ACTOR_CENTER_Y, sc.y);
    }
    this.hideFrom(this.scavPool, si);

    // Loot — small emissive crates coloured by itemType. Positions are raw Q16.16.
    let li = 0;
    for (const item of state.loot) {
      const mesh = this.acquire(this.lootPool, li++, () =>
        new THREE.Mesh(this.lootGeo, new THREE.MeshStandardMaterial({ emissiveIntensity: 0.7 })),
      );
      const hex = LOOT_COLORS[item.itemType] ?? 0x888888;
      const mat = mesh.material as THREE.MeshStandardMaterial;
      mat.color.setHex(hex);
      mat.emissive.setHex(hex);
      mesh.position.set(item.posX / 65536, 0.6, item.posY / 65536);
    }
    this.hideFrom(this.lootPool, li);

    // Tracers — bright lines from shooter to target, fading by age.
    let ti = 0;
    for (const t of state.tracers) {
      const alpha = Math.max(0, 1 - t.age / TRACER_LIFETIME);
      if (alpha <= 0) continue;
      const line = this.acquire(this.tracerPool, ti++, () => {
        const geo = new THREE.BufferGeometry().setFromPoints([
          new THREE.Vector3(),
          new THREE.Vector3(),
        ]);
        const mat = new THREE.LineBasicMaterial({ color: COLORS.tracerPlayer, transparent: true });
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
    this.postfx.dispose();
    this.renderer.dispose();
    this.scene.traverse((obj) => {
      if (obj instanceof THREE.Mesh || obj instanceof THREE.Line || obj instanceof THREE.LineSegments) {
        obj.geometry.dispose();
        const m = obj.material;
        if (Array.isArray(m)) m.forEach((x) => x.dispose());
        else m.dispose();
      }
    });
  }
}
