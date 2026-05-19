package loot

import "testing"

func TestItemTypeNames(t *testing.T) {
	cases := map[ItemType]string{
		Ammo:     "ammo",
		Medkit:   "medkit",
		Valuable: "valuable",
	}
	for it, want := range cases {
		if got := it.String(); got != want {
			t.Errorf("%d: got %q want %q", it, got, want)
		}
	}
}

func TestItemTypeValidity(t *testing.T) {
	if !Ammo.Valid() || !Valuable.Valid() {
		t.Fatal("known item types must be valid")
	}
	if ItemType(0).Valid() || ItemType(99).Valid() {
		t.Fatal("unknown item types must be invalid")
	}
}
