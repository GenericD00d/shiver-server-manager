package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"runtime"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func execute(args ...string) (code int, stdout, stderr string) {
	var out, errb bytes.Buffer
	app := &App{Version: "1.2.3", Out: &out, Err: &errb}
	code = app.Execute(args)
	return code, out.String(), errb.String()
}

func TestVersion(t *testing.T) {
	code, out, _ := execute("version")
	if code != ExitOK || !strings.HasPrefix(out, "shiver-server-manager 1.2.3 (") {
		t.Fatalf("code %d, out %q", code, out)
	}
}

func TestVersionJSON(t *testing.T) {
	code, out, _ := execute("version", "--json")
	var got map[string]string
	if code != ExitOK || json.Unmarshal([]byte(out), &got) != nil || got["version"] != "1.2.3" || got["arch"] != runtime.GOARCH {
		t.Fatalf("code %d, out %q", code, out)
	}
}

func TestUsageErrorsExit2(t *testing.T) {
	for _, args := range [][]string{
		{"no-such-command"},
		{"version", "--no-such-flag"},
		{"version", "extra"},
		{"instance", "show"},
		{"restore", "only-one"},
	} {
		if code, _, errOut := execute(args...); code != ExitUsage {
			t.Errorf("%v: code %d, want %d (%s)", args, code, ExitUsage, errOut)
		}
	}
}

func TestEveryGuideCommandExists(t *testing.T) {
	app := &App{}
	root := app.newRoot()
	for _, path := range []string{
		"setup", "instance list", "instance versions", "instance show", "instance create", "instance start", "instance stop",
		"instance restart", "instance logs", "instance set", "instance update", "instance move", "instance delete",
		"token show", "token save", "shiver status", "shiver install", "shiver update",
		"cert status", "cert switch", "cert retry", "cert root", "backup", "restore", "export", "import",
		"storage list", "storage add", "storage mount", "storage remove", "storage default",
		"firewall status", "firewall repair", "vault unlock", "vault change-passphrase", "vault recover",
		"admins list", "admins add", "admins remove", "health", "repair", "version",
	} {
		c, rest, err := root.Find(strings.Fields(path))
		if err != nil || len(rest) != 0 || c.CommandPath() != "shiver-server-manager "+path {
			t.Errorf("%q: missing (found %q, rest %v, err %v)", path, c.CommandPath(), rest, err)
		}
	}
}

func TestNonLinuxOrNonRootRefused(t *testing.T) {
	if runtime.GOOS == "linux" && os.Geteuid() == 0 {
		t.Skip("running as root, so the command isn't refused")
	}
	code, _, errOut := execute("instance", "list")
	if code != ExitError {
		t.Fatalf("code %d (%s)", code, errOut)
	}
	if runtime.GOOS != "linux" && !strings.Contains(errOut, "only runs on Linux") {
		t.Fatalf("stderr %q", errOut)
	}
}

// Every command logs in before it runs, except the few named here, so a new
// command can't forget to. AGENTS.md names the same ones.
func TestEveryCommandLogsIn(t *testing.T) {
	exempt := map[string]string{
		"version": "no root", "help": "no root", "completion": "no root",
		"internal-vacuum": "no root", "internal-enable-plugins": "no root", "internal-set-token": "no root",
		"": "own login", "web serve": "own login",
	}
	root := (&App{}).newRoot()
	root.InitDefaultHelpCmd()
	root.InitDefaultCompletionCmd()
	seen := map[string]bool{}
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		p := cmdPath(c)
		seen[p] = true
		want, ok := exempt[p]
		if strings.HasPrefix(p, "completion ") {
			want, ok = "no root", true
		}
		switch {
		case !ok && !loginNeeded(c):
			t.Errorf("%q skips the login", p)
		case ok && want == "no root" && rootNeeded(c):
			t.Errorf("%q should run without root", p)
		case ok && want == "own login" && (!rootNeeded(c) || loginNeeded(c)):
			t.Errorf("%q should need root and log in its own way", p)
		}
		for _, sub := range c.Commands() {
			walk(sub)
		}
	}
	walk(root)
	for p := range exempt {
		if !seen[p] {
			t.Errorf("exempt command %q doesn't exist", p)
		}
	}
	for p := range noRootNeeded {
		if !seen[p] && !strings.HasPrefix(p, "__complete") {
			t.Errorf("noRootNeeded names %q, which doesn't exist", p)
		}
	}
}
