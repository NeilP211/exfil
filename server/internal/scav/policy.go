package scav

// RL scav brain: the self-play PPO policy (trained in ../../rl) exported to
// policy.json and run natively here. No Python at runtime; inference is three
// matmuls. Each scav builds the same 25-d observation the Python env used, with
// the "objective" pointed at the nearest player so the learned navigate-and-
// shoot behavior turns into hunting you. See SCAV_AI below to toggle.

import (
	_ "embed"
	"encoding/json"
	"math"
	"os"

	"github.com/NeilP211/exfil/server/internal/fixedp"
	"github.com/NeilP211/exfil/server/internal/sim"
)

//go:embed policy.json
var policyJSON []byte

type mlpLayer struct {
	In  int         `json:"in"`
	Out int         `json:"out"`
	W   [][]float64 `json:"w"` // [out][in]
	B   []float64   `json:"b"` // [out]
	Act string      `json:"act"`
}

// Policy is the exported actor network: obs -> hidden(tanh) -> hidden(tanh) ->
// action logits, then argmax for a deterministic action.
type Policy struct {
	ObsDim   int        `json:"obs_dim"`
	NActions int        `json:"n_actions"`
	Layers   []mlpLayer `json:"layers"`
}

// rlPolicy is loaded once from the embedded JSON; nil if it fails to parse, in
// which case scavs fall back to the heuristic AI. useRL lets ops disable it.
var (
	rlPolicy = loadPolicy()
	useRL    = os.Getenv("EXFIL_SCAV_AI") != "heuristic"
)

// rlActive reports whether the RL policy should drive scavs this run.
func rlActive() bool { return useRL && rlPolicy != nil }

func loadPolicy() *Policy {
	var p Policy
	if err := json.Unmarshal(policyJSON, &p); err != nil || len(p.Layers) == 0 {
		return nil
	}
	return &p
}

// action returns the argmax action id for an observation.
func (p *Policy) action(obs []float64) int {
	x := obs
	for _, l := range p.Layers {
		out := make([]float64, l.Out)
		for o := 0; o < l.Out; o++ {
			s := l.B[o]
			row := l.W[o]
			for i := 0; i < l.In; i++ {
				s += row[i] * x[i]
			}
			if l.Act == "tanh" {
				s = math.Tanh(s)
			}
			out[o] = s
		}
		x = out
	}
	best := 0
	for i := 1; i < len(x); i++ {
		if x[i] > x[best] {
			best = i
		}
	}
	return best
}

// decodeAction maps an action id to a move direction and a shoot flag, matching
// the Python action space: MOVES = [(mx,my) for my in -1,0,1 for mx in -1,0,1],
// action = move_idx*2 + shoot.
func decodeAction(a int) (mx, my int, shoot bool) {
	moveIdx := a / 2
	shoot = a%2 == 1
	mx = moveIdx%3 - 1
	my = moveIdx/3 - 1
	return
}

// ---- observation (mirrors exfil_rl/env.py _observe, 25-d) -----------------

const (
	obsArena    = 200.0
	obsDiagNorm = 282.84271 // sqrt(200^2 + 200^2)
	obsPadR     = 14.0      // "reached the objective" radius
)

func unitsF(f fixedp.Fixed) float64 { return float64(int64(f)) / 65536.0 }

func fixedFromUnits(u float64) fixedp.Fixed { return fixedp.Fixed(int32(u * 65536.0)) }

// raycastDist marches from (ox,oy) along angle to the nearest wall or arena
// edge, in units (capped at 200). Coarse but ample for the cover sensors.
func raycastDist(ox, oy, angle float64) float64 {
	dx, dy := math.Cos(angle), math.Sin(angle)
	for d := 2.0; d <= obsArena; d += 2.0 {
		x, y := ox+dx*d, oy+dy*d
		if x < 0 || x > obsArena || y < 0 || y > obsArena {
			return math.Min(d, obsArena)
		}
		if sim.PointInWall(fixedFromUnits(x), fixedFromUnits(y)) {
			return d
		}
	}
	return obsArena
}

