package ops

import (
	"context"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/GenericD00d/shiver-server-manager/internal/fsutil"
	"github.com/GenericD00d/shiver-server-manager/internal/osuser"
	"github.com/GenericD00d/shiver-server-manager/internal/plugins"
	"github.com/GenericD00d/shiver-server-manager/internal/run"
	"github.com/GenericD00d/shiver-server-manager/internal/sharkord"
	"github.com/GenericD00d/shiver-server-manager/internal/state"
	"github.com/GenericD00d/shiver-server-manager/internal/systemd"
)

// ShiverStatus is an instance's installed Shiver next to the latest.
type ShiverStatus struct {
	Instance  string `json:"instance"`
	Installed string `json:"installed,omitempty"`
	Latest    string `json:"latest,omitempty"`
	// Switches: "on", "plugins off", "shiver off", or "" when unknown.
	Switches string `json:"switches,omitempty"`
}

func (s *Sys) ShiverStatus(ctx context.Context, id string, latest string) ShiverStatus {
	inst := s.St.Instances[id]
	st := ShiverStatus{Instance: id, Latest: latest}
	if m, ok := plugins.Installed(inst.DataPath); ok {
		st.Installed = m.Version
		st.Switches = s.pluginSwitches(ctx, inst.HTTPPort)
	}
	return st
}

// pluginSwitches asks Sharkord whether Shiver's client bundle is served:
// 200 when both switches are on, 403 while plugins are off, 404 while
// Shiver is.
func (s *Sys) pluginSwitches(ctx context.Context, port int) string {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("http://127.0.0.1:%d/plugin-bundle/%s/client/index.js", port, plugins.ID), nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return ""
	}
	resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
		return "on"
	case http.StatusForbidden:
		return "plugins off"
	case http.StatusNotFound:
		return "shiver off"
	}
	return ""
}

// InstallShiver installs or updates the Shiver plugin on one instance:
// download and check it, back up, swap the folder in while stopped, switch
// plugins on (first install, tested versions only), start, and confirm
// Sharkord logged it as loaded; otherwise the old copy goes back.
func (s *Sys) InstallShiver(ctx context.Context, id string) (string, error) {
	inst, err := s.requireUnlocked(ctx, id)
	if err != nil {
		return "", err
	}
	tested := sharkord.FactsFor(inst.SharkordVersion)
	rel, err := s.Shiver.Latest(ctx)
	if err != nil {
		return "", err
	}
	current, hadOld := plugins.Installed(inst.DataPath)
	if hadOld && current.Version == rel.PluginVersion() {
		return "", fmt.Errorf("%s already has Shiver %s, the latest", id, current.Version)
	}
	zb, err := s.Shiver.Download(ctx, rel)
	if err != nil {
		return "", err
	}
	staging, err := s.stagingDir(id, "plugin")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(staging)
	root, m, err := plugins.Unpack(zb, staging)
	if err != nil {
		return "", err
	}
	if err := m.Check(); err != nil {
		return "", err
	}
	return s.swapPlugin(ctx, id, inst, tested, staging, root, m)
}

// InstallPluginFile installs any plugin from a .zip or .tar(.gz/.zst) file
// on one instance, the same way as Shiver: check it, back up, swap it in,
// and put the previous copy back if Sharkord can't load it. It returns the
// plugin's manifest and a note for the admin.
func (s *Sys) InstallPluginFile(ctx context.Context, id, file string) (plugins.Manifest, string, error) {
	inst, err := s.requireUnlocked(ctx, id)
	if err != nil {
		return plugins.Manifest{}, "", err
	}
	tested := sharkord.FactsFor(inst.SharkordVersion)
	staging, err := s.stagingDir(id, "plugin")
	if err != nil {
		return plugins.Manifest{}, "", err
	}
	defer os.RemoveAll(staging)
	root, m, err := plugins.UnpackFile(file, staging)
	if err != nil {
		return m, "", err
	}
	if err := m.Valid(); err != nil {
		return m, "", err
	}
	note, err := s.swapPlugin(ctx, id, inst, tested, staging, root, m)
	return m, note, err
}

// PluginProblem is an installed plugin the instance's Sharkord won't load.
type PluginProblem struct {
	Plugin  string `json:"plugin"`
	Message string `json:"message"`
}

