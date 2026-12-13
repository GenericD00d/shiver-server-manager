//go:build linux

package sysenv

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// Setup keeps only what the manager needs from a hostile environment.
func TestSetupReplacesTheEnvironment(t *testing.T) {
	env := os.Environ()
	old := unix.Umask(0o022)
	t.Cleanup(func() {
		unix.Umask(old)
		os.Clearenv()
		for _, kv := range env {
			k, v, _ := strings.Cut(kv, "=")
			os.Setenv(k, v)
		}
	})
	for k, v := range map[string]string{"PATH": "/tmp", "LD_LIBRARY_PATH": "/tmp", "LD_PRELOAD": "/tmp/x.so",
		"HOME": "/home/mallory", "EDITOR": "/tmp/ed", "SUDO_USER": "alice", "TERM": "xterm", "NO_COLOR": ""} {
		os.Setenv(k, v)
	}
	info := Setup()
	if info.SudoUser != "alice" || info.Term != "xterm" || !info.NoColor {
		t.Fatalf("captured %+v", info)
	}
	want := map[string]string{"PATH": "/usr/sbin:/usr/bin:/sbin:/bin", "LC_ALL": "C", "LANG": "C.UTF-8", "TERM": "xterm", "NO_COLOR": "1"}
	got := map[string]string{}
	for _, kv := range os.Environ() {
		k, v, _ := strings.Cut(kv, "=")
		got[k] = v
	}
	if len(got) != len(want) {
		t.Fatalf("environment %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s=%q, want %q", k, got[k], v)
		}
	}
	if m := unix.Umask(0o077); m != 0o077 {
		t.Fatalf("umask %o, want 077", m)
	}
}

func TestCheckPathsRefusesWritableOrForeign(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing")
	if err := checkPaths(missing); err != nil {
		t.Fatalf("a missing folder refused: %v", err)
	}
	groupWritable := filepath.Join(dir, "group")
	os.Mkdir(groupWritable, 0o700)
	os.Chmod(groupWritable, 0o770)
	if checkPaths(groupWritable) == nil {
		t.Fatal("a group-writable folder accepted")
	}
	safe := filepath.Join(dir, "safe")
	os.Mkdir(safe, 0o700)
	os.Chmod(safe, 0o755)
	err := checkPaths(safe)
	switch {
	case os.Geteuid() == 0 && err != nil:
		t.Fatalf("a root-owned 755 folder refused: %v", err)
	case os.Geteuid() != 0 && err == nil:
		t.Fatal("a folder owned by another user than root accepted")
	}
	if os.Geteuid() == 0 {
		os.Chown(safe, 65534, 65534)
		if checkPaths(safe) == nil {
			t.Fatal("a folder owned by nobody accepted")
		}
	}
}
