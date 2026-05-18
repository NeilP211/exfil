package simrng

import "testing"

func TestSameSeedSameSequence(t *testing.T) {
	a, b := Seeded(42), Seeded(42)
	for i := 0; i < 100; i++ {
		if a.NextU32() != b.NextU32() {
			t.Fatalf("diverged at %d", i)
		}
	}
}

func TestNextAdvances(t *testing.T) {
	r := Seeded(7)
	if r.NextU32() == r.NextU32() {
		t.Fatal("state did not advance")
	}
}
