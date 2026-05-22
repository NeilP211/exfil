package game

import (
	"sync"

	"github.com/NeilP211/exfil/server/internal/fixedp"
	"github.com/NeilP211/exfil/server/internal/sim"
)

// TickHz is the fixed authoritative tick rate.
const TickHz = 64

// Loop is the authoritative game loop: one world, one input queue per slot.
type Loop struct {
	mu     sync.Mutex
	world  sim.WorldState
	queues [sim.MaxPlayers]*InputQueue
	ring   *WorldRing
}

func NewLoop() *Loop {
	l := &Loop{world: sim.NewWorld()}
	for i := range l.queues {
		l.queues[i] = NewInputQueue()
	}
	l.ring = NewWorldRing()
	return l
}

// AddPlayer spawns a player into the given slot.
func (l *Loop) AddPlayer(slot int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.world.Spawn(slot)
}

// RemovePlayer despawns the player in the given slot and clears its input.
func (l *Loop) RemovePlayer(slot int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.world.Players[slot] = sim.PlayerState{}
	l.queues[slot] = NewInputQueue()
}

// SubmitInput queues an input from a client for a slot.
func (l *Loop) SubmitInput(slot int, seq uint32, in sim.PlayerInput) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.queues[slot].Push(seq, in)
}

// Tick drains the input queues and advances the world by one tick.
func (l *Loop) Tick() {
	l.mu.Lock()
	defer l.mu.Unlock()
	var inputs [sim.MaxPlayers]sim.PlayerInput
	for slot := 0; slot < sim.MaxPlayers; slot++ {
		if l.world.Players[slot].Occupied {
			inputs[slot] = l.queues[slot].TakeForTick()
		}
	}
	sim.Step(&l.world, &inputs)
	l.ring.Push(l.world)
}

// World returns a copy of the current authoritative world.
func (l *Loop) World() sim.WorldState {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.world
}

// AckSeq returns the latest input sequence consumed for a slot.
func (l *Loop) AckSeq(slot int) uint32 {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.queues[slot].LatestSeq()
}

// DamagePlayer subtracts health from a player, clamped at zero.
func (l *Loop) DamagePlayer(slot int, dmg int32) {
	l.mu.Lock()
	defer l.mu.Unlock()
	p := &l.world.Players[slot]
	p.Health -= dmg
	if p.Health < 0 {
		p.Health = 0
	}
}

// SetPosForTest places a player at whole-unit coordinates. Test support only.
func (l *Loop) SetPosForTest(slot int, x, y int32) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.world.Players[slot].PosX = fixedp.FromInt(x)
	l.world.Players[slot].PosY = fixedp.FromInt(y)
}

// SetHealthForTest sets a player's health. Test support only.
func (l *Loop) SetHealthForTest(slot int, health int32) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.world.Players[slot].Health = health
}

// Snapshot atomically returns a copy of the world and the latest input
// sequence consumed for the given slot.
func (l *Loop) Snapshot(slot int) (sim.WorldState, uint32) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.world, l.queues[slot].LatestSeq()
}

// RewindTo returns the authoritative world as it was at `tick`, for
// lag-compensated hit validation. Ticks older than the ring clamp to its
// oldest retained world.
func (l *Loop) RewindTo(tick uint32) sim.WorldState {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.ring.AtOrOldest(tick)
}
