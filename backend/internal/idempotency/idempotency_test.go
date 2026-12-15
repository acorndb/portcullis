package idempotency

import (
	"context"
	"testing"
)

func TestIdempotencyHelpersAndValidation(t *testing.T) {
	if pk := primaryKey("u1", "POST:/x", "agg1", "k1"); pk != "u1#POST:/x#agg1#k1" {
		t.Fatalf("primaryKey = %q, want u1#POST:/x#agg1#k1", pk)
	}
	if h1, h2 := RequestHash("a", "b"), RequestHash("a", "b"); len(h1) != 64 || h1 != h2 {
		t.Fatalf("RequestHash unexpected: %q vs %q", h1, h2)
	}
	if RequestHash("a", "b") == RequestHash("ab") {
		t.Fatal("RequestHash separator should distinguish parts")
	}
	var store *IdempotencyStore
	if _, _, err := store.Claim(context.Background(), "u", "r", "a", "k", "h"); err == nil {
		t.Fatal("nil IdempotencyStore Claim must return error")
	}
	if err := store.Release(context.Background(), "u", "r", "a", "k"); err == nil {
		t.Fatal("nil IdempotencyStore Release must return error")
	}
	if err := store.Complete(context.Background(), "u", "r", "a", "k", nil); err == nil {
		t.Fatal("nil IdempotencyStore Complete must return error")
	}
}
