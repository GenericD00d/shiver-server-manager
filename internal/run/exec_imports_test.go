package run

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// execAllowed are the files that may start programs without this package,
// each for a reason AGENTS.md gives: they run as another user, or stream
// output as it comes.
var execAllowed = map[string]bool{
	"internal/run/run.go":                   true,
	"internal/ops/vacuum_linux.go":          true, // the manager itself, as a server's user
	"internal/sharkord/firststart_linux.go": true, // Sharkord, as its user, streaming
	"internal/web/jobs.go":                  true, // the manager itself, streaming each line
	"internal/web/server.go":                true, // the manager itself, for the web page's reads
	"internal/cli/cmd_instance.go":          true, // journalctl -f, streaming
}

// External programs run through this package, except in the files above.
func TestNoOtherFileImportsOSExec(t *testing.T) {
	repo, _ := filepath.Abs("../..")
	seen := map[string]bool{}
	err := filepath.WalkDir(repo, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == "node_modules" || strings.HasPrefix(d.Name(), ".")) {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), p, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(repo, p)
		rel = filepath.ToSlash(rel)
		for _, imp := range f.Imports {
			if path, _ := strconv.Unquote(imp.Path.Value); path == "os/exec" {
				seen[rel] = true
				if !execAllowed[rel] {
					t.Errorf("%s imports os/exec; run programs through internal/run, or add it to AGENTS.md's exceptions", rel)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for f := range execAllowed {
		if !seen[f] {
			t.Errorf("%s is allowed os/exec but doesn't use it; drop it from the list", f)
		}
	}
}
