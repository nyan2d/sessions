package sessions

import (
	"context"
	"testing"
	"time"
)

func newMemSession(token string, userID int64, expiresAt time.Time) Session {
	return Session{Token: token, UserID: userID, CreatedAt: time.Now(), ExpiresAt: expiresAt}
}

func TestMemoryStorePutGet(t *testing.T) {
	ctx := context.Background()
	m := NewMemoryStore()

	s := newMemSession("tok1", 1, time.Now().Add(time.Hour))
	if err := m.Put(ctx, s); err != nil {
		t.Fatalf("Put: %v", err)
	}

	got, err := m.Get(ctx, "tok1")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Token != "tok1" || got.UserID != 1 {
		t.Errorf("got %+v", got)
	}
}

func TestMemoryStoreGetNotFound(t *testing.T) {
	_, err := NewMemoryStore().Get(context.Background(), "missing")
	if err != ErrNotFound {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}

func TestMemoryStoreGetUser(t *testing.T) {
	ctx := context.Background()
	m := NewMemoryStore()
	future := time.Now().Add(time.Hour)

	_ = m.Put(ctx, newMemSession("a", 1, future))
	_ = m.Put(ctx, newMemSession("b", 2, future))
	_ = m.Put(ctx, newMemSession("c", 1, future))

	got, err := m.GetUser(ctx, 1)
	if err != nil {
		t.Fatalf("GetUser: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("len = %d, want 2", len(got))
	}
	for _, s := range got {
		if s.UserID != 1 {
			t.Errorf("wrong user in result: %+v", s)
		}
	}

	got, err = m.GetUser(ctx, 3)
	if err != nil {
		t.Fatalf("GetUser: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("len = %d, want 0", len(got))
	}
}

func TestMemoryStoreDelete(t *testing.T) {
	ctx := context.Background()
	m := NewMemoryStore()
	_ = m.Put(ctx, newMemSession("a", 1, time.Now().Add(time.Hour)))

	if err := m.Delete(ctx, "a"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := m.Get(ctx, "a"); err != ErrNotFound {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
	// Deleting a missing token is a no-op.
	if err := m.Delete(ctx, "nope"); err != nil {
		t.Errorf("Delete missing: %v", err)
	}
}

func TestMemoryStoreDeleteUser(t *testing.T) {
	ctx := context.Background()
	m := NewMemoryStore()
	future := time.Now().Add(time.Hour)

	_ = m.Put(ctx, newMemSession("a", 1, future))
	_ = m.Put(ctx, newMemSession("b", 1, future))
	_ = m.Put(ctx, newMemSession("c", 2, future))

	if err := m.DeleteUser(ctx, 1); err != nil {
		t.Fatalf("DeleteUser: %v", err)
	}
	if _, err := m.Get(ctx, "a"); err != ErrNotFound {
		t.Errorf("a still present: %v", err)
	}
	if _, err := m.Get(ctx, "b"); err != ErrNotFound {
		t.Errorf("b still present: %v", err)
	}
	if _, err := m.Get(ctx, "c"); err != nil {
		t.Errorf("c should remain: %v", err)
	}
}

func TestMemoryStoreCleanup(t *testing.T) {
	ctx := context.Background()
	m := NewMemoryStore()
	now := time.Now()

	_ = m.Put(ctx, newMemSession("expired", 1, now.Add(-time.Hour)))
	_ = m.Put(ctx, newMemSession("edge", 1, now))
	_ = m.Put(ctx, newMemSession("alive", 1, now.Add(time.Hour)))

	if err := m.Cleanup(ctx, now); err != nil {
		t.Fatalf("Cleanup: %v", err)
	}
	if _, err := m.Get(ctx, "expired"); err != ErrNotFound {
		t.Errorf("expired not removed: %v", err)
	}
	if _, err := m.Get(ctx, "edge"); err != ErrNotFound {
		t.Errorf("edge not removed: %v", err)
	}
	if _, err := m.Get(ctx, "alive"); err != nil {
		t.Errorf("alive removed: %v", err)
	}
}
func TestMemoryStorePutDuplicateTokenOverwrites(t *testing.T) {
	ctx := context.Background()
	m := NewMemoryStore()
	future := time.Now().Add(time.Hour)

	_ = m.Put(ctx, newMemSession("tok", 1, future))
	_ = m.Put(ctx, newMemSession("tok", 2, future))

	got, err := m.Get(ctx, "tok")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.UserID != 2 {
		t.Errorf("MemoryStore.Put should overwrite duplicates, UserID = %d", got.UserID)
	}
}
