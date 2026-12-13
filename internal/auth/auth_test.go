package auth

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type fakeAuth struct {
	password string
	calls    int
}

func (f *fakeAuth) Authenticate(_ string, p Prompter) error {
	f.calls++
	got, err := p.Hidden("Password: ")
	if err != nil {
		return err
	}
	if got != f.password {
		return ErrBadLogin
	}
	return nil
}

// answers replies to hidden prompts in order and records messages.
type answers struct {
	hidden []string
	infos  []string
}

func (a *answers) Hidden(string) (string, error) {
	if len(a.hidden) == 0 {
		return "", errors.New("no more answers")
	}
	s := a.hidden[0]
	a.hidden = a.hidden[1:]
	return s, nil
}
func (a *answers) Visible(m string) (string, error) { return a.Hidden(m) }
func (a *answers) Info(m string)                    { a.infos = append(a.infos, m) }
func (a *answers) Error(m string)                   { a.infos = append(a.infos, m) }

func admins(names ...string) func(string) (bool, error) {
	return func(u string) (bool, error) {
		for _, n := range names {
			if n == u {
				return true, nil
			}
		}
		return false, nil
	}
}

func TestLoginOutcomes(t *testing.T) {
	l := &Login{Auth: &fakeAuth{password: "pw"}, IsAdmin: admins("alice")}
	if err := l.Run("alice", &answers{hidden: []string{"pw"}}); err != nil {
		t.Fatalf("good login: %v", err)
	}
	if err := l.Run("alice", &answers{hidden: []string{"nope"}}); !errors.Is(err, ErrBadLogin) {
		t.Fatalf("wrong password: %v", err)
	}
	if err := l.Run("bob", &answers{hidden: []string{"pw"}}); !errors.Is(err, ErrNotAdmin) {
		t.Fatalf("outside the group: %v", err)
	}
	if err := l.Run("-rf", &answers{hidden: []string{"pw"}}); !errors.Is(err, ErrBadLogin) {
		t.Fatalf("bad username: %v", err)
	}
}

func TestThrottle(t *testing.T) {
	now := time.Date(2026, 11, 9, 12, 0, 0, 0, time.UTC)
	th := &Throttle{Path: filepath.Join(t.TempDir(), "logins.json"), Now: func() time.Time { return now }}
	fa := &fakeAuth{password: "pw"}
	l := &Login{Auth: fa, Throttle: th, IsAdmin: admins("alice")}

	for i := 0; i < MaxFailures; i++ {
		if err := l.Run("alice", &answers{hidden: []string{"bad"}}); !errors.Is(err, ErrBadLogin) {
			t.Fatalf("failure %d: %v", i, err)
		}
		now = now.Add(time.Minute)
	}
	// Paused now, even with the right password, and PAM isn't asked.
	calls := fa.calls
	var thr *ThrottledError
	if err := l.Run("alice", &answers{hidden: []string{"pw"}}); !errors.As(err, &thr) {
		t.Fatalf("got %v, want ThrottledError", err)
	}
	if fa.calls != calls {
		t.Fatal("PAM asked while paused")
	}
	// Another name isn't affected.
	if err := paused(th, "carol"); err != nil {
		t.Fatalf("other user paused: %v", err)
	}
	// Survives a new process (a fresh Throttle on the same file).
	th2 := &Throttle{Path: th.Path, Now: th.Now}
	if paused(th2, "alice") == nil {
		t.Fatal("pause lost between runs")
	}
	now = now.Add(PauseFor)
	if err := l.Run("alice", &answers{hidden: []string{"pw"}}); err != nil {
		t.Fatalf("after the pause: %v", err)
	}
	// Success clears the count.
	if err := l.Run("alice", &answers{hidden: []string{"bad"}}); !errors.Is(err, ErrBadLogin) {
		t.Fatal(err)
	}
	if paused(th, "alice") != nil {
		t.Fatal("one failure after a success paused the user")
	}
}

func TestThrottleWindow(t *testing.T) {
	now := time.Date(2026, 11, 9, 12, 0, 0, 0, time.UTC)
	th := &Throttle{Path: filepath.Join(t.TempDir(), "logins.json"), Now: func() time.Time { return now }}
	// Failures spread out over more than the window never pause.
	for i := 0; i < 10; i++ {
		if paused(th, "alice") != nil {
			t.Fatalf("paused after spread-out failure %d", i)
		}
		now = now.Add(4 * time.Minute)
	}
}

// paused tries one terminal attempt for user, returning the pause if any.
func paused(th *Throttle, user string) error {
	_, err := th.Begin(Key{Name: user, Max: MaxFailures})
	return err
}

