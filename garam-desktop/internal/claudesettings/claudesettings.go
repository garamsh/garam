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

// Kind is which cloud settings name.
type Kind string

// The clouds this package reads.
const (
	Foundry Kind = "foundry"
	Bedrock Kind = "bedrock"
	Vertex  Kind = "vertex"
)

// Cloud is the cloud the owner runs Claude Code on.
type Cloud struct {
	Kind Kind
	// Resource is a Foundry resource's name, the first label of its host.
	Resource string
	// Region is where Bedrock or Vertex AI is asked, and Project the
	// project of Vertex AI.
	Region  string
	Project string
	// Key is the API key of Foundry or Bedrock, empty where the owner signs
	// in to the cloud with its own tool. It is a credential: it goes to the
	// egress gateway alone, and into no log, error or answer.
	Key string
	// Profile names the owner's AWS profile, and Credentials the file of
	// their Google credentials; each is empty for the tool's own default.
	Profile     string
	Credentials string
	// Refresh is the command the owner has Claude Code sign in to the cloud
	// with, empty where they named none.
	Refresh string
	// Models are the names the cloud knows the models by that the owner
	// chose, each once, and the one Claude Code starts with first.
	Models []string
}

var (
	// resource is a Foundry resource's name, which becomes a host's label.
	resource = regexp.MustCompile(`^[A-Za-z0-9]([-A-Za-z0-9]{0,61}[A-Za-z0-9])?$`)
	// region is a region of Bedrock and, with a number at once after its
	// name, of Vertex AI; both become a part of a host.
	bedrockRegion = regexp.MustCompile(`^[a-z]{2}(-[a-z]+){1,3}-[0-9]$`)
	vertexRegion  = regexp.MustCompile(`^(global|us|eu|[a-z]+-[a-z]+[0-9]{1,2})$`)
	// project becomes a part of a path.
	project = regexp.MustCompile(`^[a-z][-a-z0-9]{4,28}[a-z0-9]$`)
	// cloudModel is a model's name in a path of Bedrock or Vertex AI. An ARN
	// with a "/" is none: the gateway takes no encoded one in a path.
	cloudModel = regexp.MustCompile(`^[A-Za-z0-9][-A-Za-z0-9._:@]{0,127}$`)
)

// families are the words Claude Code takes for a model, whose own setting
// then names it, in the order a bot is given them.
var families = []string{"opus", "sonnet", "fable", "haiku"}

// familyModel is the setting of the model of a family.
func familyModel(family string) string {
	return "ANTHROPIC_DEFAULT_" + strings.ToUpper(family) + "_MODEL"
}

// longContext ends a model's name to ask Claude Code for a longer context.
// It is no part of the name the cloud knows.
const longContext = "[1m]"

// file is what this package reads of the settings.
type file struct {
	Env            map[string]json.RawMessage `json:"env"`
	AWSAuthRefresh json.RawMessage            `json:"awsAuthRefresh"`
	GCPAuthRefresh json.RawMessage            `json:"gcpAuthRefresh"`
}

// Read answers the cloud of the settings in home, and nil where they name
// none that is whole, or more than one. A setting this package does not
// name is neither kept nor told of.
func Read(home string) (*Cloud, error) {
	settings, err := open(filepath.Join(home, ".claude", "settings.json"))
	if err != nil || settings == nil {
		return nil, err
	}
	named := func(name string) string { return text(settings.Env[name]) }
	on := func(name string) bool {
		return slices.Contains([]string{"1", "true", "yes", "on"}, strings.ToLower(named(name)))
	}
	var found []Cloud
	if on("CLAUDE_CODE_USE_FOUNDRY") {
		c := Cloud{Kind: Foundry, Resource: named("ANTHROPIC_FOUNDRY_RESOURCE"), Key: named("ANTHROPIC_FOUNDRY_API_KEY"),
			Models: models(named, nil)}
		if !resource.MatchString(c.Resource) || c.Key == "" {
			c.Models = nil
		}
		found = append(found, c)
	}
	if on("CLAUDE_CODE_USE_BEDROCK") {
		c := Cloud{Kind: Bedrock, Region: named("AWS_REGION"), Key: named("AWS_BEARER_TOKEN_BEDROCK"),
			Profile: named("AWS_PROFILE"), Refresh: text(settings.AWSAuthRefresh), Models: models(named, cloudModel)}
		if !bedrockRegion.MatchString(c.Region) {
			c.Models = nil
		}
		found = append(found, c)
	}
	if on("CLAUDE_CODE_USE_VERTEX") {
		c := Cloud{Kind: Vertex, Region: named("CLOUD_ML_REGION"), Project: named("ANTHROPIC_VERTEX_PROJECT_ID"),
			Credentials: named("GOOGLE_APPLICATION_CREDENTIALS"), Refresh: text(settings.GCPAuthRefresh), Models: models(named, cloudModel)}
		if !vertexRegion.MatchString(c.Region) || !project.MatchString(c.Project) {
			c.Models = nil
		}
		found = append(found, c)
	}
	if len(found) != 1 || len(found[0].Models) == 0 {
		return nil, nil
	}
	return &found[0], nil
}

// open reads the settings at path, nil where there is no such file.
func open(path string) (*file, error) {
	info, err := os.Stat(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil || !info.Mode().IsRegular() {
		return nil, ErrUnreadable
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, ErrUnreadable
	}
	defer func() { _ = f.Close() }()
	content, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil || len(content) > maxBytes {
		return nil, ErrUnreadable
	}
	var settings file
	// What the decoder says may repeat a part of the file.
	if json.Unmarshal(content, &settings) != nil {
		return nil, ErrUnreadable
	}
	return &settings, nil
}

// text is the string raw holds, empty for anything else.
func text(raw json.RawMessage) string {
	var value string
	if json.Unmarshal(raw, &value) != nil {
		return ""
	}
	return strings.TrimSpace(value)
}

// models are the models the settings name, those that are of the form
// taken alone where it is given.
func models(named func(string) string, taken *regexp.Regexp) []string {
	model := func(name string) string { return strings.TrimSuffix(named(name), longContext) }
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
		if m != "" && !slices.Contains(all, m) && (taken == nil || taken.MatchString(m)) {
			all = append(all, m)
		}
	}
	return all
}
