import { useState } from "react";
import { Lobby } from "./components/Lobby";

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
        <div className="screen">Searching for a raid…</div>
      )}
    </div>
  );
}
