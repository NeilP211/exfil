// Module declaration for the wasm-bindgen generated WASM glue.
// The real .d.ts lives at client/pkg/exfil_client.d.ts; this shim lets the
// TypeScript compiler resolve the dynamic import without needing the pkg
// directory inside the strict project graph.

declare module "../../client/pkg/exfil_client.js" {
  export class GameClient {
    constructor(local_slot: number);
    free(): void;
    apply_snapshot(frame: Uint8Array): boolean;
    last_correction(): number;
    latest_tick(): number;
    local_x(): number;
    local_y(): number;
    pending_inputs(): number;
    predict(move_x: number, move_y: number): number;
    remote_x(slot: number, render_tick: number): number;
    remote_y(slot: number, render_tick: number): number;
  }
  export default function init(
    module_or_path?: RequestInfo | URL | Response | BufferSource | WebAssembly.Module,
  ): Promise<unknown>;
}
