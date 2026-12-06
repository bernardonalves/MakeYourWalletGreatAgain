package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	"mwga/internal/db"
)

func TestLoginSessionLogout(t *testing.T) {
	ctx := context.Background()
	s := New(db.OpenTest(t))
	if err := s.CreateUser(ctx, "bernardo", "secret"); err != nil {
		t.Fatal(err)
	}

	if _, _, err := s.Login(ctx, "bernardo", "wrong"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("wrong password: got %v", err)
	}
	if _, _, err := s.Login(ctx, "nobody", "secret"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("unknown user: got %v", err)
	}

	token, _, err := s.Login(ctx, "Bernardo", "secret")
	if err != nil {
		t.Fatal(err)
	}
	u, err := s.SessionUser(ctx, token)
	if err != nil || u.Username != "bernardo" {
		t.Fatalf("session user: %+v %v", u, err)
	}

	if err := s.Logout(ctx, token); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SessionUser(ctx, token); !errors.Is(err, ErrNoSession) {
		t.Fatalf("after logout: got %v", err)
	}
}

func TestSessionExpires(t *testing.T) {
	ctx := context.Background()
	s := New(db.OpenTest(t))
	s.CreateUser(ctx, "u", "p")
	token, _, err := s.Login(ctx, "u", "p")
	if err != nil {
		t.Fatal(err)
	}
	s.now = func() time.Time { return time.Now().Add(SessionTTL + time.Minute) }
	if _, err := s.SessionUser(ctx, token); !errors.Is(err, ErrNoSession) {
		t.Fatalf("expired session: got %v", err)
	}
}

func TestAPITokens(t *testing.T) {
	ctx := context.Background()
	s := New(db.OpenTest(t))
	token, err := s.CreateAPIToken(ctx, "iphone")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.CheckAPIToken(ctx, token); err != nil {
		t.Fatal(err)
	}
	if err := s.CheckAPIToken(ctx, token+"x"); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("bad token: got %v", err)
	}
	if err := s.RevokeAPIToken(ctx, "iphone"); err != nil {
		t.Fatal(err)
	}
	if err := s.CheckAPIToken(ctx, token); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("revoked token: got %v", err)
	}
	if err := s.RevokeAPIToken(ctx, "iphone"); !errors.Is(err, ErrTokenNotFound) {
		t.Fatalf("revoke twice: got %v", err)
	}
}