func TestWebFailuresDontPauseTheTerminal(t *testing.T) {
	th := &Throttle{Path: filepath.Join(t.TempDir(), "logins.json")}
	web := &Login{Auth: &fakeAuth{password: "pw"}, Throttle: th, Client: "203.0.113.7", IsAdmin: admins("alice")}
	for range MaxFailures {
		_ = web.Run("alice", &answers{hidden: []string{"bad"}})
	}
	var thr *ThrottledError
	if err := web.Run("alice", &answers{hidden: []string{"pw"}}); !errors.As(err, &thr) {
		t.Fatalf("web client not paused: %v", err)
	}
	other := &Login{Auth: &fakeAuth{password: "pw"}, Throttle: th, Client: "198.51.100.1", IsAdmin: admins("alice")}
	if err := other.Run("alice", &answers{hidden: []string{"pw"}}); err != nil {
		t.Fatalf("another client paused: %v", err)
	}
	cli := &Login{Auth: &fakeAuth{password: "pw"}, Throttle: th, IsAdmin: admins("alice")}
	if err := cli.Run("alice", &answers{hidden: []string{"pw"}}); err != nil {
		t.Fatalf("terminal paused by web failures: %v", err)
	}
}

func TestClientLimitSpansUsernames(t *testing.T) {
	th := &Throttle{Path: filepath.Join(t.TempDir(), "logins.json")}
	fa := &fakeAuth{password: "pw"}
	l := &Login{Auth: fa, Throttle: th, Client: "203.0.113.7", IsAdmin: admins("alice")}
	for i := range MaxClientFailures {
		_ = l.Run(fmt.Sprintf("user%d", i), &answers{hidden: []string{"bad"}})
	}
	var thr *ThrottledError
	if err := l.Run("alice", &answers{hidden: []string{"pw"}}); !errors.As(err, &thr) {
		t.Fatalf("client not paused after trying %d names: %v", MaxClientFailures, err)
	}
}

func TestSuccessForgetsOnlyItsOwnClientAttempt(t *testing.T) {
	th := &Throttle{Path: filepath.Join(t.TempDir(), "logins.json")}
	l := &Login{Auth: &fakeAuth{password: "pw"}, Throttle: th, Client: "203.0.113.7", IsAdmin: admins("alice", "bob")}
	for i := range MaxClientFailures - 1 {
		_ = l.Run(fmt.Sprintf("user%d", i), &answers{hidden: []string{"bad"}})
	}
	// Logging in many times doesn't add up, and doesn't wipe the others' failures.
	for range 3 {
		if err := l.Run("bob", &answers{hidden: []string{"pw"}}); err != nil {
			t.Fatalf("good login: %v", err)
		}
	}
	_ = l.Run("mallory", &answers{hidden: []string{"bad"}})
	var thr *ThrottledError
	if err := l.Run("alice", &answers{hidden: []string{"pw"}}); !errors.As(err, &thr) {
		t.Fatalf("a success reset the client's failures: %v", err)
	}
}

func TestStaleKeysArePruned(t *testing.T) {
	now := time.Date(2026, 11, 9, 12, 0, 0, 0, time.UTC)
	th := &Throttle{Path: filepath.Join(t.TempDir(), "logins.json"), Now: func() time.Time { return now }}
	for i := range 50 {
		_ = paused(th, fmt.Sprintf("user%d", i))
	}
	now = now.Add(FailureWindow + time.Second)
	_ = paused(th, "alice")
	b, err := os.ReadFile(th.Path)
	if err != nil {
		t.Fatal(err)
	}
	var f failures
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	if len(f) != 1 || f["alice"] == nil {
		t.Fatalf("stale keys kept: %d keys", len(f))
	}
}

func TestKeysAreCapped(t *testing.T) {
	now := time.Date(2026, 11, 9, 12, 0, 0, 0, time.UTC)
	th := &Throttle{Now: func() time.Time { return now }}
	f := failures{}
	for i := range MaxKeys + 10 {
		f[fmt.Sprint(i)] = []time.Time{now.Add(time.Duration(i) * time.Millisecond)}
	}
	th.prune(f)
	if len(f) != MaxKeys || f["0"] != nil || f[fmt.Sprint(MaxKeys+9)] == nil {
		t.Fatalf("cap kept %d keys, or dropped the newest", len(f))
	}
}

func TestSessionIdle(t *testing.T) {
	now := time.Now()
	s := NewSession("alice", "alice", now)
	if s.Idle(now.Add(IdleTimeout - time.Second)) {
		t.Fatal("idle too early")
	}
	s.Touch(now.Add(5 * time.Minute))
	if s.Idle(now.Add(IdleTimeout)) {
		t.Fatal("Touch ignored")
	}
	if !s.Idle(now.Add(5*time.Minute + IdleTimeout)) {
		t.Fatal("never idle")
	}
}
