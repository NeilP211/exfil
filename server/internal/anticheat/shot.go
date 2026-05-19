package anticheat

import "github.com/NeilP211/exfil/server/internal/protocol"

// ValidShot reports whether a shot's view tick is temporally plausible: it may
// not be in the future (a client cannot rewind the world to a tick that has
// not happened). A view tick in the past is always fine — the server's ring
// buffer clamps an over-old tick to its oldest retained world, so an ancient
// view tick only costs the shooter accuracy, it cannot be abused.
func ValidShot(s protocol.Shoot, currentTick uint32) bool {
	return s.ViewTick <= currentTick
}
