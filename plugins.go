// Package shiverservermanager holds the files at the top of the repository
// that the binary embeds.
package shiverservermanager

import _ "embed"

// PluginsJSON is plugins.json: the Shiver plugins this release offers. It's
// built in, so the list changes only with a manager release.
//
//go:embed plugins.json
var PluginsJSON []byte
