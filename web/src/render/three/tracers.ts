import * as THREE from "three";
import type { ShotView } from "../../renderer";
import { COLORS } from "./scene";

const TRACER_LIFE = 0.18; // seconds
const MUZZLE_LIFE = 0.08; // seconds
const SHOT_Y = 1.5; // height tracers are drawn at

interface Slot {
  line: THREE.Line;
  mat: THREE.LineBasicMaterial;
  muzzle: THREE.Sprite;
  muzzleMat: THREE.SpriteMaterial;
  age: number;
  active: boolean;
}

/**
 * TracerPool draws short-lived bloomed tracer lines from shooter to target,
 * tinted by who fired (cyan = player, magenta = scav), each with an additive
 * muzzle-flash sprite at its origin.
 */
export class TracerPool {
  private pool: Slot[] = [];

  constructor(private scene: THREE.Scene) {}

  spawn(shot: ShotView): void {
    const color = shot.kind === "scav" ? COLORS.tracerScav : COLORS.tracerPlayer;
    let s = this.pool.find((p) => !p.active);
    if (!s) {
      s = this.make();
      this.pool.push(s);
    }
    s.active = true;
    s.age = 0;

    const pos = s.line.geometry.attributes.position as THREE.BufferAttribute;
    pos.setXYZ(0, shot.fromX, SHOT_Y, shot.fromY);
    pos.setXYZ(1, shot.toX, SHOT_Y, shot.toY);
    pos.needsUpdate = true;
    s.mat.color.setHex(color);
    s.mat.opacity = 1;
    s.line.visible = true;

    s.muzzle.position.set(shot.fromX, SHOT_Y, shot.fromY);
    s.muzzleMat.color.setHex(color);
    s.muzzleMat.opacity = 1;
    s.muzzle.scale.setScalar(2.4);
    s.muzzle.visible = true;
  }

  update(dt: number): void {
    for (const s of this.pool) {
      if (!s.active) continue;
      s.age += dt;
      const t = 1 - s.age / TRACER_LIFE;
      if (t <= 0) {
        s.active = false;
        s.line.visible = false;
        s.muzzle.visible = false;
        continue;
      }
      s.mat.opacity = t;
      const m = Math.max(0, 1 - s.age / MUZZLE_LIFE);
      s.muzzleMat.opacity = m;
      s.muzzle.visible = m > 0;
      s.muzzle.scale.setScalar(2.4 * (0.5 + 0.5 * m));
    }
  }

  private make(): Slot {
    const geo = new THREE.BufferGeometry().setFromPoints([new THREE.Vector3(), new THREE.Vector3()]);
    const mat = new THREE.LineBasicMaterial({ transparent: true });
    const line = new THREE.Line(geo, mat);
    line.visible = false;
    this.scene.add(line);

    const muzzleMat = new THREE.SpriteMaterial({
      transparent: true, blending: THREE.AdditiveBlending, depthWrite: false,
    });
    const muzzle = new THREE.Sprite(muzzleMat);
    muzzle.visible = false;
    this.scene.add(muzzle);

    return { line, mat, muzzle, muzzleMat, age: 0, active: false };
  }

  dispose(): void {
    for (const s of this.pool) {
      this.scene.remove(s.line);
      this.scene.remove(s.muzzle);
      s.line.geometry.dispose();
      s.mat.dispose();
      s.muzzleMat.dispose();
    }
    this.pool = [];
  }
}
