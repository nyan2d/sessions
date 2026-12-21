package sessions

import (
	"errors"
	"testing"
	"time"
)

func TestSessionExpired(t *testing.T) {
	exp := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	s := Session{ExpiresAt: exp}

	if s.Expired(exp.Add(-time.Nanosecond)) {
		t.Error("session expired before ExpiresAt")
	}
	if !s.Expired(exp) {
		t.Error("session not expired exactly at ExpiresAt")
	}
	if !s.Expired(exp.Add(time.Nanosecond)) {
		t.Error("session not expired after ExpiresAt")
	}
}

func TestScanSession(t *testing.T) {
	created := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).Unix()
	expires := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC).Unix()

	s, err := scanSession(func(dest ...any) error {
		*dest[0].(*string) = "tok"
		*dest[1].(*int64) = 42
		*dest[2].(*int64) = created
		*dest[3].(*int64) = expires
		return nil
	})
	if err != nil {
		t.Fatalf("scanSession: %v", err)
	}
	if s.Token != "tok" || s.UserID != 42 {
		t.Errorf("got %+v", s)
	}
	if !s.CreatedAt.Equal(time.Unix(created, 0)) || !s.ExpiresAt.Equal(time.Unix(expires, 0)) {
		t.Errorf("times wrong: %+v", s)
	}
}

func TestScanSessionError(t *testing.T) {
	sentinel := errors.New("boom")
	_, err := scanSession(func(dest ...any) error { return sentinel })
	if !errors.Is(err, sentinel) {
		t.Errorf("err = %v, want wrapped sentinel", err)
	}
}