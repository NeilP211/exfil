import * as THREE from "three";

export type ParticleKind = "spark" | "death" | "dust";

const GRAVITY = 22; // world units / s², pulls particles back down

interface P {
  sprite: THREE.Sprite;
  mat: THREE.SpriteMaterial;
  vx: number;
  vy: number; // vertical (height)
  vz: number;
  age: number;
  life: number;
  size: number;
  active: boolean;
}

interface Spec {
  count: number;
  speed: number;
  life: number;
  size: number;
  color: number;
  up: number; // initial upward bias
}

const SPECS: Record<ParticleKind, Spec> = {
  spark: { count: 8, speed: 14, life: 0.3, size: 0.5, color: 0xfff0a0, up: 6 },
  death: { count: 18, speed: 11, life: 0.6, size: 0.8, color: 0xff5ad0, up: 9 },
  dust: { count: 2, speed: 2.5, life: 0.45, size: 0.7, color: 0x3a4a66, up: 1.5 },
};

/**
 * ParticlePool is a recycled set of additive sprites for impact sparks, death
 * bursts, and movement dust. Particles fly outward in the XZ plane with an
 * upward kick and gravity, fading and shrinking over their lifetime.
 */
export class ParticlePool {
  private pool: P[] = [];

  constructor(private scene: THREE.Scene) {}

  emit(kind: ParticleKind, x: number, y: number): void {
    const spec = SPECS[kind];
    for (let i = 0; i < spec.count; i++) {
      const p = this.acquire();
      const ang = Math.random() * Math.PI * 2;
      const spd = spec.speed * (0.4 + 0.6 * Math.random());
      p.vx = Math.cos(ang) * spd;
      p.vz = Math.sin(ang) * spd;
      p.vy = spec.up * (0.3 + Math.random());
      p.age = 0;
      p.life = spec.life * (0.7 + 0.5 * Math.random());
      p.size = spec.size;
      p.active = true;
      p.mat.color.setHex(spec.color);
      p.mat.opacity = 1;
      p.sprite.position.set(x, 1.0, y);
      p.sprite.scale.setScalar(spec.size);
      p.sprite.visible = true;
    }
  }

  update(dt: number): void {
    for (const p of this.pool) {
      if (!p.active) continue;
      p.age += dt;
      const t = 1 - p.age / p.life;
      if (t <= 0) {
        p.active = false;
        p.sprite.visible = false;
        continue;
      }
      p.vy -= GRAVITY * dt;
      p.sprite.position.x += p.vx * dt;
      p.sprite.position.y = Math.max(0.1, p.sprite.position.y + p.vy * dt);
      p.sprite.position.z += p.vz * dt;
      p.mat.opacity = t;
      p.sprite.scale.setScalar(p.size * (0.4 + 0.6 * t));
    }
  }

  private acquire(): P {
    let p = this.pool.find((q) => !q.active);
    if (p) return p;
    const mat = new THREE.SpriteMaterial({
      transparent: true, blending: THREE.AdditiveBlending, depthWrite: false,
    });
    const sprite = new THREE.Sprite(mat);
    sprite.visible = false;
    this.scene.add(sprite);
    p = { sprite, mat, vx: 0, vy: 0, vz: 0, age: 0, life: 0, size: 1, active: false };
    this.pool.push(p);
    return p;
  }

  dispose(): void {
    for (const p of this.pool) {
      this.scene.remove(p.sprite);
      p.mat.dispose();
    }
    this.pool = [];
  }
}
