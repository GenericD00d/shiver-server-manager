package auth

import (
	"errors"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// slowFail always fails after a pause, like PAM after a wrong password.
type slowFail struct{ calls atomic.Int32 }

func (s *slowFail) Authenticate(string, Prompter) error {
	s.calls.Add(1)
	time.Sleep(50 * time.Millisecond)
	return ErrBadLogin
}

// Attempts still in flight count towards the limit, so parallel guesses get
// no more tries than serial ones.
func TestThrottleHoldsUnderParallelAttempts(t *testing.T) {
	fa := &slowFail{}
	l := &Login{Auth: fa, Throttle: &Throttle{Path: filepath.Join(t.TempDir(), "logins.json")}, IsAdmin: admins("alice")}
	var wg sync.WaitGroup
	for range 50 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = l.Run("alice", &answers{hidden: []string{"bad"}})
		}()
	}
	wg.Wait()
	if n := fa.calls.Load(); n > MaxFailures {
		t.Fatalf("%d attempts reached PAM, want at most %d", n, MaxFailures)
	}
	var thr *ThrottledError
	if err := l.Run("alice", &answers{hidden: []string{"bad"}}); !errors.As(err, &thr) {
		t.Fatalf("after the burst: %v, want a pause", err)
	}
}
