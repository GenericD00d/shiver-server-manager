// Package sharkord knows Sharkord itself: its releases, env settings, first
// start, owner token and health endpoint.
package sharkord

import (
	"fmt"
	"strconv"
	"strings"
)

// TestedVersion is a Sharkord release the manager has been checked against,
// with the plugin SDK version it accepts.
type TestedVersion struct {
	Version    string
	PluginSDK  int
	DBSwitches bool // the manager may switch plugins on in the database
	// SHA256 is each Linux build's checksum when it was checked, by asset
	// name. Install refuses a tested version whose release now differs.
	SHA256 map[string]string
}

// Tested lists the versions whose facts were checked by hand, oldest first.
// It doesn't limit what the manager offers: that is every published Sharkord
// release (Client.Releases). A version newer than the list gets the newest
// entry's facts (FactsFor), so add one when a fact changes, or to mark a
// version as checked. Recheck the facts in "Prototype first" when you do,
// and take each build's SHA-256 from the release's release.json after
// checking it against the downloaded file.
var Tested = []TestedVersion{
	{Version: "0.0.30", PluginSDK: 2, DBSwitches: true, SHA256: map[string]string{
		"sharkord-linux-x64":   "592be523368445259269fbd23e112ffbc8179443d038b89b90e92dae94f0ab64",
		"sharkord-linux-arm64": "0bed113d121a2ff862f3d46349328ee6079bb27498f5ff835919513bb542325a",
	}},
	{Version: "0.0.31", PluginSDK: 2, DBSwitches: true, SHA256: map[string]string{
		"sharkord-linux-x64":   "9760f45cfee0a316835bd2764643ecf5b5f1e707f04f436283c996b78ea69762",
		"sharkord-linux-arm64": "769cbe6e103aaf2bf92b7fda37fd2826363ac3771b1a029bb456410aa3275e22",
	}},
	{Version: "0.0.33", PluginSDK: 2, DBSwitches: true, SHA256: map[string]string{
		"sharkord-linux-x64":   "858ec4173babc99fe9bc669c9812f3aafd66936a1d95d6791b5f61ef03f2e7b2",
		"sharkord-linux-arm64": "fc58fd4128d58adca6160e14051bbc697d8c104138e454c64fdc26ccc7d0369d",
	}},
	{Version: "0.0.34", PluginSDK: 2, DBSwitches: true, SHA256: map[string]string{
		"sharkord-linux-x64":   "87ae59bf1e9bca56eb5f593c4b2ecc622f8b23ed1d24a60ca5a9bbd7ba0b864a",
		"sharkord-linux-arm64": "b5db50917d6fe5153e10568cc9a5212541dbf91a3f5a7f8616ee1752579fe968",
	}},
	// Plugin SDK 3: Sharkord refuses a plugin built for SDK 2, and older
	// Sharkord refuses one built for SDK 3.
	{Version: "0.0.35", PluginSDK: 3, DBSwitches: true, SHA256: map[string]string{
		"sharkord-linux-x64":   "54682085034cf36d697cd879a83c29951cfbd0252ecb5e0ca948b0805c9da1a2",
		"sharkord-linux-arm64": "2dd3a329016c5196edf4c7a14a55f4d24ebf28e45b19526ccf97c06a067bf187",
	}},
}

// LatestTested is the newest version on the list.
func LatestTested() TestedVersion { return Tested[len(Tested)-1] }

// FactsFor returns what the manager assumes about version v: its own entry
// when it was checked, otherwise that of the newest checked version older
// than v (or the oldest entry, for a version older than all of them). A
// wrong plugin SDK guess is caught: a plugin's manifest is checked against
// it, Sharkord refuses a plugin built for another SDK, and an install that
// doesn't load is rolled back.
func FactsFor(v string) TestedVersion {
	if t, ok := FindTested(v); ok {
		return t
	}
	facts := Tested[0]
	for _, t := range Tested {
		if CompareVersions(t.Version, v) <= 0 {
			facts = t
		}
	}
	facts.Version = strings.TrimPrefix(v, "v")
	facts.SHA256 = nil // another version's builds
	return facts
}

// FindTested returns the entry for v, if tested.
func FindTested(v string) (TestedVersion, bool) {
	v = strings.TrimPrefix(v, "v")
	for _, t := range Tested {
		if t.Version == v {
			return t, true
		}
	}
	return TestedVersion{}, false
}

// CompareVersions compares dotted numeric versions ("0.0.30"), ignoring a
// leading "v". Missing parts count as 0.
func CompareVersions(a, b string) int {
	pa := strings.Split(strings.TrimPrefix(a, "v"), ".")
	pb := strings.Split(strings.TrimPrefix(b, "v"), ".")
	for i := 0; i < max(len(pa), len(pb)); i++ {
		var x, y int
		if i < len(pa) {
			x, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(pb[i])
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

// ValidVersion checks a version is plain dotted numbers, so it's safe in paths.
func ValidVersion(v string) error {
	parts := strings.Split(v, ".")
	if len(parts) < 2 || len(parts) > 4 {
		return fmt.Errorf("invalid version %q", v)
	}
	for _, p := range parts {
		if p == "" || len(p) > 6 || strings.Trim(p, "0123456789") != "" {
			return fmt.Errorf("invalid version %q", v)
		}
	}
	return nil
}
