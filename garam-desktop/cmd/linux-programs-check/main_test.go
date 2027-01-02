package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/versions"
	"github.com/garamsh/garam/lib/versions/versionstest"
)

func TestRun_PrintsTheWordsOfTheSignedImageAlone(t *testing.T) {
	now := time.Now()
	key, other := versionstest.Key(t, now.Add(-time.Hour), 24*time.Hour), versionstest.Key(t, now.Add(-time.Hour), 24*time.Hour)
	folder := t.TempDir()
	keys := filepath.Join(t.TempDir(), "keys.asc")
	versionstest.WriteKeys(t, keys, key)
	image := bytes.Repeat([]byte{1}, 8192)
	sum := sha256.Sum256(image)
	name := versions.ProgramsImage("1.2.3", "arm64")
	raw, err := json.Marshal(versions.Programs{
		Product: "garam-linux-programs", Architecture: "arm64", Version: "1.2.3",
		Image:    versions.Archive{Name: name, Size: 8192, SHA256: hex.EncodeToString(sum[:])},
		RootHash: strings.Repeat("a", 64), HashOffset: 4096,
	})
	require.NoError(t, err)
	write := func(file string, data []byte) {
		require.NoError(t, os.WriteFile(filepath.Join(folder, file), data, 0o600))
	}
	write(name, image)
	write(versions.ProgramsName, raw)
	write(versions.ProgramsSignatureName, versionstest.Sign(t, key, raw, now))
	args := []string{folder, "1.2.3", "arm64", keys}
	var out bytes.Buffer

	require.NoError(t, run(args, &out))
	assert.Equal(t, "garam.programs="+strings.Repeat("a", 64)+" garam.programsoffset=4096\n", out.String())

	out.Reset()
	write(versions.ProgramsSignatureName, versionstest.Sign(t, other, raw, now))
	assert.Error(t, run(args, &out), "a list another key signed")

	write(versions.ProgramsSignatureName, versionstest.Sign(t, key, raw, now))
	image[100]++
	write(name, image)
	assert.ErrorIs(t, run(args, &out), versions.ErrManifest, "an image that was changed")
	assert.Empty(t, out.String())
}

func TestRun_ReadsTheListOfTheArchitecture(t *testing.T) {
	now := time.Now()
	key := versionstest.Key(t, now.Add(-time.Hour), 24*time.Hour)
	folder := t.TempDir()
	keys := filepath.Join(t.TempDir(), "keys.asc")
	versionstest.WriteKeys(t, keys, key)
	image := bytes.Repeat([]byte{1}, 8192)
	sum := sha256.Sum256(image)
	name := versions.ProgramsImage("1.2.3", "amd64")
	raw, err := json.Marshal(versions.Programs{
		Product: "garam-linux-programs", Architecture: "amd64", Version: "1.2.3",
		Image:    versions.Archive{Name: name, Size: 8192, SHA256: hex.EncodeToString(sum[:])},
		RootHash: strings.Repeat("a", 64), HashOffset: 4096,
	})
	require.NoError(t, err)
	for file, data := range map[string][]byte{
		name: image, "linux-programs-amd64.json": raw, "linux-programs-amd64.json.sig": versionstest.Sign(t, key, raw, now),
	} {
		require.NoError(t, os.WriteFile(filepath.Join(folder, file), data, 0o600))
	}
	var out bytes.Buffer

	require.NoError(t, run([]string{folder, "1.2.3", "amd64", keys}, &out))
	require.Error(t, run([]string{folder, "1.2.3", "arm64", keys}, &out), "the arm64 list is another file")
}
