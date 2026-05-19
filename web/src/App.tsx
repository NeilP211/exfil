import { useState } from "react";

type Screen = "lobby" | "match";

/// App is the top-level shell; it switches between the lobby and an active
/// match. The screens themselves arrive in later tasks.
export function App() {
  const [screen] = useState<Screen>("lobby");
  return <div className="exfil-app">Exfil — {screen}</div>;
}
