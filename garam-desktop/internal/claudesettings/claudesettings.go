// Package claudesettings reads, from the owner's own settings of Claude
// Code, which cloud they run Claude Code on. It writes nothing.
package claudesettings

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/garamsh/garam/lib/errorx"
)

// maxBytes bounds the settings file.
const maxBytes = 1 << 20

// ErrUnreadable is a settings file that is there and is not one this
// package can read. It says nothing of what the file holds.
var ErrUnreadable = errorx.New(errorx.KindFailedPrecondition, "Claude Code's settings could not be read")

// Foundry is Claude Code on the owner's Microsoft Foundry resource.
type Foundry struct {
	// Resource is the resource's name, the first label of its host.
	Resource string
	// Key is the resource's API key. It is a credential: it goes to the
	// egress gateway alone, and into no log, error or answer.
	Key string
	// Models are the names of the resource's deployments the owner chose,
	// each once.
	Models []string
}

// resource is a Foundry resource's name, which becomes a host's label.
var resource = regexp.MustCompile(`^[A-Za-z0-9]([-A-Za-z0-9]{0,61}[A-Za-z0-9])?$`)

// models are the settings that name a model.
var models = []string{
	"ANTHROPIC_MODEL", "ANTHROPIC_DEFAULT_FABLE_MODEL", "ANTHROPIC_DEFAULT_OPUS_MODEL",
	"ANTHROPIC_DEFAULT_SONNET_MODEL", "ANTHROPIC_DEFAULT_HAIKU_MODEL",
}

// Read answers the Foundry of the settings in home, and nil where they
// name none that is whole: a resource, a key and a model. A setting this
// package does not name is neither kept nor told of.
func Read(home string) (*Foundry, error) {
	path := filepath.Join(home, ".claude", "settings.json")
	info, err := os.Stat(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil || !info.Mode().IsRegular() {
		return nil, ErrUnreadable
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, ErrUnreadable
	}
	defer func() { _ = file.Close() }()
	content, err := io.ReadAll(io.LimitReader(file, maxBytes+1))
	if err != nil || len(content) > maxBytes {
		return nil, ErrUnreadable
	}
	var settings struct {
		Env map[string]json.RawMessage `json:"env"`
	}
	// What the decoder says may repeat a part of the file.
	if json.Unmarshal(content, &settings) != nil {
		return nil, ErrUnreadable
	}
	named := func(name string) string {
		var value string
		if json.Unmarshal(settings.Env[name], &value) != nil {
			return ""
		}
		return strings.TrimSpace(value)
	}
	if !slices.Contains([]string{"1", "true", "yes", "on"}, strings.ToLower(named("CLAUDE_CODE_USE_FOUNDRY"))) {
		return nil, nil
	}
	found := Foundry{Resource: named("ANTHROPIC_FOUNDRY_RESOURCE"), Key: named("ANTHROPIC_FOUNDRY_API_KEY")}
	for _, name := range models {
		if m := named(name); m != "" && !slices.Contains(found.Models, m) {
			found.Models = append(found.Models, m)
		}
	}
	if !resource.MatchString(found.Resource) || found.Key == "" || len(found.Models) == 0 {
		return nil, nil
	}
	return &found, nil
}
