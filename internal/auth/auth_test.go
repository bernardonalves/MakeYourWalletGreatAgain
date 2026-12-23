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
	if err := s.CreateUser(ctx, "bernardo", "secret secret"); err != nil {
		t.Fatal(err)
	}

	if _, _, err := s.Login(ctx, "bernardo", "wrong"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("wrong password: got %v", err)
	}
	if _, _, err := s.Login(ctx, "nobody", "secret secret"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("unknown user: got %v", err)
	}

	token, _, err := s.Login(ctx, "Bernardo", "secret secret")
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
	s.CreateUser(ctx, "u", "u's password")
	token, _, err := s.Login(ctx, "u", "u's password")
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
	s.CreateUser(ctx, "me", "correct horse")
	s.CreateUser(ctx, "her", "correct horse")
	me, _ := s.UserByName(ctx, "Me")
	her, _ := s.UserByName(ctx, "her")
	if _, err := s.UserByName(ctx, "nobody"); err == nil {
		t.Fatal("unknown user found")
	}

	token, err := s.CreateAPIToken(ctx, me.ID, "iphone")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateAPIToken(ctx, me.ID, " iphone "); !errors.Is(err, ErrTokenExists) {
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

func TestCreateAPITokenWithPassword(t *testing.T) {
	ctx := context.Background()
	s := New(db.OpenTest(t))
	s.CreateUser(ctx, "me", "correct horse")
	me, _ := s.UserByName(ctx, "me")

	for name, c := range map[string]struct {
		password, token string
		want            error
	}{
		"wrong password": {"nope", "phone", ErrWrongPassword},
		"empty name":     {"correct horse", "   ", ErrTokenNameEmpty},
		"long name":      {"correct horse", strings.Repeat("x", 65), ErrTokenNameTooLong},
	} {
		if _, err := s.CreateAPITokenWithPassword(ctx, me.ID, c.password, c.token); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
	if list, _ := s.ListAPITokens(ctx, me.ID); len(list) != 0 {
		t.Fatalf("a failed create left tokens: %+v", list)
	}

	token, err := s.CreateAPITokenWithPassword(ctx, me.ID, "correct horse", strings.Repeat("x", 64))
	if err != nil {
		t.Fatal(err)
	}
	if u, err := s.CheckAPIToken(ctx, token); err != nil || u.ID != me.ID {
		t.Fatalf("new token's owner: %+v %v", u, err)
	}
}

func TestChangePassword(t *testing.T) {
	ctx := context.Background()
	s := New(db.OpenTest(t))
	if err := s.CreateUser(ctx, "bernardo", "old password"); err != nil {
		t.Fatal(err)
	}
	phone, _, _ := s.Login(ctx, "bernardo", "old password")
	laptop, _, _ := s.Login(ctx, "bernardo", "old password")
	u, _ := s.SessionUser(ctx, laptop)

	if err := s.ChangePassword(ctx, u.ID, laptop, "wrong", "new password"); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("wrong current password: %v", err)
	}
	if err := s.ChangePassword(ctx, u.ID, laptop, "old password", "short"); !errors.Is(err, ErrPasswordTooShort) {
		t.Fatalf("short new password: %v", err)
	}
	if _, err := s.SessionUser(ctx, phone); err != nil {
		t.Fatal("a failed change signed the phone out")
	}

	if err := s.ChangePassword(ctx, u.ID, laptop, "old password", "new password"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Login(ctx, "bernardo", "old password"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("old password still works: %v", err)
	}
	if _, _, err := s.Login(ctx, "bernardo", "new password"); err != nil {
		t.Fatalf("new password: %v", err)
	}
	if _, err := s.SessionUser(ctx, laptop); err != nil {
		t.Fatal("the session that changed the password was signed out")
	}
	if _, err := s.SessionUser(ctx, phone); !errors.Is(err, ErrNoSession) {
		t.Fatalf("other session still valid: %v", err)
	}
}

func TestHouseholdUsers(t *testing.T) {
	ctx := context.Background()
	s := New(db.OpenTest(t))
	if err := s.CreateUser(ctx, "me", "correct horse"); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateUser(ctx, "ME", "correct horse"); !errors.Is(err, ErrUserExists) {
		t.Fatalf("duplicate user: %v", err)
	}
	pw, err := s.AddUser(ctx, "her")
	if err != nil || len(pw) != 16 {
		t.Fatalf("add user: %q %v", pw, err)
	}
	if _, err := s.AddUser(ctx, " "); !errors.Is(err, ErrEmptyUsername) {
		t.Fatalf("empty username: %v", err)
	}
	users, _ := s.ListUsers(ctx)
	if len(users) != 2 || !users[0].Admin || users[1].Admin || !users[1].Active || users[1].Username != "her" {
		t.Fatalf("users: %+v", users)
	}
	admin, her := users[0], users[1]

	session, _, err := s.Login(ctx, "her", pw)
	if err != nil {
		t.Fatalf("login with the new password: %v", err)
	}
	token, _ := s.CreateAPIToken(ctx, her.ID, "phone")

	// Reset: new password, sessions gone, tokens kept.
	pw2, err := s.ResetPassword(ctx, her.ID, false)
	if err != nil || pw2 == pw {
		t.Fatalf("reset: %q %v", pw2, err)
	}
	if _, err := s.SessionUser(ctx, session); !errors.Is(err, ErrNoSession) {
		t.Fatalf("session after reset: %v", err)
	}
	if _, _, err := s.Login(ctx, "her", pw); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatal("old password works after reset")
	}
	if _, err := s.CheckAPIToken(ctx, token); err != nil {
		t.Fatalf("token after reset: %v", err)
	}

	// Deactivate: no login, no sessions, no tokens; activate brings back login and tokens.
	session, _, _ = s.Login(ctx, "her", pw2)
	if err := s.SetActive(ctx, her.ID, false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SessionUser(ctx, session); !errors.Is(err, ErrNoSession) {
		t.Fatalf("session after deactivate: %v", err)
	}
	if _, _, err := s.Login(ctx, "her", pw2); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("login while deactivated: %v", err)
	}
	if _, err := s.CheckAPIToken(ctx, token); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("token while deactivated: %v", err)
	}
	if err := s.SetActive(ctx, her.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Login(ctx, "her", pw2); err != nil {
		t.Fatalf("login after activate: %v", err)
	}
	if _, err := s.CheckAPIToken(ctx, token); err != nil {
		t.Fatalf("token after activate: %v", err)
	}

	if err := s.RenameUser(ctx, her.ID, "Me"); !errors.Is(err, ErrUserExists) {
		t.Fatalf("rename to a taken name: %v", err)
	}
	if err := s.RenameUser(ctx, her.ID, "ana"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Login(ctx, "ana", pw2); err != nil {
		t.Fatalf("login with the new name: %v", err)
	}

	// The admin's own account is off limits here.
	for name, err := range map[string]error{
		"rename":     s.RenameUser(ctx, admin.ID, "boss"),
		"deactivate": s.SetActive(ctx, admin.ID, false),
		"reset":      func() error { _, err := s.ResetPassword(ctx, admin.ID, true); return err }(),
	} {
		if !errors.Is(err, ErrAdminProtected) {
			t.Errorf("%s the admin: %v", name, err)
		}
	}
	if err := s.SetActive(ctx, 999, false); !errors.Is(err, ErrNoSuchUser) {
		t.Fatalf("unknown user: %v", err)
	}
}

func TestRenameByName(t *testing.T) {
	ctx := context.Background()
	s := New(db.OpenTest(t))
	if err := s.CreateUser(ctx, "bernardo", "secret secret"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddUser(ctx, "ana"); err != nil {
		t.Fatal(err)
	}
	session, _, err := s.Login(ctx, "bernardo", "secret secret")
	if err != nil {
		t.Fatal(err)
	}
	token, err := s.CreateAPIToken(ctx, 1, "phone")
	if err != nil {
		t.Fatal(err)
	}

	// The admin can be renamed here, and a change of case is only how it shows.
	if err := s.RenameByName(ctx, "bernardo", "Bernardo"); err != nil {
		t.Fatal(err)
	}
	if u, err := s.SessionUser(ctx, session); err != nil || u.Username != "Bernardo" || !u.Admin {
		t.Fatalf("session after rename: %+v %v", u, err)
	}
	if u, err := s.CheckAPIToken(ctx, token); err != nil || u.Username != "Bernardo" {
		t.Fatalf("token after rename: %+v %v", u, err)
	}
	for _, typed := range []string{"bernardo", "Bernardo", "BERNARDO"} {
		if _, _, err := s.Login(ctx, typed, "secret secret"); err != nil {
			t.Errorf("login as %q: %v", typed, err)
		}
	}

	for name, c := range map[string]struct {
		old, new string
		want     string
	}{
		"unknown user": {"nobody", "x", `no user named "nobody"`},
		"taken name":   {"ana", "BERNARDO", ErrUserExists.Error()},
		"empty name":   {"ana", "  ", ErrEmptyUsername.Error()},
	} {
		if err := s.RenameByName(ctx, c.old, c.new); err == nil || err.Error() != c.want {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}
}

func TestPasswordRule(t *testing.T) {
	for p, want := range map[string]error{
		"":                           ErrPasswordTooShort,
		"eleven char":                ErrPasswordTooShort,
		"twelve chars":               nil,
		strings.Repeat("\u00e9", 11): ErrPasswordTooShort, // 22 bytes, but 11 characters
		strings.Repeat("\u00e9", 12): nil,
		strings.Repeat("x", 72):      nil,
		strings.Repeat("x", 73):      ErrPasswordTooLong,
		strings.Repeat("\u00e9", 37): ErrPasswordTooLong, // 37 characters, but 74 bytes
		randomPassword():             nil,
	} {
		if err := checkPassword(p); !errors.Is(err, want) {
			t.Errorf("%q: got %v, want %v", p, err, want)
		}
	}
	if err := New(db.OpenTest(t)).CreateUser(context.Background(), "me", "short"); !errors.Is(err, ErrPasswordTooShort) {
		t.Fatalf("create with a short password: %v", err)
	}
}

// A reset can also revoke the user's API tokens, and only theirs.
func TestResetRevokesTokens(t *testing.T) {
	ctx := context.Background()
	s := New(db.OpenTest(t))
	if err := s.CreateUser(ctx, "me", "correct horse"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddUser(ctx, "her"); err != nil {
		t.Fatal(err)
	}
	me, _ := s.UserByName(ctx, "me")
	her, _ := s.UserByName(ctx, "her")
	phone, _ := s.CreateAPIToken(ctx, her.ID, "phone")
	laptop, _ := s.CreateAPIToken(ctx, her.ID, "laptop")
	mine, _ := s.CreateAPIToken(ctx, me.ID, "phone")
	if _, err := s.ResetPassword(ctx, her.ID, true); err != nil {
		t.Fatal(err)
	}
	for _, token := range []string{phone, laptop} {
		if _, err := s.CheckAPIToken(ctx, token); !errors.Is(err, ErrInvalidToken) {
			t.Fatalf("her token after reset: %v", err)
		}
	}
	if _, err := s.CheckAPIToken(ctx, mine); err != nil {
		t.Fatalf("another user's token after her reset: %v", err)
	}
}
