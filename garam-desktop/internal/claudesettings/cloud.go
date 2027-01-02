package claudesettings

import (
	"bytes"
	"encoding/json"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Kind is a cloud that takes a key the app makes or the settings hold.
type Kind string

// The clouds ReadCloud answers.
const (
	Bedrock Kind = "bedrock"
	Vertex  Kind = "vertex"
)

// Reason is why no bot can run on a cloud the settings switch on.
type Reason string

// The reasons.
const (
	// OtherSignIn is a setting that has Claude Code sign in by a way
	// the app does not take, which it does not pass over for another.
	OtherSignIn Reason = "sign_in"
	// OtherAddress is a setting that has Claude Code ask somewhere
	// other than the cloud.
	OtherAddress Reason = "address"
	// SeveralClouds is settings that switch more than one cloud on.
	SeveralClouds Reason = "several"
	// NoRegion is no region, or one that is none of the cloud's form.
	NoRegion Reason = "region"
	// NoProject is no project of Vertex AI, or one that is none.
	NoProject Reason = "project"
	// UnsupportedRegion is a region of a part of AWS whose addresses
	// the app does not know yet.
	UnsupportedRegion Reason = "region_unsupported"
	// OtherCredentials is a file of Google credentials that is of a
	// kind the app does not take, or has it ask an address that is not
	// Google's.
	OtherCredentials Reason = "credentials"
	// NoModel is settings that name no model the gateway can be given.
	NoModel Reason = "model"
)

// Unusable says why no bot can run on a cloud. It holds no value of the
// settings, which may be a credential.
type Unusable struct {
	Reason Reason
	// Setting is the name of the setting the reason is about, empty
	// where it is about none.
	Setting string
}

// Cloud is Claude Code on Amazon Bedrock or Google Vertex AI. One that
// is Unusable holds its Kind, and its Region and Project where they are
// of their form.
type Cloud struct {
	Kind Kind
	// Region is where the cloud is asked, and Project the project of
	// Vertex AI.
	Region  string
	Project string
	// Key is Bedrock's API key where the settings hold one. It is a
	// credential: it goes to the egress gateway alone, and into no log,
	// error or answer.
	Key string
	// Profile is the AWS profile a key of Bedrock is made of, and empty
	// where Key is held. Credentials is the file of Google credentials
	// named, empty for the one gcloud keeps.
	Profile     string
	Credentials string
	// Refresh is the command the owner has Claude Code sign in to the
	// cloud with, empty where they named none.
	Refresh string
	// Models are the names the cloud knows the owner's models by, the
	// one Claude Code starts with first.
	Models   []string
	Unusable *Unusable
}

// defaultProfile is the AWS profile taken where none is named.
const defaultProfile = "default"

var (
	// bedrockRegion and vertexRegion become a part of a host.
	bedrockRegion = regexp.MustCompile(`^[a-z]{2}(-[a-z]+){1,3}-[0-9]$`)
	vertexRegion  = regexp.MustCompile(`^(global|us|eu|[a-z]+-[a-z]+[0-9]{1,2})$`)
	// project becomes a part of a path.
	project = regexp.MustCompile(`^[a-z][-a-z0-9]{4,28}[a-z0-9]$`)
	// cloudModel is a model's name in a path. An ARN with a "/" is
	// none: the gateway matches no path with an encoded one.
	cloudModel = regexp.MustCompile(`^[A-Za-z0-9][-A-Za-z0-9._:@]{0,127}$`)
)

// otherPartitions begin the regions whose hosts are not under
// amazonaws.com.
var otherPartitions = []string{"cn-", "us-iso", "eu-iso"}

// awsSignIns are the settings that sign Claude Code in to AWS by
// another way than a profile of the owner's files.
var awsSignIns = []string{
	"AWS_ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY", "AWS_SESSION_TOKEN",
	"AWS_CONFIG_FILE", "AWS_SHARED_CREDENTIALS_FILE", "AWS_DEFAULT_PROFILE",
	"AWS_WEB_IDENTITY_TOKEN_FILE", "AWS_ROLE_ARN",
	"AWS_CONTAINER_CREDENTIALS_RELATIVE_URI", "AWS_CONTAINER_CREDENTIALS_FULL_URI",
}

// ReadCloud answers the Bedrock or Vertex AI the settings in home
// switch on, and nil where they switch neither on.
func ReadCloud(home string) (*Cloud, error) {
	set, err := settings(home)
	if err != nil {
		return nil, err
	}
	bedrock, vertex := set.on("CLAUDE_CODE_USE_BEDROCK"), set.on("CLAUDE_CODE_USE_VERTEX")
	var c Cloud
	var why *Unusable
	switch {
	case bedrock:
		c, why = set.bedrock()
	case vertex:
		c, why = set.vertex()
	default:
		return nil, nil
	}
	others := []string{"CLAUDE_CODE_USE_FOUNDRY", "CLAUDE_CODE_USE_ANTHROPIC_AWS"}
	if bedrock {
		others = append(others, "CLAUDE_CODE_USE_VERTEX")
	}
	for _, other := range others {
		if set.on(other) {
			why = &Unusable{Reason: SeveralClouds, Setting: other}
		}
	}
	c.Models = slices.DeleteFunc(set.models(), func(m string) bool { return !cloudModel.MatchString(m) })
	if why == nil && len(c.Models) == 0 {
		why = &Unusable{Reason: NoModel}
	}
	if why != nil {
		return &Cloud{Kind: c.Kind, Region: c.Region, Project: c.Project, Unusable: why}, nil
	}
	return &c, nil
}

func (f file) bedrock() (Cloud, *Unusable) {
	c := Cloud{Kind: Bedrock, Region: f.named("AWS_REGION"), Key: f.named("AWS_BEARER_TOKEN_BEDROCK"),
		Refresh: text(f.AWSAuthRefresh)}
	var why *Unusable
	if !bedrockRegion.MatchString(c.Region) {
		c.Region, why = "", &Unusable{Reason: NoRegion, Setting: "AWS_REGION"}
	}
	if slices.ContainsFunc(otherPartitions, func(p string) bool { return strings.HasPrefix(c.Region, p) }) {
		why = &Unusable{Reason: UnsupportedRegion, Setting: "AWS_REGION"}
	}
	if address := f.address("CLAUDE_CODE_SKIP_BEDROCK_AUTH",
		"ANTHROPIC_BEDROCK_BASE_URL", "AWS_ENDPOINT_URL_BEDROCK_RUNTIME", "AWS_ENDPOINT_URL",
		"AWS_ENDPOINT_URL_STS", "ANTHROPIC_SMALL_FAST_MODEL_AWS_REGION"); address != nil {
		why = address
	}
	if f.on("CLAUDE_CODE_USE_MANTLE") {
		why = &Unusable{Reason: OtherAddress, Setting: "CLAUDE_CODE_USE_MANTLE"}
	}
	if f.other("AWS_BEARER_TOKEN_BEDROCK") {
		return c, &Unusable{Reason: OtherSignIn, Setting: "AWS_BEARER_TOKEN_BEDROCK"}
	}
	// A key the settings hold is the one Claude Code sends, whatever
	// else they sign in with.
	if c.Key != "" {
		return c, why
	}
	if raw, ok := f.Env["AWS_PROFILE"]; ok && !isString(raw) {
		return c, &Unusable{Reason: OtherSignIn, Setting: "AWS_PROFILE"}
	}
	if present(f.AWSCredentialExport) {
		return c, &Unusable{Reason: OtherSignIn, Setting: "awsCredentialExport"}
	}
	for _, name := range awsSignIns {
		if present(f.Env[name]) {
			return c, &Unusable{Reason: OtherSignIn, Setting: name}
		}
	}
	if c.Profile = f.named("AWS_PROFILE"); c.Profile == "" {
		c.Profile = defaultProfile
	}
	return c, why
}

func (f file) vertex() (Cloud, *Unusable) {
	c := Cloud{Kind: Vertex, Region: f.named("CLOUD_ML_REGION"), Project: f.named("ANTHROPIC_VERTEX_PROJECT_ID"),
		Credentials: f.named("GOOGLE_APPLICATION_CREDENTIALS"), Refresh: text(f.GCPAuthRefresh)}
	var why *Unusable
	if !project.MatchString(c.Project) {
		c.Project, why = "", &Unusable{Reason: NoProject, Setting: "ANTHROPIC_VERTEX_PROJECT_ID"}
	}
	if !vertexRegion.MatchString(c.Region) {
		c.Region, why = "", &Unusable{Reason: NoRegion, Setting: "CLOUD_ML_REGION"}
	}
	if address := f.address("CLAUDE_CODE_SKIP_VERTEX_AUTH", "ANTHROPIC_VERTEX_BASE_URL"); address != nil {
		why = address
	}
	// A model of a region of its own would be asked in CLOUD_ML_REGION.
	for _, name := range slices.Sorted(maps.Keys(f.Env)) {
		if strings.HasPrefix(name, "VERTEX_REGION_CLAUDE_") && present(f.Env[name]) {
			why = &Unusable{Reason: OtherAddress, Setting: name}
		}
	}
	// A relative path names a file of wherever Claude Code was started.
	if f.other("GOOGLE_APPLICATION_CREDENTIALS") || c.Credentials != "" && !filepath.IsAbs(c.Credentials) {
		return c, &Unusable{Reason: OtherSignIn, Setting: "GOOGLE_APPLICATION_CREDENTIALS"}
	}
	if c.Credentials == "" && present(f.Env["CLOUDSDK_CONFIG"]) {
		return c, &Unusable{Reason: OtherSignIn, Setting: "CLOUDSDK_CONFIG"}
	}
	return c, why
}

// address says which setting sends Claude Code elsewhere than the
// cloud: skip, which leaves the sign-in to a gateway, or one of
// addresses.
func (f file) address(skip string, addresses ...string) *Unusable {
	if f.on(skip) {
		return &Unusable{Reason: OtherAddress, Setting: skip}
	}
	for _, name := range addresses {
		if present(f.Env[name]) {
			return &Unusable{Reason: OtherAddress, Setting: name}
		}
	}
	return nil
}

// other reports whether name is set to what is no text.
func (f file) other(name string) bool {
	raw, ok := f.Env[name]
	return ok && !isString(raw)
}

func isString(raw json.RawMessage) bool { return bytes.HasPrefix(bytes.TrimSpace(raw), []byte(`"`)) }

// present reports whether raw sets a setting to something.
func present(raw json.RawMessage) bool {
	return len(raw) > 0 && (!isString(raw) || text(raw) != "")
}
