package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/GenericD00d/shiver-server-manager/internal/auth"
	"github.com/GenericD00d/shiver-server-manager/internal/paths"
)

// slowPAM always fails after a pause, and records the most calls at once.
type slowPAM struct {
	calls, now, peak atomic.Int32
	wait             time.Duration
}

func (s *slowPAM) Authenticate(string, auth.Prompter) error {
	s.calls.Add(1)
	n := s.now.Add(1)
	defer s.now.Add(-1)
	for p := s.peak.Load(); n > p && !s.peak.CompareAndSwap(p, n); p = s.peak.Load() {
	}
	time.Sleep(s.wait)
	return auth.ErrBadLogin
}

func postLogins(t *testing.T, srv *httptest.Server, n int, user func(i int) string) []int {
	t.Helper()
	codes := make([]int, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			b, _ := json.Marshal(map[string]string{"username": user(i), "password": "guess"})
			req, _ := http.NewRequest("POST", srv.URL+"/api/login", strings.NewReader(string(b)))
			req.Header.Set("X-Requested-By", paths.Cmd)
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Error(err)
				return
			}
			resp.Body.Close()
			codes[i] = resp.StatusCode
		}()
	}
	wg.Wait()
	return codes
}

// The page's one throttle holds under parallel guesses: no more reach PAM
// than serial guesses would get. They come in waves that fit the cap on
// logins at once, so only the throttle can stop them.
func TestParallelLoginsShareTheThrottle(t *testing.T) {
	pam := &slowPAM{wait: 50 * time.Millisecond}
	s := &Server{Sessions: NewSessions(), Auth: pam, IsAdmin: func(string) (bool, error) { return true, nil },
		Throttle: &auth.Throttle{Path: filepath.Join(t.TempDir(), "logins.json")}, LogFile: filepath.Join(t.TempDir(), "log")}
	srv := httptest.NewServer(s.Handler())
	defer srv.Close()
	for range 10 {
		postLogins(t, srv, MaxLogins, func(int) string { return "alice" })
	}
	if n := pam.calls.Load(); n > auth.MaxFailures {
		t.Fatalf("%d guesses reached PAM, want at most %d", n, auth.MaxFailures)
	}
}

// Many usernames at once never run more than MaxLogins password checks together.
func TestLoginsAtOnceAreCapped(t *testing.T) {
	pam := &slowPAM{wait: 200 * time.Millisecond}
	s := &Server{Sessions: NewSessions(), Auth: pam, IsAdmin: func(string) (bool, error) { return true, nil },
		LogFile: filepath.Join(t.TempDir(), "log")}
	srv := httptest.NewServer(s.Handler())
	defer srv.Close()
	codes := postLogins(t, srv, 20, func(i int) string { return "user" + string(rune('a'+i)) })
	if p := pam.peak.Load(); p > MaxLogins {
		t.Fatalf("%d password checks ran at once, want at most %d", p, MaxLogins)
	}
	busy := 0
	for _, c := range codes {
		if c == http.StatusTooManyRequests {
			busy++
		}
	}
	if busy == 0 {
		t.Fatal("no login was turned away while the slots were full")
	}
}

func TestClientAddr(t *testing.T) {
	for _, c := range []struct{ remote, xff, want string }{
		{"203.0.113.7:5000", "", "203.0.113.7"},
		{"203.0.113.7:5000", "198.51.100.1", "203.0.113.7"},          // not from Caddy: ignored
		{"127.0.0.1:5000", "198.51.100.1", "198.51.100.1"},           // from Caddy
		{"127.0.0.1:5000", "10.0.0.1, 198.51.100.1", "198.51.100.1"}, // a client's own entry is ignored
		{"127.0.0.1:5000", "not an address", "127.0.0.1"},            // garbage: the peer
		{"[2001:db8:1:2:3:4:5:6]:5000", "", "2001:db8:1:2::/64"},     // IPv6 by /64
		{"[::1]:5000", "2001:db8:1:2:aaaa::1", "2001:db8:1:2::/64"},  // forwarded IPv6
	} {
		r := httptest.NewRequest("POST", "/api/login", nil)
		r.RemoteAddr = c.remote
		if c.xff != "" {
			r.Header.Set("X-Forwarded-For", c.xff)
		}
		if got := clientAddr(r); got != c.want {
			t.Errorf("%s with %q: got %s, want %s", c.remote, c.xff, got, c.want)
		}
	}
}
