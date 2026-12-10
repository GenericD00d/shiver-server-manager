package auth

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/GenericD00d/shiver-server-manager/internal/fsutil"
)

const (
	MaxFailures   = 5
	FailureWindow = 15 * time.Minute
	PauseFor      = 5 * time.Minute
	// MaxClientFailures limits one web client across every username it tries.
	MaxClientFailures = 20
	// MaxKeys caps the file; the keys with the oldest attempts go first.
	MaxKeys = 10000
)

// Key is one count the throttle keeps: a username, or a web client.
type Key struct {
	Name string
	Max  int
	// Shared counts span several accounts, so a success forgets only its own
	// attempt instead of clearing the count.
	Shared bool
}

// Throttle refuses a key for PauseFor after Max attempts within FailureWindow.
// An attempt counts from the moment it starts, so attempts still waiting on
// PAM count too. Counts live in a root-only JSON file, shared by the CLI and
// the web page and locked across processes, so they survive between runs.
type Throttle struct {
	Path string
	Now  func() time.Time

	mu sync.Mutex
}

type failures map[string][]time.Time

func (t *Throttle) now() time.Time {
	if t.Now != nil {
		return t.Now()
	}
	return time.Now()
}

// update runs fn on the counts under both the process's and the file's lock,
// then prunes and saves them.
func (t *Throttle) update(fn func(f failures) bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	defer lockFile(t.Path + ".lock")()
	f := failures{}
	if b, err := os.ReadFile(t.Path); err == nil {
		_ = json.Unmarshal(b, &f) // a damaged file just resets the counts
	}
	if !fn(f) {
		return
	}
	t.prune(f)
	b, _ := json.Marshal(f)
	if err := fsutil.WriteFileAtomic(t.Path, b, 0o600, nil); err != nil {
		fmt.Fprintf(os.Stderr, "warning: can't save failed-login counts: %v\n", err)
	}
}

// prune drops attempts older than the window for every key, then the keys
// with the oldest last attempt while there are more than MaxKeys.
func (t *Throttle) prune(f failures) {
	cutoff := t.now().Add(-FailureWindow)
	for k, ts := range f {
		ts = slices.DeleteFunc(ts, func(x time.Time) bool { return !x.After(cutoff) })
		if len(ts) == 0 {
			delete(f, k)
		} else {
			f[k] = ts
		}
	}
	if len(f) <= MaxKeys {
		return
	}
	keys := make([]string, 0, len(f))
	for k := range f {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b string) int { return f[a][len(f[a])-1].Compare(f[b][len(f[b])-1]) })
	for _, k := range keys[:len(f)-MaxKeys] {
		delete(f, k)
	}
}

// Begin counts an attempt for every key, or returns a *ThrottledError, and
// counts nothing, while any key is paused. It returns the attempt's time,
// for Succeed.
func (t *Throttle) Begin(keys ...Key) (at time.Time, err error) {
	t.update(func(f failures) bool {
		at = t.now()
		cutoff := at.Add(-FailureWindow)
		for _, k := range keys {
			r := slices.DeleteFunc(slices.Clone(f[k.Name]), func(x time.Time) bool { return !x.After(cutoff) })
			if len(r) < k.Max {
				continue
			}
			if until := r[len(r)-1].Add(PauseFor); at.Before(until) {
				err = &ThrottledError{Until: until}
				return false
			}
		}
		for _, k := range keys {
			f[k.Name] = append(f[k.Name], at)
		}
		return true
	})
	return at, err
}

// Succeed clears each key's count, except that a shared key only forgets the
// attempt Begin counted at at.
func (t *Throttle) Succeed(at time.Time, keys ...Key) {
	t.update(func(f failures) bool {
		for _, k := range keys {
			if !k.Shared {
				delete(f, k.Name)
			} else if i := slices.IndexFunc(f[k.Name], at.Equal); i >= 0 {
				f[k.Name] = slices.Delete(f[k.Name], i, i+1)
			}
		}
		return true
	})
}
