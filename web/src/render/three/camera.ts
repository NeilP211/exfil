import * as THREE from "three";

/**
 * FollowCamera is the tilted-isometric follow camera with trauma-based shake.
 *
 * The base framing matches the original Renderer3D: high above and behind
 * (+z) the player, looking down at them. On top of that we add a decaying
 * "trauma" value (0..1); the actual shake scales as trauma² (Squirrel Eiserloh's
 * model) so small traumas barely move but a fresh hit jolts hard.
 */
export class FollowCamera {
  readonly camera: THREE.PerspectiveCamera;
  private trauma = 0;

  // Base framing offsets, in world units.
  private static readonly HEIGHT = 70;
  private static readonly BACK = 55;
  // Shake limits at full trauma.
  private static readonly MAX_OFFSET = 3.5; // positional jitter, world units
  private static readonly MAX_ROLL = 0.045; // camera roll, radians
  private static readonly DECAY = 1.6; // trauma units per second

  constructor() {
    this.camera = new THREE.PerspectiveCamera(50, 1, 0.1, 500);
  }

  resize(aspect = 1): void {
    this.camera.aspect = aspect;
    this.camera.updateProjectionMatrix();
  }

  /** Add shake energy (0..1). Clamped so it never exceeds full trauma. */
  addTrauma(amount: number): void {
    this.trauma = Math.min(1, this.trauma + amount);
  }

  /** Reposition the camera to follow (x, y) in world units and apply shake. */
  update(x: number, y: number, dt: number): void {
    let px = x;
    let py = FollowCamera.HEIGHT;
    let pz = y + FollowCamera.BACK;

    const shake = this.trauma * this.trauma;
    if (shake > 0) {
      const o = FollowCamera.MAX_OFFSET * shake;
      px += (Math.random() * 2 - 1) * o;
      py += (Math.random() * 2 - 1) * o;
      pz += (Math.random() * 2 - 1) * o;
    }

    this.camera.position.set(px, py, pz);
    this.camera.lookAt(x, 0, y);

    if (shake > 0) {
      // Roll is applied after lookAt (which sets orientation from scratch).
      this.camera.rotateZ((Math.random() * 2 - 1) * FollowCamera.MAX_ROLL * shake);
      this.trauma = Math.max(0, this.trauma - FollowCamera.DECAY * dt);
    }
  }
}
