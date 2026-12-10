//go:build unix

package auth

import (
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

// lockFile takes an exclusive flock on path, waiting for it, and returns the
// unlock. The CLI and the web page both change the counts file.
func lockFile(path string) func() {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err == nil {
		err = unix.Flock(int(f.Fd()), unix.LOCK_EX)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "warning: can't lock the failed-login counts: %v\n", err)
		if f != nil {
			f.Close()
		}
		return func() {}
	}
	return func() { f.Close() } // closing releases the lock
}