// observe builds the policy input for scav s against its target player. The
// objective (pad/compass) is the player, so the agent's learned "navigate to
// the objective and fight there" becomes "hunt the player."
func (fld *Field) observe(s *Scav, target PlayerPos, hasLoS bool) []float64 {
	mx, my := unitsF(s.PosX), unitsF(s.PosY)
	ex, ey := unitsF(target.X), unitsF(target.Y)
	dx, dy := ex-mx, ey-my
	dist := math.Hypot(dx, dy)
	los := 0.0
	if hasLoS {
		los = 1.0
	}
	inPad := 0.0
	if dist <= obsPadR {
		inPad = 1.0
	}
	// Compass = maze-aware nav direction toward the player, normalized.
	cfx, cfy := navStep(s.PosX, s.PosY, target.X, target.Y)
	gx, gy := float64(cfx.ToInt()), float64(cfy.ToInt())
	if n := math.Hypot(gx, gy); n > 0 {
		gx, gy = gx/n, gy/n
	}

	obs := make([]float64, 0, 25)
	obs = append(obs,
		mx/obsArena, my/obsArena,
		float64(s.Health)/float64(ScavMaxHealth), // own health (full = 1)
		0.0,                                       // extraction hold (n/a to scavs)
		0.6,                                       // raid time remaining (neutral)
		1.0,                                       // enemy alive
		dx/obsArena, dy/obsArena,
		math.Min(dist/obsDiagNorm, 1.0),
		1.0, // enemy health (not plumbed; assume full)
		los,
		dx/obsArena, dy/obsArena, // pad vector == toward the player
		math.Min(dist/obsDiagNorm, 1.0),
		inPad,
	)
	for i := 0; i < 8; i++ {
		angle := float64(i) * (2 * math.Pi / 8)
		obs = append(obs, raycastDist(mx, my, angle)/obsArena)
	}
	obs = append(obs, gx, gy)
	return obs
}

// ---- vision + memory targeting (RL scavs only) ----------------------------

const (
	scavSightRange  = 140 // must be within this AND have LoS to spot a player
	scavGraceTicks  = 320 // ~5s still tracking the real position after losing LoS
	scavGiveUpTicks = 448 // ~7s blind -> abandon the chase and wander
	scavReachRadius = 6   // reached the last-known spot while blind -> give up
)

// visibleNearest returns the nearest alive player the scav can actually see
// (within sight range and with line of sight).
func (fld *Field) visibleNearest(s *Scav, players []PlayerPos) (PlayerPos, bool) {
	best := PlayerPos{}
	found := false
	var bestD int64
	for _, p := range players {
		if !p.Alive {
			continue
		}
		dx := int64(p.X.ToInt() - s.PosX.ToInt())
		dy := int64(p.Y.ToInt() - s.PosY.ToInt())
		d := dx*dx + dy*dy
		if d > int64(scavSightRange)*int64(scavSightRange) {
			continue
		}
		if !lineOfSight(s.PosX, s.PosY, p.X, p.Y) {
			continue
		}
		if !found || d < bestD {
			best, bestD, found = p, d, true
		}
	}
	return best, found
}

func playerBySlot(players []PlayerPos, slot int) (PlayerPos, bool) {
	for _, p := range players {
		if p.Slot == slot {
			return p, p.Alive
		}
	}
	return PlayerPos{}, false
}

func (fld *Field) reachedKnown(s *Scav) bool {
	return absUnits(s.knownX.Sub(s.PosX)) <= scavReachRadius &&
		absUnits(s.knownY.Sub(s.PosY)) <= scavReachRadius
}

// scavRLStep advances one RL-driven scav: it acquires a target only on sight,
// keeps a short memory of where you are after you break line of sight, then
// gives up if it cannot re-spot you. Movement and shooting come from the
// trained policy; damage only lands on the real, visible player.
func (fld *Field) scavRLStep(s *Scav, players []PlayerPos) (attacks []Attack, shots []Shot) {
	if seen, ok := fld.visibleNearest(s, players); ok {
		s.targetSlot, s.blind = seen.Slot, 0
		s.knownX, s.knownY = seen.X, seen.Y
	} else if s.targetSlot >= 0 {
		rp, alive := playerBySlot(players, s.targetSlot)
		if !alive {
			s.targetSlot = -1
		} else {
			s.blind++
			if s.blind <= scavGraceTicks {
				s.knownX, s.knownY = rp.X, rp.Y // grace window: still know the real spot
			}
			if s.blind > scavGiveUpTicks || fld.reachedKnown(s) {
				s.targetSlot = -1 // lost the trail
			}
		}
	}

	if s.targetSlot < 0 {
		fld.wander(s) // roam toward random open points (no spinning / wall-stuck)
		s.rlDecideIn = 0
		return
	}

	dx, dy := s.knownX.Sub(s.PosX), s.knownY.Sub(s.PosY)
	s.Heading = quantizeHeading(dx, dy)
	rp, alive := playerBySlot(players, s.targetSlot)
	realLoS := alive && lineOfSight(s.PosX, s.PosY, rp.X, rp.Y)

	// Point-blank melee on the real player.
	if alive && absUnits(rp.X.Sub(s.PosX)) <= attackRadius && absUnits(rp.Y.Sub(s.PosY)) <= attackRadius {
		if s.cooldown == 0 {
			attacks = append(attacks, Attack{Slot: rp.Slot, Damage: scavDamage})
			s.cooldown = attackCooldown
		}
		return
	}

	// Policy decides move + shoot from an observation built on the believed
	// position, with the real line-of-sight flag.
	if s.rlDecideIn <= 0 {
		believed := PlayerPos{Slot: s.targetSlot, X: s.knownX, Y: s.knownY, Alive: true}
		s.rlMX, s.rlMY, s.rlShoot = decodeAction(rlPolicy.action(fld.observe(s, believed, realLoS)))
		s.rlDecideIn = 4
	}
	s.rlDecideIn--

	if s.rlShoot && realLoS && s.fireCD == 0 &&
		withinShotRange(rp.X.Sub(s.PosX), rp.Y.Sub(s.PosY)) {
		shots = append(shots, Shot{FromX: s.PosX, FromY: s.PosY, ToX: rp.X, ToY: rp.Y, TargetSlot: rp.Slot})
		attacks = append(attacks, Attack{Slot: rp.Slot, Damage: scavShotDamage})
		s.fireCD = fireCooldown
	}
	fld.step(s, fixedp.FromInt(int32(s.rlMX)), fixedp.FromInt(int32(s.rlMY)))
	return
}

