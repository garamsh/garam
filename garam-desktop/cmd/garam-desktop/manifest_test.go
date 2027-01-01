package main

import (
	"os"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The package build fills the manifest's blanks from the version and
// identity.env alone, so a blank neither gives would ship as written.
func TestAppxManifest_HasNoBlankTheBuildLeavesUnfilled(t *testing.T) {
	manifest, err := os.ReadFile("../../packaging/windows/AppxManifest.xml")
	require.NoError(t, err)
	identity, err := os.ReadFile("../../packaging/windows/identity.env")
	require.NoError(t, err)

	given := []string{"VERSION"}
	for _, value := range regexp.MustCompile(`(?m)^([A-Z_]+)='[^']+'$`).FindAllSubmatch(identity, -1) {
		given = append(given, string(value[1]))
	}
	var blanks []string
	for _, blank := range regexp.MustCompile(`@([A-Z_]+)@`).FindAllSubmatch(manifest, -1) {
		blanks = append(blanks, string(blank[1]))
	}

	assert.ElementsMatch(t, given, blanks)
}

// garam is put out for Windows 11, whose first build is 22000.
func TestAppxManifest_InstallsOnWindows11Alone(t *testing.T) {
	manifest, err := os.ReadFile("../../packaging/windows/AppxManifest.xml")
	require.NoError(t, err)

	assert.Contains(t, string(manifest), `MinVersion="10.0.22000.0"`)
}
