package auth

import (
	"context"
	"errors"
	"strings"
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
	s.CreateUser(ctx, "me", "pw")
	s.CreateUser(ctx, "her", "pw")
	me, _ := s.UserByName(ctx, "Me")
	her, _ := s.UserByName(ctx, "her")
	if _, err := s.UserByName(ctx, "nobody"); err == nil {
		t.Fatal("unknown user found")
	}

	token, err := s.CreateAPIToken(ctx, me.ID, "iphone")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateAPIToken(ctx, me.ID, "iphone"); err == nil || !strings.Contains(err.Error(), "already a token") {
		t.Fatalf("duplicate name: %v", err)
	}
	hers, err := s.CreateAPIToken(ctx, her.ID, "iphone")
	if err != nil {
		t.Fatalf("same name for another user: %v", err)
	}
	if u, err := s.CheckAPIToken(ctx, token); err != nil || u != me {
		t.Fatalf("owner: %+v %v", u, err)
	}
	if u, _ := s.CheckAPIToken(ctx, hers); u != her {
		t.Fatalf("her token's owner: %+v", u)
	}
	if _, err := s.CheckAPIToken(ctx, token+"x"); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("bad token: got %v", err)
	}
	list, _ := s.ListAPITokens(ctx, me.ID)
	if len(list) != 1 || list[0].Name != "iphone" || list[0].LastUsedAt == "" || list[0].CreatedAt == "" {
		t.Fatalf("my tokens: %+v", list)
	}

	if err := s.RevokeAPIToken(ctx, her.ID, "nope"); !errors.Is(err, ErrTokenNotFound) {
		t.Fatalf("revoke unknown: got %v", err)
	}
	if err := s.RevokeAPIToken(ctx, me.ID, "iphone"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CheckAPIToken(ctx, token); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("revoked token: got %v", err)
	}
	if _, err := s.CheckAPIToken(ctx, hers); err != nil {
		t.Fatal("revoking my token revoked hers")
	}
}

func TestChangePassword(t *testing.T) {
	ctx := context.Background()
	s := New(db.OpenTest(t))
	if err := s.CreateUser(ctx, "bernardo", "old"); err != nil {
		t.Fatal(err)
	}
	phone, _, _ := s.Login(ctx, "bernardo", "old")
	laptop, _, _ := s.Login(ctx, "bernardo", "old")
	u, _ := s.SessionUser(ctx, laptop)

	if err := s.ChangePassword(ctx, u.ID, laptop, "wrong", "new"); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("wrong current password: %v", err)
	}
	if err := s.ChangePassword(ctx, u.ID, laptop, "old", ""); !errors.Is(err, ErrEmptyPassword) {
		t.Fatalf("empty new password: %v", err)
	}
	if _, err := s.SessionUser(ctx, phone); err != nil {
		t.Fatal("a failed change signed the phone out")
	}

	if err := s.ChangePassword(ctx, u.ID, laptop, "old", "new"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Login(ctx, "bernardo", "old"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("old password still works: %v", err)
	}
	if _, _, err := s.Login(ctx, "bernardo", "new"); err != nil {
		t.Fatalf("new password: %v", err)
	}
	if _, err := s.SessionUser(ctx, laptop); err != nil {
		t.Fatal("the session that changed the password was signed out")
	}
	if _, err := s.SessionUser(ctx, phone); !errors.Is(err, ErrNoSession) {
		t.Fatalf("other session still valid: %v", err)
	}
}