// IncompatiblePlugins lists the plugins installed on an instance that were
// built for another plugin SDK than its Sharkord's. Sharkord refuses them at
// load and starts without them, so a server updated across an SDK change,
// or given data from an older one, is healthy but missing its plugins. It says
// nothing about a Sharkord that wasn't checked by hand, whose SDK is a guess.
func (s *Sys) IncompatiblePlugins(id string) []PluginProblem {
	inst, ok := s.St.Instances[id]
	if !ok {
		return nil
	}
	checked, ok := sharkord.FindTested(inst.SharkordVersion)
	if !ok {
		return nil
	}
	var out []PluginProblem
	for _, m := range plugins.List(inst.DataPath) {
		if p := m.SDKProblem(checked.PluginSDK); p != "" {
			out = append(out, PluginProblem{Plugin: m.ID, Message: fmt.Sprintf("%s runs Sharkord %s, which won't load %s; %s", id, inst.SharkordVersion, m.ID, p)})
		}
	}
	return out
}

// Plugins lists the plugins installed on an instance.
func (s *Sys) Plugins(id string) ([]plugins.Manifest, error) {
	inst, err := s.Instance(id)
	if err != nil {
		return nil, err
	}
	return plugins.List(inst.DataPath), nil
}

// staged is one plugin unpacked in a staging folder, ready to swap in.
type staged struct {
	root string
	m    plugins.Manifest
}

// swapPlugin swaps in one plugin; see swapPlugins.
func (s *Sys) swapPlugin(ctx context.Context, id string, inst *state.Instance, tested sharkord.TestedVersion, staging, root string, m plugins.Manifest) (string, error) {
	notes, err := s.swapPlugins(ctx, id, inst, tested, staging, []staged{{root, m}})
	return strings.Join(notes, "; "), err
}

// swapPlugins backs up once, swaps every unpacked plugin in while the
// server is stopped, switches plugins on (first install, tested versions
// only), starts once, and confirms Sharkord logged each as loaded;
// otherwise every previous copy goes back. One stop and start for the lot
// matters: each restart reloads every plugin and voice runtime.
func (s *Sys) swapPlugins(ctx context.Context, id string, inst *state.Instance, tested sharkord.TestedVersion, staging string, all []staged) ([]string, error) {
	s.emit(Event{Instance: id, Step: "backup", Status: "run"})
	if _, err := s.Backup(ctx, id); err != nil {
		return nil, err
	}
	unit := systemd.Unit(id)
	if err := s.Systemd.Stop(ctx, unit); err != nil {
		return nil, err
	}
	uid, gid, err := s.UserIDs(osuser.InstanceUser(id))
	if err != nil {
		return nil, err
	}
	pluginsDir := filepath.Join(inst.DataPath, "plugins")
	if err := os.MkdirAll(pluginsDir, 0o700); err != nil {
		return nil, err
	}
	if err := s.Chown(pluginsDir, uid, gid); err != nil {
		return nil, err
	}
	data, err := os.OpenRoot(inst.DataPath)
	if err != nil {
		return nil, err
	}
	defer data.Close()

	// swapped are the plugins moved in so far, which putBack undoes.
	type swap struct {
		m              plugins.Manifest
		name, target   string
		old            string
		hadOld         bool
		currentVersion string
		noted          bool // the admin was already told to switch it on
	}
	var swapped []swap
	putBack := func(cause error) error {
		_ = s.Systemd.Stop(ctx, unit)
		msgs := []string{}
		for _, w := range swapped {
			_ = os.RemoveAll(w.target)
			if fsutil.Exists(w.old) {
				if err := os.Rename(w.old, w.target); err != nil {
					cause = fmt.Errorf("%v; and putting the previous %s back failed: %w", cause, w.name, err)
					continue
				}
			}
			if w.hadOld {
				msgs = append(msgs, fmt.Sprintf("the previous %s (%s) is back", w.name, w.currentVersion))
			} else {
				msgs = append(msgs, fmt.Sprintf("%s was removed again", w.name))
			}
		}
		_ = s.Systemd.Start(ctx, unit)
		if len(msgs) == 0 {
			return cause
		}
		return fmt.Errorf("%w; %s", cause, strings.Join(msgs, ", "))
	}

	notes := []string{}
	for i, p := range all {
		m := p.m
		name := m.Name
		if name == "" {
			name = m.ID
		}
		current, hadOld := plugins.InstalledPlugin(inst.DataPath, m.ID)
		w := swap{m: m, name: name, target: filepath.Join(pluginsDir, m.ID), old: filepath.Join(staging, fmt.Sprintf("previous-%d", i)), hadOld: hadOld, currentVersion: current.Version}
		if fsutil.Exists(w.target) {
			if err := os.Rename(w.target, w.old); err != nil {
				return nil, putBack(err)
			}
		}
		swapped = append(swapped, w)
		if err := os.Rename(p.root, w.target); err != nil {
			return nil, putBack(err)
		}
		// The plugins folder belongs to the instance's user, so the walk and every
		// chmod go through a root on the data folder, which never follows a link
		// out of it. The plugin was unpacked without links, so a link here means
		// the folder changed underneath: refuse it rather than act through it.
		// The server is stopped, and s.Chown is Lchown, so ownership changes only
		// ever touch the entries themselves.
		if err := fs.WalkDir(data.FS(), "plugins/"+m.ID, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.Type()&fs.ModeSymlink != 0 {
				return fmt.Errorf("%s is a link, which the plugin archive didn't hold", p)
			}
			// Owner only, keeping whether a file can run.
			mode := os.FileMode(0o600)
			if d.IsDir() {
				mode = 0o700
			} else if fi, err := d.Info(); err == nil && fi.Mode()&0o111 != 0 {
				mode = 0o700
			}
			name := filepath.FromSlash(p)
			if err := data.Chmod(name, mode); err != nil {
				return err
			}
			return s.Chown(filepath.Join(inst.DataPath, name), uid, gid)
		}); err != nil {
			return nil, putBack(err)
		}

		if !hadOld {
			if tested.DBSwitches {
				if err := s.AsInstance(ctx, uid, gid, "", "internal-enable-plugins", sharkord.DBPath(inst.DataPath), m.ID); err != nil {
					notes = append(notes, fmt.Sprintf("couldn't switch plugins on (%v): in Sharkord, switch on plugins in the server settings, then %s under Settings -> Plugins", err, name))
					swapped[len(swapped)-1].noted = true
				}
			} else {
				notes = append(notes, fmt.Sprintf("in Sharkord, switch on plugins in the server settings, then %s under Settings -> Plugins", name))
				swapped[len(swapped)-1].noted = true
			}
		}
	}

	since := s.Now().Add(-2 * time.Second)
	if err := s.Systemd.Start(ctx, unit); err != nil {
		return nil, putBack(err)
	}
	if err := s.WaitHealthy(ctx, inst.HTTPPort, 90*time.Second); err != nil {
		return nil, putBack(err)
	}
	for _, w := range swapped {
		loaded, err := s.waitPluginLoaded(ctx, unit, w.m.ID, w.m.Version, since)
		if err != nil {
			return nil, putBack(fmt.Errorf("%s: %w", w.name, err))
		}
		// Sharkord skips a switched-off plugin without a word: plugins off on
		// an untested version, or a plugin Sharkord switched off itself (0.0.35
		// does, for plugins whose command, action or route access an admin had
		// changed, until an admin reviews it).
		if !loaded && !w.noted {
			notes = append(notes, fmt.Sprintf("Sharkord didn't report loading %s, so it may be switched off: check Settings -> Plugins in Sharkord", w.name))
		}
	}
	return notes, nil
}

