package sim

import "testing"

func TestEqualWorldsHashEqual(t *testing.T) {
	a, b := NewWorld(), NewWorld()
	if HashWorld(&a) != HashWorld(&b) {
		t.Fatal("equal worlds hashed differently")
	}
}

func TestSpawnChangesHash(t *testing.T) {
	a := NewWorld()
	before := HashWorld(&a)
	a.Spawn(0)
	if HashWorld(&a) == before {
		t.Fatal("spawn did not change hash")
	}
}
