// GameConnection owns the WebSocket to the authoritative server: the
// handshake, sending inputs/shoots/acks, and routing inbound messages.

import {
  decodeDeltaSnapshot,
  decodeHit,
  decodeInventoryState,
  decodeLootState,
  decodeScavState,
  decodeShotEvents,
  decodeWelcome,
  encodeHello,
  encodeInput,
  encodePickup,
  encodeShoot,
  encodeSnapshotAck,
  messageType,
  TYPE_DELTA_SNAPSHOT,
  TYPE_HIT,
  TYPE_INVENTORY_STATE,
  TYPE_LOOT_STATE,
  TYPE_SCAV_STATE,
  TYPE_SHOT_EVENTS,
  TYPE_WELCOME,
  type DeltaSnapshot,
  type Hit,
  type LootEntry,
  type ScavEntry,
  type ShotEvent,
} from "./protocol";

/** One Q16.16 whole unit. */
export const FIXED_ONE = 65536;

/** Convert a raw Q16.16 fixed-point value to floating-point world units. */
export function worldUnits(fixed: number): number {
  return fixed / FIXED_ONE;
}

export interface GameHandlers {
  onWelcome: (slot: number, tick: number) => void;
  onSnapshot: (frame: Uint8Array, delta: DeltaSnapshot) => void;
  onHit: (hit: Hit) => void;
  onLoot: (items: LootEntry[]) => void;
  onInventory: (items: number[]) => void;
  onScavs: (scavs: ScavEntry[]) => void;
  onShotEvents: (shots: ShotEvent[]) => void;
  onClose: () => void;
}

export class GameConnection {
  private ws: WebSocket;
  private seq = 0;

  constructor(url: string, private handlers: GameHandlers) {
    this.ws = new WebSocket(url);
    this.ws.binaryType = "arraybuffer";
    this.ws.onopen = () => this.ws.send(encodeHello());
    this.ws.onclose = () => this.handlers.onClose();
    this.ws.onmessage = (ev) => this.route(new Uint8Array(ev.data as ArrayBuffer));
  }

  private route(frame: Uint8Array) {
    switch (messageType(frame)) {
      case TYPE_WELCOME: {
        const w = decodeWelcome(frame);
        this.handlers.onWelcome(w.slot, w.tick);
        break;
      }
      case TYPE_DELTA_SNAPSHOT: {
        const d = decodeDeltaSnapshot(frame);
        this.handlers.onSnapshot(frame, d);
        this.ws.send(encodeSnapshotAck(d.tick)); // ack for delta baselining
        break;
      }
      case TYPE_HIT:
        this.handlers.onHit(decodeHit(frame));
        break;
      case TYPE_LOOT_STATE:
        this.handlers.onLoot(decodeLootState(frame));
        break;
      case TYPE_INVENTORY_STATE:
        this.handlers.onInventory(decodeInventoryState(frame));
        break;
      case TYPE_SCAV_STATE:
        this.handlers.onScavs(decodeScavState(frame));
        break;
      case TYPE_SHOT_EVENTS:
        this.handlers.onShotEvents(decodeShotEvents(frame));
        break;
    }
  }

  /** Send a movement input; returns the sequence number assigned. */
  sendInput(moveX: number, moveY: number): number {
    this.seq += 1;
    this.ws.send(encodeInput(this.seq, moveX, moveY));
    return this.seq;
  }

  /**
   * Send a movement input with an explicit sequence number.
   * Use this when the WASM GameClient has already assigned the seq via
   * `predict()` — the same seq must reach the server for reconciliation.
   */
  sendInputWithSeq(seq: number, moveX: number, moveY: number) {
    this.ws.send(encodeInput(seq, moveX, moveY));
  }

  /** Send a fire request aimed in direction (aimX, aimY) at view tick. */
  sendShoot(viewTick: number, aimX: number, aimY: number) {
    this.seq += 1;
    this.ws.send(encodeShoot(this.seq, viewTick, aimX, aimY));
  }

  /** Request to pick up a loot item by id. */
  sendPickup(itemId: number) {
    this.seq += 1;
    this.ws.send(encodePickup(this.seq, itemId));
  }

  close() {
    this.ws.close();
  }
}
