package game

import "github.com/NeilP211/exfil/server/internal/sim"

// TickHz is the fixed authoritative tick rate.
const TickHz = 64

// Loop is the authoritative game loop: one world, one input queue per slot.
type Loop struct {
	world  sim.WorldState
	queues [sim.MaxPlayers]*InputQueue
}

func NewLoop() *Loop {
	l := &Loop{world: sim.NewWorld()}
	for i := range l.queues {
		l.queues[i] = NewInputQueue()
	}
	return l
}

// AddPlayer spawns a player into the given slot.
func (l *Loop) AddPlayer(slot int) { l.world.Spawn(slot) }

// RemovePlayer despawns the player in the given slot and clears its input.
func (l *Loop) RemovePlayer(slot int) {
	l.world.Players[slot] = sim.PlayerState{}
	l.queues[slot] = NewInputQueue()
}

// SubmitInput queues an input from a client for a slot.
func (l *Loop) SubmitInput(slot int, seq uint32, in sim.PlayerInput) {
	l.queues[slot].Push(seq, in)
}

// Tick drains the input queues and advances the world by one tick.
func (l *Loop) Tick() {
	var inputs [sim.MaxPlayers]sim.PlayerInput
	for slot := 0; slot < sim.MaxPlayers; slot++ {
		if l.world.Players[slot].Occupied {
			inputs[slot] = l.queues[slot].TakeForTick()
		}
	}
	sim.Step(&l.world, &inputs)
}

// World returns a copy of the current authoritative world.
func (l *Loop) World() sim.WorldState { return l.world }

// AckSeq returns the latest input sequence consumed for a slot.
func (l *Loop) AckSeq(slot int) uint32 { return l.queues[slot].LatestSeq() }
