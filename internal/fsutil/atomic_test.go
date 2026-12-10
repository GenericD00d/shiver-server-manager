package fsutil

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestWriteFileAtomic(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "state.json")
	if err := WriteFileAtomic(p, []byte("one"), 0o600, nil); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); string(b) != "one" {
		t.Fatalf("%q", b)
	}
	if runtime.GOOS != "windows" {
		if fi, _ := os.Stat(p); fi.Mode().Perm() != 0o600 {
			t.Fatalf("mode %v", fi.Mode().Perm())
		}
		// The mode is set exactly, whatever the umask.
		if err := WriteFileAtomic(p, []byte("two"), 0o644, nil); err != nil {
			t.Fatal(err)
		}
		if fi, _ := os.Stat(p); fi.Mode().Perm() != 0o644 {
			t.Fatalf("mode %v", fi.Mode().Perm())
		}
	}
	if left, _ := filepath.Glob(filepath.Join(dir, ".state.json.tmp-*")); len(left) != 0 {
		t.Fatalf("temp files left: %v", left)
	}
}

// A failed write leaves the old content and no temp file.
func TestWriteFileAtomicFailureKeepsOldContent(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "state.json")
	if err := WriteFileAtomic(p, []byte("old"), 0o600, nil); err != nil {
		t.Fatal(err)
	}
	// Renaming over a folder fails after the temp file is written.
	folder := filepath.Join(dir, "folder")
	os.MkdirAll(filepath.Join(folder, "x"), 0o700)
	if err := WriteFileAtomic(folder, []byte("new"), 0o600, nil); err == nil {
		t.Fatal("replaced a non-empty folder")
	}
	if left, _ := filepath.Glob(filepath.Join(dir, ".folder.tmp-*")); len(left) != 0 {
		t.Fatalf("temp files left: %v", left)
	}
	if b, _ := os.ReadFile(p); string(b) != "old" {
		t.Fatalf("%q", b)
	}
}

// A symlink at the target is replaced, never written through.
func TestWriteFileAtomicReplacesSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "shadow")
	os.WriteFile(outside, []byte("secret"), 0o600)
	p := filepath.Join(dir, "state.json")
	if err := os.Symlink(outside, p); err != nil {
		t.Fatal(err)
	}
	if err := WriteFileAtomic(p, []byte("new"), 0o600, nil); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(outside); string(b) != "secret" {
		t.Fatalf("wrote through the link: %q", b)
	}
	if fi, _ := os.Lstat(p); fi.Mode()&os.ModeSymlink != 0 {
		t.Fatal("still a link")
	}
}

func TestMkdirAllModeIgnoresUmask(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no Unix modes on Windows")
	}
	p := filepath.Join(t.TempDir(), "a", "b")
	if err := MkdirAllMode(p, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{p, filepath.Dir(p)} {
		if fi, _ := os.Stat(d); fi.Mode().Perm() != 0o755 {
			t.Fatalf("%s: mode %v", d, fi.Mode().Perm())
		}
	}
	f := filepath.Join(t.TempDir(), "file")
	os.WriteFile(f, nil, 0o600)
	if MkdirAllMode(f, 0o755) == nil {
		t.Fatal("a file accepted as a folder")
	}
}
