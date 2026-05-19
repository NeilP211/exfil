import { useState } from "react";
import { Lobby } from "./components/Lobby";
import { Diagnostics } from "./components/Diagnostics";

/// App switches between the lobby and an active match. The match screen is
/// assembled in Task 14.7 once the diagnostics overlay exists; for now the
/// lobby drives the flow.
export function App() {
  const [stash] = useState<number[]>([]);
  const [queued, setQueued] = useState(false);
  return (
    <div className="exfil-app">
      {!queued ? (
        <Lobby stash={stash} onQueue={() => setQueued(true)} />
      ) : (
        <div className="screen" style={{ position: "relative" }}>
          <Diagnostics
            pingMs={0}
            tickRate={64}
            predictionErrorUnits={0}
            packetsPerSec={0}
            peekersAdvantageMs={0}
          />
          <p>Searching for a raid…</p>
        </div>
      )}
    </div>
  );
}
