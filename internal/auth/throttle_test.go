package auth

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"mwga/internal/db"
)

func throttled(t *testing.T) (*Service, *time.Time) {
	t.Helper()
	s := New(db.OpenTest(t))
	if err := s.CreateUser(context.Background(), "ana", "right password"); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	return s, &now
}

func login(s *Service, user, password string) error {
	_, _, err := s.Login(context.Background(), user, password)
	return err
}

func retryAfter(t *testing.T, err error) time.Duration {
	t.Helper()
	var tm *TooManyAttemptsError
	if !errors.As(err, &tm) {
		t.Fatalf("got %v, want TooManyAttemptsError", err)
	}
	return tm.RetryAfter
}

func TestLoginWaitsAfterFailures(t *testing.T) {
	s, now := throttled(t)
	for i := range freeAttempts {
		if err := login(s, "ana", "wrong"); !errors.Is(err, ErrInvalidCredentials) {
			t.Fatalf("attempt %d: %v", i+1, err)
		}
	}
	// Even the right password waits, so a wait reveals nothing about guesses.
	if d := retryAfter(t, login(s, "ana", "right password")); d != time.Minute {
		t.Fatalf("retry after %s, want 1m", d)
	}

	*now = now.Add(time.Minute)
	if err := login(s, "ana", "wrong"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("after the wait: %v", err)
	}
	if d := retryAfter(t, login(s, "ana", "right password")); d != 2*time.Minute {
		t.Fatalf("second wait %s, want 2m", d)
	}

	*now = now.Add(2 * time.Minute)
	if err := login(s, "ana", "right password"); err != nil {
		t.Fatalf("right password after the wait: %v", err)
	}
	// Success starts the count over.
	for range freeAttempts {
		login(s, "ana", "wrong")
	}
	if d := retryAfter(t, login(s, "ana", "wrong")); d != time.Minute {
		t.Fatalf("after success, wait %s, want 1m", d)
	}
}

func TestLoginWaitIsCapped(t *testing.T) {
	if wait(freeAttempts) != firstWait || wait(freeAttempts+1) != 2*firstWait {
		t.Fatalf("wait(5)=%s wait(6)=%s", wait(freeAttempts), wait(freeAttempts+1))
	}
	if wait(freeAttempts+20) != maxWait || wait(1000) != maxWait {
		t.Fatal("wait not capped at maxWait")
	}
}

// Unknown usernames wait the same way, and names match in any letter case, like logins.
func TestLoginThrottleNames(t *testing.T) {
	s, _ := throttled(t)
	for range freeAttempts {
		login(s, "nobody", "x")
	}
	retryAfter(t, login(s, "nobody", "x"))

	for range freeAttempts {
		login(s, " ANA ", "wrong")
	}
	retryAfter(t, login(s, "ana", "right password"))
}

func TestLoginForgetsOldFailures(t *testing.T) {
	s, now := throttled(t)
	for range freeAttempts - 1 {
		login(s, "ana", "wrong")
	}
	*now = now.Add(forgetAfter + 2*time.Minute)
	for i := range freeAttempts - 1 {
		if err := login(s, "ana", "wrong"); !errors.Is(err, ErrInvalidCredentials) {
			t.Fatalf("attempt %d after a quiet spell: %v", i+1, err)
		}
	}
	if n := len(s.throttle.fails); n != 1 {
		t.Fatalf("%d names tracked, want 1", n)
	}
}

func TestLoginBusy(t *testing.T) {
	s, _ := throttled(t)
	for range cap(s.throttle.slots) {
		s.throttle.slots <- struct{}{}
	}
	if err := login(s, "ana", "right password"); !errors.Is(err, ErrBusy) {
		t.Fatalf("got %v, want ErrBusy", err)
	}
	<-s.throttle.slots
	if err := login(s, "ana", "right password"); err != nil {
		t.Fatalf("with a free slot: %v", err)
	}
}

// Parallel guesses are counted as they start, so no more than freeAttempts reach
// the password check.
func TestLoginParallelGuesses(t *testing.T) {
	s, _ := throttled(t)
	var mu sync.Mutex
	got := map[string]int{}
	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() {
			err := login(s, "ana", "wrong")
			var tm *TooManyAttemptsError
			kind := "other: " + fmt.Sprint(err)
			switch {
			case errors.Is(err, ErrInvalidCredentials):
				kind = "checked"
			case errors.As(err, &tm):
				kind = "waited"
			case errors.Is(err, ErrBusy):
				kind = "busy"
			}
			mu.Lock()
			got[kind]++
			mu.Unlock()
		})
	}
	wg.Wait()
	if got["checked"] > freeAttempts || got["checked"]+got["waited"]+got["busy"] != 50 {
		t.Fatalf("outcomes: %v", got)
	}
}

// The current password asked for again (Change password, a new API token) gets 5
// wrong tries per user, then waits, apart from failed logins.
func TestCurrentPasswordWaitsAfterFailures(t *testing.T) {
	ctx := context.Background()
	s, now := throttled(t)
	session, _, _ := s.Login(ctx, "ana", "right password")
	ana, _ := s.UserByName(ctx, "ana")

	// Failed logins from outside keep the username waiting, not its signed-in owner.
	for range freeAttempts + 1 {
		login(s, "ana", "wrong")
	}
	retryAfter(t, login(s, "ana", "right password"))
	if _, err := s.CreateAPITokenWithPassword(ctx, ana.ID, "right password", "phone"); err != nil {
		t.Fatalf("token while the username waits: %v", err)
	}

	for i := range freeAttempts {
		var err error
		if i%2 == 0 {
			err = s.ChangePassword(ctx, ana.ID, session, "wrong", "a new password")
		} else {
			_, err = s.CreateAPITokenWithPassword(ctx, ana.ID, "wrong", "laptop")
		}
		if !errors.Is(err, ErrWrongPassword) {
			t.Fatalf("wrong password %d: %v", i+1, err)
		}
	}
	if d := retryAfter(t, s.ChangePassword(ctx, ana.ID, session, "right password", "a new password")); d != time.Minute {
		t.Fatalf("retry after %s, want 1m", d)
	}
	_, err := s.CreateAPITokenWithPassword(ctx, ana.ID, "right password", "laptop")
	retryAfter(t, err)

	*now = now.Add(time.Minute)
	if err := s.ChangePassword(ctx, ana.ID, session, "right password", "a new password"); err != nil {
		t.Fatalf("after the wait: %v", err)
	}

	for range cap(s.throttle.slots) {
		s.throttle.slots <- struct{}{}
	}
	if err := s.ChangePassword(ctx, ana.ID, session, "a new password", "another password"); !errors.Is(err, ErrBusy) {
		t.Fatalf("with every slot taken: %v", err)
	}
}
