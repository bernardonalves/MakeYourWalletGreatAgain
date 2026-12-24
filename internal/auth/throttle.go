package auth

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"runtime"
	"strconv"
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
	fails  map[throttleKey]*failures
	pruned time.Time
	// slots bounds concurrent bcrypt checks, so a flood of logins can't take every CPU.
	slots chan struct{}
}

// throttleKey is a hash of what is counted, so a name of any length, and a typed
// username can be 1 MB, takes the same few bytes for as long as it is remembered.
type throttleKey [sha256.Size]byte

// nameKey files failed logins under the username as logins match it: trimmed, in
// any letter case.
func nameKey(username string) throttleKey {
	return sha256.Sum256([]byte("name:" + strings.ToLower(strings.TrimSpace(username))))
}

// idKey files wrong current passwords under the signed-in user, apart from failed
// logins: someone outside who keeps a username waiting can't keep its owner from
// changing the password.
func idKey(userID int64) throttleKey {
	return sha256.Sum256([]byte("user:" + strconv.FormatInt(userID, 10)))
}

type failures struct {
	n    int
	last time.Time
}

func newThrottle() *throttle {
	return &throttle{fails: map[throttleKey]*failures{}, slots: make(chan struct{}, max(1, runtime.NumCPU()/2))}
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

// attempt counts a try for key as failed until succeeded says otherwise, so
// parallel guesses can't slip past the count. It refuses while the key waits.
func (t *throttle) attempt(key throttleKey, now time.Time) error {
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

func (t *throttle) succeeded(key throttleKey) {
	t.mu.Lock()
	delete(t.fails, key)
	t.mu.Unlock()
}
