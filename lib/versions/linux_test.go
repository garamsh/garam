package versions_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/versions"
)

func programs(image []byte) versions.Programs {
	sum := sha256.Sum256(image)
	return versions.Programs{
		Product:      "garam-linux-programs",
		Architecture: "arm64",
		Version:      "1.2.3",
		Image: versions.Archive{
			Name: "garam-1.2.3-linux-arm64-programs.img", Size: int64(len(image)), SHA256: hex.EncodeToString(sum[:]),
		},
		RootHash:   strings.Repeat("a", 64),
		HashOffset: 4096,
	}
}

func TestParsePrograms(t *testing.T) {
	image := bytes.Repeat([]byte{1}, 8192)
	tests := []struct {
		name   string
		change func(*versions.Programs)
		taken  bool
	}{
		{name: "the release's", change: func(*versions.Programs) {}, taken: true},
		{name: "another product", change: func(p *versions.Programs) { p.Product = "garam" }},
		{name: "another version", change: func(p *versions.Programs) { p.Version = "1.2.4" }},
		{name: "another architecture", change: func(p *versions.Programs) { p.Architecture = "amd64" }},
		{name: "another file", change: func(p *versions.Programs) { p.Image.Name = "../system.img" }},
		{name: "no size", change: func(p *versions.Programs) { p.Image.Size = 0 }},
		{name: "too large", change: func(p *versions.Programs) { p.Image.Size = 2 << 30 }},
		{name: "no hash of the file", change: func(p *versions.Programs) { p.Image.SHA256 = "" }},
		{name: "no root hash", change: func(p *versions.Programs) { p.RootHash = "" }},
		{name: "a root hash with a word after it", change: func(p *versions.Programs) { p.RootHash += " init=/bin/sh" }},
		{name: "no place of the hashes", change: func(p *versions.Programs) { p.HashOffset = 0 }},
		{name: "a place within a block", change: func(p *versions.Programs) { p.HashOffset = 4097 }},
		{name: "a place past the file", change: func(p *versions.Programs) { p.HashOffset = 8192 }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			p := programs(image)
			test.change(&p)
			raw, err := json.Marshal(p)
			require.NoError(t, err)

			got, err := versions.ParsePrograms(raw, "1.2.3", "arm64")

			if !test.taken {
				assert.ErrorIs(t, err, versions.ErrManifest)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, p, got)
			assert.Equal(t, "garam.programs="+p.RootHash+" garam.programsoffset=4096", got.KernelWords())
		})
	}
}

func TestPrograms_CheckImageTakesTheListedFileAlone(t *testing.T) {
	image := bytes.Repeat([]byte{1}, 8192)
	p := programs(image)
	changed := bytes.Clone(image)
	changed[5000]++

	require.NoError(t, p.CheckImage(bytes.NewReader(image)))
	for name, other := range map[string][]byte{
		"one byte changed": changed,
		"cut short":        image[:8191],
		"longer":           append(bytes.Clone(image), 0),
	} {
		assert.ErrorIs(t, p.CheckImage(bytes.NewReader(other)), versions.ErrManifest, name)
	}
}
