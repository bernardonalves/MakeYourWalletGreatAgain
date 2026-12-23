package auth

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"time"
)

const (
	// freeAttempts is how many logins in a row may fail before a username waits.
	freeAttempts = 5
	firstWait    = time.Minute // doubles with each further failure
	maxWait      = time.Hour
	// forgetAfter is how long a username's failures are kept once its wait is over.
	forgetAfter = 15 * time.Minute
)

// TooManyAttemptsError is returned by Login while a username has to wait.
type TooManyAttemptsError struct{ RetryAfter time.Duration }

func (e *TooManyAttemptsError) Error() string {
	return fmt.Sprintf("too many failed logins; try again in %s", e.RetryAfter.Round(time.Second))
}

// ErrBusy is returned by Login when every password check slot is taken.
var ErrBusy = errors.New("too many logins at once")

// throttle slows down password guessing. Failures are counted per username, known
// or not, so a wait says nothing about whether the user exists. It lives in memory:
// a restart forgets the counts.
type throttle struct {
	mu     sync.Mutex
	fails  map[string]*failures
	pruned time.Time
	// slots bounds concurrent bcrypt checks, so a flood of logins can't take every CPU.
	slots chan struct{}
}

type failures struct {
	n    int
	last time.Time
}

func newThrottle() *throttle {
	return &throttle{fails: map[string]*failures{}, slots: make(chan struct{}, max(1, runtime.NumCPU()/2))}
}

// wait is how long after its last failure a username with n failures waits.
func wait(n int) time.Duration {
	if n < freeAttempts {
		return 0
	}
	d := firstWait
	for i := freeAttempts; i < n && d < maxWait; i++ {
		d *= 2
	}
	return min(d, maxWait)
}

// attempt counts a login for username as failed until succeeded says otherwise, so
// parallel guesses can't slip past the count. It refuses while the username waits.
func (t *throttle) attempt(username string, now time.Time) error {
	key := strings.ToLower(strings.TrimSpace(username))
	t.mu.Lock()
	defer t.mu.Unlock()
	if now.Sub(t.pruned) > time.Minute {
		for k, f := range t.fails {
			if now.Sub(f.last) > wait(f.n)+forgetAfter {
				delete(t.fails, k)
			}
		}
		t.pruned = now
	}
	f := t.fails[key]
	if f == nil || now.Sub(f.last) > wait(f.n)+forgetAfter {
		f = &failures{}
		t.fails[key] = f
	}
	if left := f.last.Add(wait(f.n)).Sub(now); left > 0 {
		return &TooManyAttemptsError{RetryAfter: left}
	}
	f.n++
	f.last = now
	return nil
}

func (t *throttle) succeeded(username string) {
	t.mu.Lock()
	delete(t.fails, strings.ToLower(strings.TrimSpace(username)))
	t.mu.Unlock()
}
