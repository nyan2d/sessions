package sessions

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

func newTestSQLiteStore(t *testing.T) *SQLiteStore {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	sq, err := NewSQLiteStore(db)
	if err != nil {
		t.Fatalf("NewSQLiteStore: %v", err)
	}
	return sq
}

func TestSQLiteStorePutGet(t *testing.T) {
	ctx := context.Background()
	sq := newTestSQLiteStore(t)

	created := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	s := Session{Token: "tok1", UserID: 7, CreatedAt: created, ExpiresAt: created.Add(time.Hour)}
	if err := sq.Put(ctx, s); err != nil {
		t.Fatalf("Put: %v", err)
	}

	got, err := sq.Get(ctx, "tok1")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Token != "tok1" || got.UserID != 7 {
		t.Errorf("got %+v", got)
	}
	if !got.CreatedAt.Equal(created) || !got.ExpiresAt.Equal(created.Add(time.Hour)) {
		t.Errorf("times wrong: %+v", got)
	}
}

func TestSQLiteStoreGetNotFound(t *testing.T) {
	_, err := newTestSQLiteStore(t).Get(context.Background(), "missing")
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}

func TestSQLiteStorePutDuplicateToken(t *testing.T) {
	ctx := context.Background()
	sq := newTestSQLiteStore(t)
	s := Session{Token: "dup", UserID: 1, CreatedAt: time.Now(), ExpiresAt: time.Now().Add(time.Hour)}
	if err := sq.Put(ctx, s); err != nil {
		t.Fatalf("Put: %v", err)
	}
	if err := sq.Put(ctx, s); err == nil {
		t.Error("duplicate token should fail (UNIQUE constraint)")
	}
}

func TestSQLiteStoreGetUser(t *testing.T) {
	ctx := context.Background()
	sq := newTestSQLiteStore(t)
	future := time.Now().Add(time.Hour)

	_ = sq.Put(ctx, Session{Token: "a", UserID: 1, CreatedAt: time.Now(), ExpiresAt: future})
	_ = sq.Put(ctx, Session{Token: "b", UserID: 2, CreatedAt: time.Now(), ExpiresAt: future})
	_ = sq.Put(ctx, Session{Token: "c", UserID: 1, CreatedAt: time.Now(), ExpiresAt: future})

	got, err := sq.GetUser(ctx, 1)
	if err != nil {
		t.Fatalf("GetUser: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("len = %d, want 2", len(got))
	}

	got, err = sq.GetUser(ctx, 3)
	if err != nil {
		t.Fatalf("GetUser: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("len = %d, want 0", len(got))
	}
}

func TestSQLiteStoreDelete(t *testing.T) {
	ctx := context.Background()
	sq := newTestSQLiteStore(t)
	_ = sq.Put(ctx, Session{Token: "a", UserID: 1, CreatedAt: time.Now(), ExpiresAt: time.Now().Add(time.Hour)})

	if err := sq.Delete(ctx, "a"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := sq.Get(ctx, "a"); !errors.Is(err, ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
	// Deleting a missing token is a no-op.
	if err := sq.Delete(ctx, "nope"); err != nil {
		t.Errorf("Delete missing: %v", err)
	}
}

func TestSQLiteStoreDeleteUser(t *testing.T) {
	ctx := context.Background()
	sq := newTestSQLiteStore(t)
	future := time.Now().Add(time.Hour)

	_ = sq.Put(ctx, Session{Token: "a", UserID: 1, CreatedAt: time.Now(), ExpiresAt: future})
	_ = sq.Put(ctx, Session{Token: "b", UserID: 1, CreatedAt: time.Now(), ExpiresAt: future})
	_ = sq.Put(ctx, Session{Token: "c", UserID: 2, CreatedAt: time.Now(), ExpiresAt: future})

	if err := sq.DeleteUser(ctx, 1); err != nil {
		t.Fatalf("DeleteUser: %v", err)
	}
	if _, err := sq.Get(ctx, "a"); !errors.Is(err, ErrNotFound) {
		t.Errorf("a still present: %v", err)
	}
	if _, err := sq.Get(ctx, "c"); err != nil {
		t.Errorf("c should remain: %v", err)
	}
}

func TestSQLiteStoreCleanup(t *testing.T) {
	ctx := context.Background()
	sq := newTestSQLiteStore(t)
	now := time.Now()

	_ = sq.Put(ctx, Session{Token: "expired", UserID: 1, CreatedAt: now.Add(-2 * time.Hour), ExpiresAt: now.Add(-time.Hour)})
	_ = sq.Put(ctx, Session{Token: "edge", UserID: 1, CreatedAt: now.Add(-time.Hour), ExpiresAt: now})
	_ = sq.Put(ctx, Session{Token: "alive", UserID: 1, CreatedAt: now, ExpiresAt: now.Add(time.Hour)})

	if err := sq.Cleanup(ctx, now); err != nil {
		t.Fatalf("Cleanup: %v", err)
	}
	if _, err := sq.Get(ctx, "expired"); !errors.Is(err, ErrNotFound) {
		t.Errorf("expired not removed: %v", err)
	}
	if _, err := sq.Get(ctx, "edge"); !errors.Is(err, ErrNotFound) {
		t.Errorf("edge not removed: %v", err)
	}
	if _, err := sq.Get(ctx, "alive"); err != nil {
		t.Errorf("alive removed: %v", err)
	}
}