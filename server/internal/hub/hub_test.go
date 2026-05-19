package hub

import (
	"testing"

	"github.com/NeilP211/exfil/server/internal/game"
	"github.com/NeilP211/exfil/server/internal/protocol"
	"github.com/NeilP211/exfil/server/internal/sim"
)

func TestJoinAssignsSlotAndSpawns(t *testing.T) {
	h := NewHub(game.NewLoop())
	c, err := h.Join()
	if err != nil {
		t.Fatalf("join: %v", err)
	}
	if c.Slot < 0 || c.Slot >= sim.MaxPlayers {
		t.Fatalf("bad slot %d", c.Slot)
	}
	w := h.Loop().World()
	if !w.Players[c.Slot].Occupied {
		t.Fatal("join did not spawn the player")
	}
}

func TestLeaveFreesSlot(t *testing.T) {
	h := NewHub(game.NewLoop())
	c, _ := h.Join()
	h.Leave(c)
	w := h.Loop().World()
	if w.Players[c.Slot].Occupied {
		t.Fatal("leave did not despawn the player")
	}
}

func TestSnapshotForListsOccupiedPlayers(t *testing.T) {
	h := NewHub(game.NewLoop())
	c, _ := h.Join()
	h.SubmitInput(c, protocol.Input{Seq: 9, MoveX: 1})
	h.Loop().Tick()
	snap := h.SnapshotFor(c)
	if snap.AckSeq != 9 {
		t.Fatalf("want ack 9 got %d", snap.AckSeq)
	}
	if len(snap.Players) != 1 || snap.Players[0].Slot != uint8(c.Slot) {
		t.Fatalf("snapshot players wrong: %+v", snap.Players)
	}
}
