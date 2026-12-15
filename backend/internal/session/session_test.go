package session

import (
	"context"
	"strconv"
	"sync"
	"testing"
)

func TestMemoryStoreGetNotFound(t *testing.T) {
	store := NewMemoryStore()
	if _, err := store.Get(context.Background(), "nope"); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

// Regression test: MemoryStore is read and written concurrently under concurrent requests.
// Verified race-free under go test -race.
func TestMemoryStoreConcurrentAccess(t *testing.T) {
	store := NewMemoryStore()
	store.Put(&Session{ID: 1, Identity: &Identity{UserID: 1, Username: "admin"}})

	var wg sync.WaitGroup
	for worker := 0; worker < 8; worker++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for i := 0; i < 50; i++ {
				store.Put(&Session{ID: int64(worker*50 + i + 1)})
				if _, err := store.Get(context.Background(), strconv.Itoa(worker*50+i+1)); err != nil {
					t.Errorf("get: %v", err)
				}
			}
		}(worker)
	}
	wg.Wait()
}

func TestWithIdentityAndHasAdminAccess(t *testing.T) {
	id := &Identity{UserID: 2, Username: "alice", IsBuiltinAdmin: false, Role: "user"}
	ctx := WithIdentity(context.Background(), id)
	got := FromContext(ctx)
	if got == nil || got.UserID != 2 || got.HasAdminAccess() {
		t.Fatalf("unexpected identity from context: %+v", got)
	}
	if FromContext(WithIdentity(context.Background(), nil)) != nil {
		t.Fatal("expected nil identity for nil WithIdentity")
	}
	if (&Identity{Role: "dba"}).HasAdminAccess() {
		t.Fatal("dba must not gain the admin management surface")
	}
}
