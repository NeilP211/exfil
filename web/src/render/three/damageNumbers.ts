import * as THREE from "three";

const LIFE = 0.85; // seconds
const RISE = 6; // world units risen over the lifetime
const START_Y = 3.6;

interface Slot {
  sprite: THREE.Sprite;
  mat: THREE.SpriteMaterial;
  age: number;
  x: number;
  z: number;
  active: boolean;
}

/**
 * DamageNumberPool spawns billboarded "-N" numbers that rise and fade where a
 * hit landed. White for damage dealt to enemies/scavs, red for damage taken by
 * the local player. Number textures are cached by (colour, amount).
 */
export class DamageNumberPool {
  private pool: Slot[] = [];
  private texCache = new Map<string, THREE.CanvasTexture>();

  constructor(private scene: THREE.Scene) {}

  spawn(x: number, y: number, amount: number, local: boolean): void {
    if (amount <= 0) return;
    const tex = this.texture(amount, local);
    let s = this.pool.find((p) => !p.active);
    if (!s) s = this.make();
    s.active = true;
    s.age = 0;
    s.x = x;
    s.z = y;
    s.mat.map = tex;
    s.mat.opacity = 1;
    s.mat.needsUpdate = true;
    s.sprite.position.set(x, START_Y, y);
    s.sprite.scale.set(4, 2, 1);
    s.sprite.visible = true;
  }

  update(dt: number): void {
    for (const s of this.pool) {
      if (!s.active) continue;
      s.age += dt;
      const t = s.age / LIFE;
      if (t >= 1) {
        s.active = false;
        s.sprite.visible = false;
        continue;
      }
      s.sprite.position.set(s.x, START_Y + RISE * t, s.z);
      s.mat.opacity = 1 - t;
    }
  }

  private texture(amount: number, local: boolean): THREE.CanvasTexture {
    const key = `${local ? "r" : "w"}:${amount}`;
    const cached = this.texCache.get(key);
    if (cached) return cached;

    const canvas = document.createElement("canvas");
    canvas.width = 128;
    canvas.height = 64;
    const ctx = canvas.getContext("2d")!;
    ctx.font = "bold 44px ui-monospace, monospace";
    ctx.textAlign = "center";
    ctx.textBaseline = "middle";
    ctx.lineWidth = 6;
    ctx.strokeStyle = "rgba(0,0,0,0.85)";
    ctx.fillStyle = local ? "#ff5a5a" : "#ffffff";
    const text = `-${amount}`;
    ctx.strokeText(text, 64, 34);
    ctx.fillText(text, 64, 34);

    const tex = new THREE.CanvasTexture(canvas);
    tex.colorSpace = THREE.SRGBColorSpace;
    this.texCache.set(key, tex);
    return tex;
  }

  private make(): Slot {
    const mat = new THREE.SpriteMaterial({ transparent: true, depthWrite: false, depthTest: false });
    const sprite = new THREE.Sprite(mat);
    sprite.visible = false;
    sprite.renderOrder = 999;
    this.scene.add(sprite);
    const s: Slot = { sprite, mat, age: 0, x: 0, z: 0, active: false };
    this.pool.push(s);
    return s;
  }

  dispose(): void {
    for (const s of this.pool) {
      this.scene.remove(s.sprite);
      s.mat.dispose();
    }
    this.pool = [];
    for (const tex of this.texCache.values()) tex.dispose();
    this.texCache.clear();
  }
}
