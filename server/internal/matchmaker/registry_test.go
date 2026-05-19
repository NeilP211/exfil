package matchmaker

import (
	"context"
	"testing"
)

func TestRegistryFindsAssignedMatch(t *testing.T) {
	r := NewRegistry(testClient(t))
	ctx := context.Background()
	if err := r.Register(ctx, "match-1", []string{"a", "b"}); err != nil {
		t.Fatalf("register: %v", err)
	}
	id, ok, err := r.FindMatch(ctx, "b")
	if err != nil || !ok || id != "match-1" {
		t.Fatalf("want match-1 for b: id=%q ok=%v err=%v", id, ok, err)
	}
}

func TestRegistryUnknownPlayerHasNoMatch(t *testing.T) {
	r := NewRegistry(testClient(t))
	if _, ok, err := r.FindMatch(context.Background(), "nobody"); err != nil || ok {
		t.Fatalf("an unqueued player should have no match: ok=%v err=%v", ok, err)
	}
}

func TestRegistryUnregisterClearsPlayers(t *testing.T) {
	r := NewRegistry(testClient(t))
	ctx := context.Background()
	r.Register(ctx, "match-2", []string{"x", "y"})
	if err := r.Unregister(ctx, "match-2", []string{"x", "y"}); err != nil {
		t.Fatalf("unregister: %v", err)
	}
	if _, ok, _ := r.FindMatch(ctx, "x"); ok {
		t.Fatal("a finished match must not still be registered")
	}
}
