import * as THREE from "three";
import type { ActorView, ActorKind, DamageEvent, DeathEvent } from "../../renderer";
import { COLORS } from "./scene";

const ACTOR_RADIUS = 1.2;
const ACTOR_HEIGHT = 3;
const ACTOR_CENTER_Y = ACTOR_HEIGHT / 2;
const BAR_WIDTH = 3;
const BAR_HEIGHT = 0.42;
const BAR_Y = ACTOR_HEIGHT + 1.3;
const BASE_EMISSIVE = 1.1;
const FLASH_TIME = 0.12; // seconds
const DISSOLVE_TIME = 0.5; // seconds

function kindColor(kind: ActorKind): number {
  switch (kind) {
    case "local":
      return COLORS.localPlayer;
    case "enemy":
      return COLORS.enemyPlayer;
    default:
      return COLORS.scav;
  }
}

interface Entry {
  group: THREE.Group;
  mat: THREE.MeshStandardMaterial;
  nose: THREE.Mesh;
  barGroup: THREE.Group;
  barFg: THREE.Mesh;
  color: number;
  flash: number; // remaining hit-flash time
  dying: number; // remaining dissolve time (>0 ⇒ dissolving)
}

/**
 * ActorPool owns one mesh group per actor (keyed by stable id): an emissive
 * capsule, a bright facing pip, and a billboarded health bar. It applies hit
 * flashes from damage events and a scale/fade dissolve from death events,
 * culling actors once their dissolve finishes.
 */
export class ActorPool {
  private entries = new Map<string, Entry>();
  private dead = new Set<string>(); // ids known dead, so we don't re-spawn corpses
  private capsuleGeo = new THREE.CylinderGeometry(ACTOR_RADIUS, ACTOR_RADIUS, ACTOR_HEIGHT, 16);
  private noseGeo = new THREE.SphereGeometry(0.42, 10, 10);
  private barGeo = new THREE.PlaneGeometry(BAR_WIDTH, BAR_HEIGHT);

  constructor(private scene: THREE.Scene) {}

  private create(actor: ActorView): Entry {
    const color = kindColor(actor.kind);
    const group = new THREE.Group();

    const mat = new THREE.MeshStandardMaterial({
      color, emissive: color, emissiveIntensity: BASE_EMISSIVE, roughness: 0.4, metalness: 0.2,
    });
    const body = new THREE.Mesh(this.capsuleGeo, mat);
    body.position.y = ACTOR_CENTER_Y;
    group.add(body);

    const nose = new THREE.Mesh(this.noseGeo, new THREE.MeshBasicMaterial({ color: 0xffffff }));
    group.add(nose);

    const barGroup = new THREE.Group();
    const barBg = new THREE.Mesh(this.barGeo, new THREE.MeshBasicMaterial({ color: 0x10131a }));
    barBg.position.z = -0.01;
    const barFg = new THREE.Mesh(this.barGeo, new THREE.MeshBasicMaterial({ color: 0x36e06a }));
    barGroup.add(barBg, barFg);
    barGroup.position.y = BAR_Y;
    group.add(barGroup);

    this.scene.add(group);
    return { group, mat, nose, barGroup, barFg, color, flash: 0, dying: 0 };
  }

  sync(
    actors: ActorView[],
    damage: DamageEvent[],
    deaths: DeathEvent[],
    dt: number,
    camera: THREE.Camera,
  ): void {
    const incoming = new Set<string>();

    for (const a of actors) {
      incoming.add(a.id);

      // Dead but still listed (e.g. a downed player the server keeps in the
      // snapshot): dissolve it once, then keep it gone until it returns alive.
      if (!a.alive) {
        if (this.dead.has(a.id)) continue;
        const existing = this.entries.get(a.id);
        if (existing && existing.dying <= 0) existing.dying = DISSOLVE_TIME;
        this.dead.add(a.id);
        continue;
      }
      this.dead.delete(a.id);

      let e = this.entries.get(a.id);
      if (!e) {
        e = this.create(a);
        this.entries.set(a.id, e);
      }
      if (e.dying > 0) continue; // mid-dissolve; leave it be

      e.group.position.set(a.x, 0, a.y);
      e.group.scale.setScalar(1);
      e.group.visible = true;

      // Facing pip at the capsule's leading edge (world y maps to three z).
      e.nose.position.set(
        Math.cos(a.heading) * (ACTOR_RADIUS + 0.1),
        ACTOR_CENTER_Y + 0.4,
        Math.sin(a.heading) * (ACTOR_RADIUS + 0.1),
      );

      // Health bar: foreground shrinks from the right, colour by fraction.
      const frac = Math.max(0, Math.min(1, a.health / a.maxHealth));
      e.barFg.scale.x = Math.max(0.0001, frac);
      e.barFg.position.x = -(BAR_WIDTH * (1 - frac)) / 2;
      (e.barFg.material as THREE.MeshBasicMaterial).color.setHex(
        frac > 0.5 ? 0x36e06a : frac > 0.25 ? 0xffcf4a : 0xff4a4a,
      );
      e.barGroup.visible = a.alive && a.kind !== "local";
      e.barGroup.quaternion.copy(camera.quaternion);
    }

    for (const d of damage) {
      const e = this.entries.get(d.id);
      if (e) e.flash = FLASH_TIME;
    }
    for (const dn of deaths) {
      const e = this.entries.get(dn.id);
      if (e && e.dying <= 0) e.dying = DISSOLVE_TIME;
    }
    // Anything that vanished without an explicit death also dissolves out.
    for (const [id, e] of this.entries) {
      if (!incoming.has(id) && e.dying <= 0) e.dying = DISSOLVE_TIME;
    }

    for (const [id, e] of this.entries) {
      if (e.flash > 0) {
        e.flash = Math.max(0, e.flash - dt);
        e.mat.emissive.setHex(0xffffff);
        e.mat.emissiveIntensity = BASE_EMISSIVE + 2.5 * (e.flash / FLASH_TIME);
      } else if (e.dying <= 0) {
        e.mat.emissive.setHex(e.color);
        e.mat.emissiveIntensity = BASE_EMISSIVE;
      }

      if (e.dying > 0) {
        e.dying = Math.max(0, e.dying - dt);
        const t = e.dying / DISSOLVE_TIME;
        e.barGroup.visible = false;
        e.group.visible = true;
        e.group.scale.setScalar(Math.max(0.001, t));
        e.mat.transparent = true;
        e.mat.opacity = t;
        e.mat.emissive.setHex(0xffffff);
        e.mat.emissiveIntensity = BASE_EMISSIVE + 2.0 * (1 - t);
        if (e.dying <= 0) {
          this.scene.remove(e.group);
          this.disposeEntry(e);
          this.entries.delete(id);
        }
      }
    }
  }

  private disposeEntry(e: Entry): void {
    e.mat.dispose();
    (e.nose.material as THREE.Material).dispose();
    e.barGroup.traverse((o) => {
      if (o instanceof THREE.Mesh) (o.material as THREE.Material).dispose();
    });
  }

  dispose(): void {
    for (const [, e] of this.entries) {
      this.scene.remove(e.group);
      this.disposeEntry(e);
    }
    this.entries.clear();
    this.capsuleGeo.dispose();
    this.noseGeo.dispose();
    this.barGeo.dispose();
  }
}
