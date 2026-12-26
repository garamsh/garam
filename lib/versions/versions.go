// Package versions reads and checks a version of garam on a person's
// PC: what its `update.json` says, that the packages key signed it, and
// that every file is the one it lists (ADR-0395).
package versions

import (
	"golang.org/x/mod/semver"
)

// The programs of a version, by their name in its folder.
const (
	App           = "garam-desktop"
	Daemon        = "garam-bot"
	Gateway       = "sluice"
	ClaudeAdapter = "claude-adapter"
	ACPAdapter    = "acp-adapter"
)

// The two files beside the programs.
const (
	ManifestName  = "update.json"
	SignatureName = "update.json.sig"
)

// Valid says whether v is a version as a release tag has it, without
// the `v` and with no build metadata.
func Valid(v string) bool {
	return semver.IsValid("v"+v) && semver.Canonical("v"+v) == "v"+v
}

// Compare orders two versions as semver.org §11 does: below 0 where a
// comes before b.
func Compare(a, b string) int { return semver.Compare("v"+a, "v"+b) }