// pluginLoadWait is how long Sharkord has to say it loaded a plugin.
var pluginLoadWait = 30 * time.Second

// waitPluginLoaded reads the journal since the start for Sharkord's verdict
// on the plugin: loaded, failed (an error), or nothing said within
// pluginLoadWait (false).
func (s *Sys) waitPluginLoaded(ctx context.Context, unit, pluginID, version string, since time.Time) (bool, error) {
	if s.PluginLog == nil {
		return true, nil
	}
	loaded := "Plugin loaded: " + pluginID + "@v" + version
	failed := "Failed to load plugin " + pluginID + ":"
	deadline := time.Now().Add(pluginLoadWait)
	for {
		out, err := s.PluginLog(ctx, unit, since)
		if err != nil {
			return false, err
		}
		for _, line := range strings.Split(out, "\n") {
			if strings.Contains(line, failed) {
				return false, fmt.Errorf("Sharkord couldn't load the plugin: %s", strings.TrimSpace(line[strings.Index(line, failed):]))
			}
			if strings.Contains(line, loaded) {
				return true, nil
			}
		}
		if time.Now().After(deadline) {
			// Switched off: nothing loads, and that's not a failure of the plugin.
			return false, nil
		}
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

// journalSince reads a unit's journal since a time, message text only.
func journalSince(r run.Runner) func(ctx context.Context, unit string, since time.Time) (string, error) {
	return func(ctx context.Context, unit string, since time.Time) (string, error) {
		res, err := r.Run(ctx, run.Cmd{Name: "journalctl", Args: []string{"-u", unit, "--since", since.Format("2006-01-02 15:04:05"), "-o", "cat", "--no-pager"}})
		return string(res.Stdout), err
	}
}
