package sessions

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

func TestNewManagerInvalidTTL(t *testing.T) {
	for _, ttl := range []time.Duration{0, -time.Second} {
		m, err := NewManager(NewMemoryStore(), ttl)
		if !errors.Is(err, ErrInvalidTTL) {
			t.Errorf("ttl=%v: err = %v, want ErrInvalidTTL", ttl, err)
		}
		if m != nil {
			t.Errorf("ttl=%v: manager should be nil", ttl)
		}
	}
}

func TestManagerCreateGet(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	m, err := NewManager(store, time.Hour)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}

	s, err := m.Create(ctx, 7)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if s.Token == "" {
		t.Fatal("empty token")
	}
	if s.UserID != 7 {
		t.Errorf("UserID = %d", s.UserID)
	}
	if !s.ExpiresAt.After(s.CreatedAt) {
		t.Errorf("ExpiresAt %v not after CreatedAt %v", s.ExpiresAt, s.CreatedAt)
	}

	// Store must contain the hashed token, not the raw one.
	stored, err := store.Get(ctx, hashToken(s.Token))
	if err != nil {
		t.Fatalf("hashed token not in store: %v", err)
	}
	if stored.Token != hashToken(s.Token) {
		t.Errorf("stored token = %q, want hash", stored.Token)
	}
	if stored.Token == s.Token {
		t.Error("raw token stored unhashed")
	}

	got, err := m.Get(ctx, s.Token)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.UserID != 7 {
		t.Errorf("UserID = %d", got.UserID)
	}
}

func TestManagerGetUnknownToken(t *testing.T) {
	m, _ := NewManager(NewMemoryStore(), time.Hour)
	_, err := m.Get(context.Background(), "unknown")
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}

func TestManagerGetExpired(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	m, _ := NewManager(store, time.Hour)

	// Put an already-expired session directly into the store.
	expired := Session{
		Token:     hashToken("old"),
		UserID:    1,
		CreatedAt: time.Now().Add(-2 * time.Hour),
		ExpiresAt: time.Now().Add(-time.Hour),
	}
	if err := store.Put(ctx, expired); err != nil {
		t.Fatalf("Put: %v", err)
	}

	if _, err := m.Get(ctx, "old"); !errors.Is(err, ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound for expired session", err)
	}
}

func TestManagerGetUser(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	m, _ := NewManager(store, time.Hour)

	s1, err := m.Create(ctx, 1)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	s2, err := m.Create(ctx, 1)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := m.Create(ctx, 2); err != nil {
		t.Fatalf("Create: %v", err)
	}
	// Expired session for user 1.
	if err := store.Put(ctx, Session{
		Token:     hashToken("dead"),
		UserID:    1,
		CreatedAt: time.Now().Add(-2 * time.Hour),
		ExpiresAt: time.Now().Add(-time.Hour),
	}); err != nil {
		t.Fatalf("Put: %v", err)
	}

	got, err := m.GetUser(ctx, 1)
	if err != nil {
		t.Fatalf("GetUser: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("len = %d, want 2", len(got))
	}
	for _, s := range got {
		if s.Token != "" {
			t.Error("GetUser must blank tokens")
		}
		if s.UserID != 1 {
			t.Errorf("wrong user: %+v", s)
		}
	}

	_ = s1
	_ = s2
}

func TestManagerRevoke(t *testing.T) {
	ctx := context.Background()
	m, _ := NewManager(NewMemoryStore(), time.Hour)

	s, _ := m.Create(ctx, 1)
	if err := m.Revoke(ctx, s.Token); err != nil {
		t.Fatalf("Revoke: %v", err)
	}
	if _, err := m.Get(ctx, s.Token); !errors.Is(err, ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound after revoke", err)
	}
}

func TestManagerRevokeUser(t *testing.T) {
	ctx := context.Background()
	m, _ := NewManager(NewMemoryStore(), time.Hour)

	s1, _ := m.Create(ctx, 1)
	s2, _ := m.Create(ctx, 2)

	if err := m.RevokeUser(ctx, 1); err != nil {
		t.Fatalf("RevokeUser: %v", err)
	}
	if _, err := m.Get(ctx, s1.Token); !errors.Is(err, ErrNotFound) {
		t.Errorf("user 1 session still alive: %v", err)
	}
	if _, err := m.Get(ctx, s2.Token); err != nil {
		t.Errorf("user 2 session should remain: %v", err)
	}
}

func TestManagerCleanup(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	m, _ := NewManager(store, time.Hour)

	s, _ := m.Create(ctx, 1)
	if err := store.Put(ctx, Session{
		Token:     hashToken("dead"),
		UserID:    1,
		CreatedAt: time.Now().Add(-2 * time.Hour),
		ExpiresAt: time.Now().Add(-time.Hour),
	}); err != nil {
		t.Fatalf("Put: %v", err)
	}

	if err := m.Cleanup(ctx); err != nil {
		t.Fatalf("Cleanup: %v", err)
	}
	if _, err := m.Get(ctx, s.Token); err != nil {
		t.Errorf("live session removed: %v", err)
	}
	if _, err := store.Get(ctx, hashToken("dead")); !errors.Is(err, ErrNotFound) {
		t.Errorf("expired session not cleaned: %v", err)
	}
}

// errStore is a Store that fails every operation with a sentinel error.
type errStore struct{ err error }

func (e errStore) Put(context.Context, Session) error                 { return e.err }
func (e errStore) Get(context.Context, string) (Session, error)       { return Session{}, e.err }
func (e errStore) GetUser(context.Context, int64) ([]Session, error)  { return nil, e.err }
func (e errStore) Delete(context.Context, string) error               { return e.err }
func (e errStore) DeleteUser(context.Context, int64) error            { return e.err }
func (e errStore) Cleanup(context.Context, time.Time) error           { return e.err }

func TestManagerPropagatesStoreErrors(t *testing.T) {
	ctx := context.Background()
	sentinel := errors.New("store down")
	m, _ := NewManager(errStore{sentinel}, time.Hour)

	if _, err := m.Create(ctx, 1); !errors.Is(err, sentinel) {
		t.Errorf("Create: err = %v", err)
	}
	if _, err := m.Get(ctx, "t"); !errors.Is(err, sentinel) {
		t.Errorf("Get: err = %v", err)
	}
	if _, err := m.GetUser(ctx, 1); !errors.Is(err, sentinel) {
		t.Errorf("GetUser: err = %v", err)
	}
	if err := m.Revoke(ctx, "t"); !errors.Is(err, sentinel) {
		t.Errorf("Revoke: err = %v", err)
	}
	if err := m.RevokeUser(ctx, 1); !errors.Is(err, sentinel) {
		t.Errorf("RevokeUser: err = %v", err)
	}
	if err := m.Cleanup(ctx); !errors.Is(err, sentinel) {
		t.Errorf("Cleanup: err = %v", err)
	}
}

func TestManagerConcurrentAccess(t *testing.T) {
	ctx := context.Background()
	m, _ := NewManager(NewMemoryStore(), time.Hour)

	const n = 50
	tokens := make([]string, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s, err := m.Create(ctx, int64(i%5))
			if err != nil {
				t.Errorf("Create: %v", err)
				return
			}
			tokens[i] = s.Token
			if _, err := m.Get(ctx, s.Token); err != nil {
				t.Errorf("Get: %v", err)
			}
		}(i)
	}
	wg.Wait()

	if _, err := m.GetUser(ctx, 1); err != nil {
		t.Errorf("GetUser: %v", err)
	}
	if err := m.Cleanup(ctx); err != nil {
		t.Errorf("Cleanup: %v", err)
	}
}
