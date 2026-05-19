// Package hit performs server-side geometric hit validation for shots.
package hit

import "github.com/NeilP211/exfil/server/internal/fixedp"

// PlayerRadius is the collision radius of a player, in whole units.
var PlayerRadius = fixedp.FromInt(1)

// RayHitsCircle reports whether a ray from (ox,oy) along direction (dx,dy)
// strikes the circle centred at (cx,cy) with radius r, within maxRange.
// The direction need not be normalised. All values are Q16.16 fixed-point.
func RayHitsCircle(ox, oy, dx, dy, cx, cy, r, maxRange fixedp.Fixed) bool {
	dlen := fixedp.Sqrt(dx.Mul(dx).Add(dy.Mul(dy)))
	if dlen == 0 {
		return false
	}
	ndx := dx.Div(dlen)
	ndy := dy.Div(dlen)

	ocx := cx.Sub(ox)
	ocy := cy.Sub(oy)

	t := ocx.Mul(ndx).Add(ocy.Mul(ndy))
	if t < 0 || t > maxRange {
		return false
	}

	// Squared distance from the circle centre to the closest point on the ray.
	// Fixed-point rounding can make t*t marginally exceed oc2 when the ray
	// passes through the centre; clamp at zero so that reads as a clean hit.
	oc2 := ocx.Mul(ocx).Add(ocy.Mul(ocy))
	tSq := t.Mul(t)
	if tSq >= oc2 {
		return true
	}
	dist2 := oc2.Sub(tSq)
	return dist2 <= r.Mul(r)
}
