/** Hud shows the objective and controls so a new player knows what to do. */
export function Hud() {
  return (
    <div className="hud">
      <div className="hud-objective">Grab loot · kill scavs · reach a green EXTRACT zone to get out alive</div>
      <div className="hud-controls">WASD move · click shoot · 1–4 switch weapon · E grab loot</div>
    </div>
  );
}
