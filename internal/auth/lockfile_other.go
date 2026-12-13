//go:build !unix

package auth

// lockFile is a development stand-in: the manager only runs on Linux, where
// the in-process mutex is joined by a real flock.
func lockFile(string) func() { return func() {} }
