import { useState } from "react";
import { Lobby } from "./components/Lobby";
import { Match } from "./Match";

/// App switches between the lobby and an active match.
export function App() {
  const [stash] = useState<number[]>([]);
  const [inMatch, setInMatch] = useState(false);
  const serverUrl = import.meta.env.VITE_EXFIL_SERVER ?? "ws://localhost:8080/ws";
  return (
    <div className="exfil-app">
      {!inMatch ? (
        <Lobby stash={stash} onQueue={() => setInMatch(true)} />
      ) : (
        <Match
          serverUrl={serverUrl}
          interpTicks={6}
          onExit={() => setInMatch(false)}
        />
      )}
    </div>
  );
}