// ---- roam (no target detected) --------------------------------------------

// wander makes a scav roam toward a random open point via the nav grid, so it
// moves smoothly around the maze instead of jittering in place or grinding into
// a wall (the old per-tick random nudge).
func (fld *Field) wander(s *Scav) {
	if s.idleTicks > 0 {
		s.idleTicks-- // stop and chill in place
		return
	}
	if s.wanderTicks <= 0 || fld.reachedWander(s) {
		// At a waypoint: ~40% of the time pause a beat, otherwise pick a new one.
		if fld.rng.NextU32()%100 < 40 {
			s.idleTicks = 64 + int(fld.rng.NextU32()%160) // ~1-3.5s pause
			return
		}
		s.wanderX, s.wanderY = fld.randomRoamPoint(s)
		s.wanderTicks = 192 // ~3s roaming toward this point before repicking
	}
	s.wanderTicks--
	nsx, nsy := navStep(s.PosX, s.PosY, s.wanderX, s.wanderY)
	if nsx.ToInt() == 0 && nsy.ToInt() == 0 {
		s.wanderTicks = 0 // arrived or no path: repick next tick
		return
	}
	fld.step(s, nsx, nsy)
	s.Heading = quantizeHeading(nsx, nsy)
}

func (fld *Field) reachedWander(s *Scav) bool {
	return absUnits(s.wanderX.Sub(s.PosX)) <= 4 && absUnits(s.wanderY.Sub(s.PosY)) <= 4
}

// spawnKeepOut keeps roaming scavs out of the central spawn room (centred on
// the arena centre at (100,100)) so a freshly-spawned player has breathing
// room instead of loading into a pile of bots. It only constrains idle roaming,
// NOT pursuit: a scav that has actually seen you will still chase you into the
// centre. Scavs patrol the surrounding rooms and you meet them by leaving spawn.
const spawnKeepOut = 38 // units from arena centre that wander targets avoid

// roamRadius bounds how far from its spawn a scav will wander. Each scav
// patrols the corner room it spawned in instead of drifting across the whole
// map, so scavs never path through the central spawn area to reach a far room.
const roamRadius = 60

// randomRoamPoint picks an open nav cell that is within roamRadius of this
// scav's spawn AND outside the central spawn keep-out. The result: each scav
// patrols its own corner, the player's spawn stays clear, and scavs only enter
// the centre when actively chasing a player they have seen.
func (fld *Field) randomRoamPoint(s *Scav) (fixedp.Fixed, fixedp.Fixed) {
	navOnce.Do(buildNavGrid)
	hx, hy := int(s.spawnX.ToInt()), int(s.spawnY.ToInt())
	for tries := 0; tries < 128; tries++ {
		cx := int(fld.rng.NextU32() % navN)
		cy := int(fld.rng.NextU32() % navN)
		if navBlocked[cx][cy] {
			continue
		}
		wx := cx*navCell + navCell/2
		wy := cy*navCell + navCell/2
		if ddx, ddy := wx-100, wy-100; ddx*ddx+ddy*ddy < spawnKeepOut*spawnKeepOut {
			continue // inside the spawn keep-out: leave the centre clear
		}
		if hdx, hdy := wx-hx, wy-hy; hdx*hdx+hdy*hdy > roamRadius*roamRadius {
			continue // too far from home: stay in this scav's corner
		}
		return fixedp.FromInt(int32(wx)), fixedp.FromInt(int32(wy))
	}
	return s.spawnX, s.spawnY // fallback: head back to the home corner
}
