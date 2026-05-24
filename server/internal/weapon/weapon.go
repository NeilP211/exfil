// Package weapon holds the authoritative per-weapon stats and shot geometry.
// Weapons are server-validated (damage, range, pellet spread); the client only
// chooses which weapon fired and how fast it may fire.
package weapon

import (
	"math"

	"github.com/NeilP211/exfil/server/internal/fixedp"
)

// Weapon ids, matching the client's loadout order (keys 1–4).
const (
	Pistol  uint8 = 0
	Rifle   uint8 = 1
	Sniper  uint8 = 2
	Shotgun uint8 = 3
)

// Stat is one weapon's authoritative shot parameters.
type Stat struct {
	Damage    int32   // health removed per pellet that hits
	Range     int32   // whole units a shot travels
	Pellets   int     // rays fired per shot (>1 ⇒ a spread)
	SpreadDeg float64 // half-angle of the pellet fan, in degrees
}

// Stats returns the parameters for a weapon id (unknown ⇒ pistol).
func Stats(w uint8) Stat {
	switch w {
	case Rifle:
		return Stat{Damage: 14, Range: 70, Pellets: 1, SpreadDeg: 0}
	case Sniper:
		return Stat{Damage: 90, Range: 150, Pellets: 1, SpreadDeg: 0}
	case Shotgun:
		return Stat{Damage: 12, Range: 34, Pellets: 7, SpreadDeg: 9}
	default:
		return Stat{Damage: 25, Range: 55, Pellets: 1, SpreadDeg: 0}
	}
}

// PelletDirs returns the unit direction vector (Q16.16) of each pellet for a
// shot aimed along (aimX, aimY). A single-pellet weapon returns just the aim
// direction; a shotgun fans its pellets evenly across [-SpreadDeg, +SpreadDeg].
func PelletDirs(aimX, aimY fixedp.Fixed, w uint8) [][2]fixedp.Fixed {
	st := Stats(w)
	base := math.Atan2(float64(int32(aimY)), float64(int32(aimX)))
	dirs := make([][2]fixedp.Fixed, 0, st.Pellets)
	for i := 0; i < st.Pellets; i++ {
		off := 0.0
		if st.Pellets > 1 {
			off = (-st.SpreadDeg + 2*st.SpreadDeg*float64(i)/float64(st.Pellets-1)) * math.Pi / 180
		}
		a := base + off
		dirs = append(dirs, [2]fixedp.Fixed{
			fixedp.Fixed(int32(math.Cos(a) * 65536)),
			fixedp.Fixed(int32(math.Sin(a) * 65536)),
		})
	}
	return dirs
}
