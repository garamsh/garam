// Package claudesettings reads, from the owner's own settings of Claude
// Code, which cloud they run Claude Code on. It writes nothing.
package claudesettings

import (
	"bytes"
	"encoding/json"
	"io"
	"maps"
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
	// each once, and the one Claude Code starts with first.
	Models []string
}

// resource is a Foundry resource's name, which becomes a host's label.
var resource = regexp.MustCompile(`^[A-Za-z0-9]([-A-Za-z0-9]{0,61}[A-Za-z0-9])?$`)

// families are the words Claude Code takes for a model, whose own setting
// then names it, in the order a bot is given them.
var families = []string{"opus", "sonnet", "fable", "haiku"}

// familyModel is the setting of the model of a family.
func familyModel(family string) string {
	return "ANTHROPIC_DEFAULT_" + strings.ToUpper(family) + "_MODEL"
}

// longContext ends a model's name to ask Claude Code for a longer context.
// It is no part of the name the resource knows.
const longContext = "[1m]"

// Read answers the Foundry of the settings in home, and nil where they
// name none that is whole: a resource, a key and a model. A setting this
// package does not name is neither kept nor told of.
func Read(home string) (*Foundry, error) {
	set, err := settings(home)
	if err != nil || !set.on("CLAUDE_CODE_USE_FOUNDRY") {
		return nil, err
	}
	found := Foundry{Resource: set.named("ANTHROPIC_FOUNDRY_RESOURCE"), Key: set.named("ANTHROPIC_FOUNDRY_API_KEY"),
		Models: set.models()}
	if !resource.MatchString(found.Resource) || found.Key == "" || len(found.Models) == 0 {
		return nil, nil
	}
	return &found, nil
}

// models are the models the settings name, each once, and the one Claude
// Code starts with first.
func (f file) models() []string {
	model := func(name string) string { return strings.TrimSuffix(f.named(name), longContext) }
	first := model("ANTHROPIC_MODEL")
	if slices.Contains(families, first) {
		first = model(familyModel(first))
	}
	names := []string{first}
	for _, family := range families {
		names = append(names, model(familyModel(family)))
	}
	var all []string
	for _, m := range names {
		if m != "" && !slices.Contains(all, m) {
			all = append(all, m)
		}
	}
	return all
}

// Coming answers the clouds that the settings in home have Claude Code run
// on and that no bot can run on yet: "bedrock", "vertex".
func Coming(home string) ([]string, error) {
	set, err := settings(home)
	if err != nil {
		return nil, err
	}
	var all []string
	if set.on("CLAUDE_CODE_USE_BEDROCK") {
		all = append(all, "bedrock")
	}
	if set.on("CLAUDE_CODE_USE_VERTEX") {
		all = append(all, "vertex")
	}
	return all, nil
}

// on reports whether the settings switch name on, by a text or by the
// bare 1 or true a person may write.
func (f file) on(name string) bool {
	raw := f.Env[name]
	if isString(raw) {
		return on(text(raw))
	}
	bare := string(bytes.TrimSpace(raw))
	return bare == "1" || bare == "true"
}

// Env answers the environment the settings in home give, as "name=value":
// every setting of env that is a text, a number or a truth. It may hold
// credentials: it goes to the owner's own commands alone.
func Env(home string) ([]string, error) {
	set, err := settings(home)
	if err != nil {
		return nil, err
	}
	var all []string
	for _, name := range slices.Sorted(maps.Keys(set.Env)) {
		raw := bytes.TrimSpace(set.Env[name])
		var value string
		switch {
		case name == "" || strings.Contains(name, "=") || len(raw) == 0:
			continue
		case isString(raw):
			if json.Unmarshal(raw, &value) != nil {
				continue
			}
		case raw[0] == '{' || raw[0] == '[' || string(raw) == "null":
			continue
		default:
			value = string(raw)
		}
		all = append(all, name+"="+value)
	}
	return all, nil
}

// on reports whether value switches a setting of Claude Code on.
func on(value string) bool {
	return slices.Contains([]string{"1", "true", "yes", "on"}, strings.ToLower(value))
}

// file is what this package reads of the settings.
type file struct {
	Env                 map[string]json.RawMessage `json:"env"`
	AWSAuthRefresh      json.RawMessage            `json:"awsAuthRefresh"`
	AWSCredentialExport json.RawMessage            `json:"awsCredentialExport"`
	GCPAuthRefresh      json.RawMessage            `json:"gcpAuthRefresh"`
}

// named is what the settings set name to, empty for a name they do not
// set to a text.
func (f file) named(name string) string { return text(f.Env[name]) }

// text is the string raw holds, empty for anything else.
func text(raw json.RawMessage) string {
	var value string
	if json.Unmarshal(raw, &value) != nil {
		return ""
	}
	return strings.TrimSpace(value)
}

// settings reads the settings in home, empty where there is no such file.
func settings(home string) (file, error) {
	path := filepath.Join(home, ".claude", "settings.json")
	info, err := os.Stat(path)
	if os.IsNotExist(err) {
		return file{}, nil
	}
	if err != nil || !info.Mode().IsRegular() {
		return file{}, ErrUnreadable
	}
	f, err := os.Open(path)
	if err != nil {
		return file{}, ErrUnreadable
	}
	defer func() { _ = f.Close() }()
	content, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil || len(content) > maxBytes {
		return file{}, ErrUnreadable
	}
	var read file
	// What the decoder says may repeat a part of the file.
	if json.Unmarshal(content, &read) != nil {
		return file{}, ErrUnreadable
	}
	return read, nil
}
