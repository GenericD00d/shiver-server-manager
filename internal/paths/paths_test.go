package paths

import (
	"path"
	"strings"
	"testing"
)

// The manager's secrets and state sit under the two folders sysenv refuses
// to run with if anyone but root can change them.
func TestRootOnlyFilesSitUnderGuardedFolders(t *testing.T) {
	for _, p := range []string{StateFile, HealthFile, LoginsFile, VaultDir, VersionLinkDir, UpdatesDir, UploadsDir, UpdateTokenFile, UpdateCacheFile, InstanceEnvDir} {
		if !strings.HasPrefix(p, StateDir+"/") && !strings.HasPrefix(p, ConfigDir+"/") {
			t.Errorf("%s is outside %s and %s", p, StateDir, ConfigDir)
		}
	}
}

func TestPathsAreAbsoluteAndClean(t *testing.T) {
	for _, p := range []string{ConfigDir, InstanceEnvDir, StateDir, StateFile, HealthFile, LoginsFile, VaultDir, VersionLinkDir,
		UpdatesDir, UploadsDir, UpdateTokenFile, UpdateCacheFile, LockFile, LogFile, BinaryPath, SudoersFile, CaddyGlobalDir,
		CaddyGlobalFile, CaddySitesDir, SharkordOptDir, DefaultDataLocation, DefaultBackupLocation} {
		if !path.IsAbs(p) || path.Clean(p) != p {
			t.Errorf("%q isn't an absolute, clean path", p)
		}
	}
}
