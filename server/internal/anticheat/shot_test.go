package anticheat

import (
	"testing"

	"github.com/NeilP211/exfil/server/internal/protocol"
)

func TestShotWithFutureViewTickIsRejected(t *testing.T) {
	// A client must not be able to rewind the world to a tick that has not
	// happened yet.
	if ValidShot(protocol.Shoot{ViewTick: 200}, 100) {
		t.Fatal("a shot whose view tick is in the future must be rejected")
	}
}

func TestShotAtCurrentTickIsValid(t *testing.T) {
	if !ValidShot(protocol.Shoot{ViewTick: 100}, 100) {
		t.Fatal("a shot at the current tick must be valid")
	}
}

func TestRecentPastShotIsValid(t *testing.T) {
	// Lag compensation legitimately rewinds into the recent past.
	if !ValidShot(protocol.Shoot{ViewTick: 70}, 100) {
		t.Fatal("a shot a few ticks in the past must be valid")
	}
}
