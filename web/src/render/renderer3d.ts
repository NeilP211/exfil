import * as THREE from "three";
import type { RenderState } from "../renderer";
import type { GameRenderer } from "./types";
import { FollowCamera } from "./three/camera";
import { PostFX } from "./three/postfx";
import { buildNeonWorld, COLORS } from "./three/scene";
import { ActorPool } from "./three/actors";
import { TracerPool } from "./three/tracers";
import { ParticlePool } from "./three/particles";
import { DamageNumberPool } from "./three/damageNumbers";

// Loot crate colours keyed by itemType (neon palette).
const LOOT_COLORS: Record<number, number> = {
  1: COLORS.lootAmmo,
  2: COLORS.lootMedkit,
  3: COLORS.lootValuable,
};

/** Renderer3D draws the planar game in tilted-isometric 3D with Three.js,
 * graded through a neon-noir post-processing stack. Actors, tracers, and
 * particles are owned by dedicated pools; this class wires them to the frame
 * state and the follow camera. */
export class Renderer3D implements GameRenderer {
  private renderer: THREE.WebGLRenderer;
  private scene = new THREE.Scene();
  private follow = new FollowCamera();
  private postfx: PostFX;
  private raycaster = new THREE.Raycaster();
  private ground = new THREE.Plane(new THREE.Vector3(0, 1, 0), 0);
  private width = 800;
  private height = 600;
  private lastT = performance.now();

  private actors: ActorPool;
  private tracers: TracerPool;
  private particles: ParticlePool;
  private damageNumbers: DamageNumberPool;
  private prevPos = new Map<string, { x: number; y: number }>();

  // Loot crates + aim marker stay as simple inline pools.
  private lootGeo = new THREE.BoxGeometry(1.2, 1.2, 1.2);
  private lootPool: THREE.Mesh[] = [];
  private aimMarker: THREE.Mesh;

  constructor(canvas: HTMLCanvasElement) {
    this.renderer = new THREE.WebGLRenderer({ canvas, antialias: false });
    this.renderer.setPixelRatio(Math.min(2, window.devicePixelRatio || 1));
    this.renderer.setClearColor(COLORS.background);

    buildNeonWorld(this.scene);

    this.actors = new ActorPool(this.scene);
    this.tracers = new TracerPool(this.scene);
    this.particles = new ParticlePool(this.scene);
    this.damageNumbers = new DamageNumberPool(this.scene);

    this.aimMarker = new THREE.Mesh(
      new THREE.TorusGeometry(1.6, 0.22, 8, 24),
      new THREE.MeshBasicMaterial({ color: COLORS.aim }),
    );
    this.aimMarker.rotation.x = -Math.PI / 2;
    this.aimMarker.visible = false;
    this.scene.add(this.aimMarker);

    this.postfx = new PostFX(this.renderer, this.scene, this.follow.camera, this.width, this.height);
  }

  resize(width: number, height: number): void {
    this.width = Math.max(1, width);
    this.height = Math.max(1, height);
    this.renderer.setSize(this.width, this.height, false);
    this.follow.resize(this.width / this.height);
    this.postfx.resize(this.width, this.height);
  }

  render(state: RenderState): void {
    const now = performance.now();
    const dt = Math.min(0.05, (now - this.lastT) / 1000);
    this.lastT = now;

    // Camera shake: kick on local fire and on taking damage.
    for (const s of state.shots) {
      if (s.kind === "player") this.follow.addTrauma(0.18);
    }
    for (const d of state.damageEvents) {
      if (d.targetKind === "local") this.follow.addTrauma(0.5);
    }
    this.follow.update(state.localX, state.localY, dt);

    this.actors.sync(state.actors, state.damageEvents, state.deathEvents, dt, this.follow.camera);

    for (const shot of state.shots) {
      this.tracers.spawn(shot);
      this.particles.emit("spark", shot.toX, shot.toY);
    }
    for (const d of state.deathEvents) this.particles.emit("death", d.x, d.y);
    for (const d of state.damageEvents) {
      this.damageNumbers.spawn(d.x, d.y, d.amount, d.targetKind === "local");
    }

    // Movement dust: an occasional puff under actors that are moving.
    for (const a of state.actors) {
      const prev = this.prevPos.get(a.id);
      if (prev) {
        const dx = a.x - prev.x;
        const dy = a.y - prev.y;
        if (dx * dx + dy * dy > 0.02 && Math.random() < 0.25) {
          this.particles.emit("dust", a.x, a.y);
        }
      }
      this.prevPos.set(a.id, { x: a.x, y: a.y });
    }

    this.tracers.update(dt);
    this.particles.update(dt);
    this.damageNumbers.update(dt);
    this.updateLootAndAim(state);

    this.postfx.render();
  }

  screenToWorld(pxPixel: number, pyPixel: number): { x: number; y: number } | null {
    const ndc = new THREE.Vector2(
      (pxPixel / this.width) * 2 - 1,
      -((pyPixel / this.height) * 2 - 1),
    );
    this.raycaster.setFromCamera(ndc, this.follow.camera);
    const hit = new THREE.Vector3();
    if (this.raycaster.ray.intersectPlane(this.ground, hit)) {
      return { x: hit.x, y: hit.z };
    }
    return null;
  }

  private updateLootAndAim(state: RenderState): void {
    let li = 0;
    for (const item of state.loot) {
      let mesh = this.lootPool[li];
      if (!mesh) {
        mesh = new THREE.Mesh(
          this.lootGeo,
          new THREE.MeshStandardMaterial({ emissiveIntensity: 0.7 }),
        );
        this.lootPool[li] = mesh;
        this.scene.add(mesh);
      }
      mesh.visible = true;
      const hex = LOOT_COLORS[item.itemType] ?? 0x888888;
      const mat = mesh.material as THREE.MeshStandardMaterial;
      mat.color.setHex(hex);
      mat.emissive.setHex(hex);
      mesh.position.set(item.posX / 65536, 0.6, item.posY / 65536);
      li++;
    }
    for (let i = li; i < this.lootPool.length; i++) this.lootPool[i].visible = false;

    if (state.aim) {
      this.aimMarker.visible = true;
      this.aimMarker.position.set(state.aim.x, 0.05, state.aim.y);
    } else {
      this.aimMarker.visible = false;
    }
  }

  dispose(): void {
    this.actors.dispose();
    this.tracers.dispose();
    this.particles.dispose();
    this.damageNumbers.dispose();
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
