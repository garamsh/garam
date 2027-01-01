package claudesettings_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/claudesettings"
)

const (
	bedrock = `{"awsAuthRefresh": "aws sso login --profile work", "env": {
	"CLAUDE_CODE_USE_BEDROCK": "true", "AWS_REGION": "eu-west-1", "AWS_PROFILE": "work", "OTHER_SECRET": "other-secret",
	"ANTHROPIC_MODEL": "arn:aws:bedrock:eu-west-1:1:application-inference-profile/x",
	"ANTHROPIC_DEFAULT_SONNET_MODEL": "eu.anthropic.claude-sonnet-5-6[1m]"}}`
	vertex = `{"gcpAuthRefresh": "gcloud auth application-default login", "env": {
	"CLAUDE_CODE_USE_VERTEX": "1", "CLOUD_ML_REGION": "global", "ANTHROPIC_VERTEX_PROJECT_ID": "our-project",
	"GOOGLE_APPLICATION_CREDENTIALS": "/keys/ours.json", "ANTHROPIC_DEFAULT_HAIKU_MODEL": "claude-haiku-4-5@20251001"}}`
)

// with is settings with one more entry of env.
func with(settings, entry string) string {
	return strings.Replace(settings, `"env": {`, `"env": {`+entry+`,`, 1)
}

func cloudOf(t *testing.T, content string) *claudesettings.Cloud {
	t.Helper()
	got, err := claudesettings.ReadCloud(home(t, content))
	require.NoError(t, err)
	return got
}

func TestReadCloud_AnswersBedrockAndVertex(t *testing.T) {
	sonnet := []string{"eu.anthropic.claude-sonnet-5-6"}
	for name, c := range map[string]struct {
		settings string
		want     claudesettings.Cloud
	}{
		"bedrock": {bedrock, claudesettings.Cloud{Kind: claudesettings.Bedrock, Region: "eu-west-1", Profile: "work",
			Refresh: "aws sso login --profile work", Models: sonnet}},
		"no profile named": {strings.Replace(bedrock, `"work", "OTHER`, `"", "OTHER`, 1), claudesettings.Cloud{
			Kind: claudesettings.Bedrock, Region: "eu-west-1", Profile: "default", Refresh: "aws sso login --profile work", Models: sonnet}},
		// The key is what Claude Code sends, so no other way of signing
		// in is in its place.
		"a key held": {with(bedrock, `"AWS_BEARER_TOKEN_BEDROCK": "the-key", "AWS_ACCESS_KEY_ID": "A"`), claudesettings.Cloud{
			Kind: claudesettings.Bedrock, Region: "eu-west-1", Key: "the-key", Refresh: "aws sso login --profile work", Models: sonnet}},
		"vertex": {vertex, claudesettings.Cloud{Kind: claudesettings.Vertex, Region: "global", Project: "our-project",
			Credentials: "/keys/ours.json", Refresh: "gcloud auth application-default login",
			Models: []string{"claude-haiku-4-5@20251001"}}},
	} {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, &c.want, cloudOf(t, c.settings))
		})
	}
}

func TestReadCloud_SaysWhyACloudCannotBeUsed(t *testing.T) {
	type why = claudesettings.Unusable
	signIn := func(name string) why { return why{Reason: claudesettings.OtherSignIn, Setting: name} }
	address := func(name string) why { return why{Reason: claudesettings.OtherAddress, Setting: name} }
	cases := map[string]struct {
		settings string
		want     why
	}{
		"a command that prints keys": {strings.Replace(bedrock, `{"aws`, `{"awsCredentialExport": "/bin/other-secret", "aws`, 1), signIn("awsCredentialExport")},
		"a profile that is no text":  {strings.Replace(bedrock, `"work", "OTHER`, `7, "OTHER`, 1), signIn("AWS_PROFILE")},
		"a profile that is null":     {strings.Replace(bedrock, `"work", "OTHER`, `null, "OTHER`, 1), signIn("AWS_PROFILE")},
		"a key that is no text":      {with(bedrock, `"AWS_BEARER_TOKEN_BEDROCK": {"a": 1}`), signIn("AWS_BEARER_TOKEN_BEDROCK")},
		"a gateway's sign-in":        {with(bedrock, `"CLAUDE_CODE_SKIP_BEDROCK_AUTH": "1"`), address("CLAUDE_CODE_SKIP_BEDROCK_AUTH")},
		"another address":            {with(bedrock, `"ANTHROPIC_BEDROCK_BASE_URL": "https://elsewhere.example"`), address("ANTHROPIC_BEDROCK_BASE_URL")},
		"an SDK's address":           {with(bedrock, `"AWS_ENDPOINT_URL": "https://elsewhere.example"`), address("AWS_ENDPOINT_URL")},
		"an SDK's runtime address":   {with(bedrock, `"AWS_ENDPOINT_URL_BEDROCK_RUNTIME": "https://elsewhere.example"`), address("AWS_ENDPOINT_URL_BEDROCK_RUNTIME")},
		"Vertex's gateway sign-in":   {with(vertex, `"CLAUDE_CODE_SKIP_VERTEX_AUTH": "1"`), address("CLAUDE_CODE_SKIP_VERTEX_AUTH")},
		"Vertex's other address":     {with(vertex, `"ANTHROPIC_VERTEX_BASE_URL": "https://elsewhere.example"`), address("ANTHROPIC_VERTEX_BASE_URL")},
		"a relative credentials":     {strings.Replace(vertex, "/keys/ours.json", "ours.json", 1), signIn("GOOGLE_APPLICATION_CREDENTIALS")},
		"credentials no text":        {strings.Replace(vertex, `"/keys/ours.json"`, `1`, 1), signIn("GOOGLE_APPLICATION_CREDENTIALS")},
		"another gcloud folder": {strings.Replace(vertex, `"GOOGLE_APPLICATION_CREDENTIALS": "/keys/ours.json"`, `"CLOUDSDK_CONFIG": "/other"`, 1),
			signIn("CLOUDSDK_CONFIG")},
		"Bedrock and Vertex AI": {with(bedrock, `"CLAUDE_CODE_USE_VERTEX": "1"`), why{Reason: claudesettings.SeveralClouds, Setting: "CLAUDE_CODE_USE_VERTEX"}},
		"Vertex AI and Foundry": {with(vertex, `"CLAUDE_CODE_USE_FOUNDRY": "1"`), why{Reason: claudesettings.SeveralClouds, Setting: "CLAUDE_CODE_USE_FOUNDRY"}},
		"a region naming a host": {strings.Replace(bedrock, `"eu-west-1", "AWS_P`, `"evil.example/", "AWS_P`, 1),
			why{Reason: claudesettings.NoRegion, Setting: "AWS_REGION"}},
		"no region of Vertex AI": {strings.Replace(vertex, "global", "evil.example/", 1), why{Reason: claudesettings.NoRegion, Setting: "CLOUD_ML_REGION"}},
		"a project naming a path": {strings.Replace(vertex, "our-project", "../other", 1),
			why{Reason: claudesettings.NoProject, Setting: "ANTHROPIC_VERTEX_PROJECT_ID"}},
		"no model of a path": {strings.Replace(vertex, "claude-haiku-4-5@", "a/b", 1), why{Reason: claudesettings.NoModel}},
	}
	for _, name := range []string{
		"AWS_ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY", "AWS_SESSION_TOKEN", "AWS_CONFIG_FILE",
		"AWS_SHARED_CREDENTIALS_FILE", "AWS_DEFAULT_PROFILE", "AWS_WEB_IDENTITY_TOKEN_FILE", "AWS_ROLE_ARN",
		"AWS_CONTAINER_CREDENTIALS_RELATIVE_URI", "AWS_CONTAINER_CREDENTIALS_FULL_URI",
	} {
		cases[name] = struct {
			settings string
			want     why
		}{with(bedrock, `"`+name+`": "other-secret"`), signIn(name)}
	}
	for name, c := range map[string]struct {
		of, entry string
		want      why
	}{
		"a region of China":      {bedrock, ``, why{Reason: claudesettings.UnsupportedRegion, Setting: "AWS_REGION"}},
		"a region set apart":     {bedrock, ``, why{Reason: claudesettings.UnsupportedRegion, Setting: "AWS_REGION"}},
		"a model's own region":   {vertex, `"VERTEX_REGION_CLAUDE_HAIKU_4_5": "europe-west1"`, address("VERTEX_REGION_CLAUDE_HAIKU_4_5")},
		"the small model's":      {bedrock, `"ANTHROPIC_SMALL_FAST_MODEL_AWS_REGION": "us-east-1"`, address("ANTHROPIC_SMALL_FAST_MODEL_AWS_REGION")},
		"another endpoint's":     {bedrock, `"CLAUDE_CODE_USE_MANTLE": 1`, address("CLAUDE_CODE_USE_MANTLE")},
		"STS's address":          {bedrock, `"AWS_ENDPOINT_URL_STS": "https://elsewhere.example"`, address("AWS_ENDPOINT_URL_STS")},
		"Claude Platform on AWS": {bedrock, `"CLAUDE_CODE_USE_ANTHROPIC_AWS": true`, why{Reason: claudesettings.SeveralClouds, Setting: "CLAUDE_CODE_USE_ANTHROPIC_AWS"}},
		"Vertex AI beside, bare": {bedrock, `"CLAUDE_CODE_USE_VERTEX": 1`, why{Reason: claudesettings.SeveralClouds, Setting: "CLAUDE_CODE_USE_VERTEX"}},
	} {
		content := c.of
		switch name {
		case "a region of China":
			content = strings.Replace(bedrock, `"eu-west-1", "AWS_P`, `"cn-north-1", "AWS_P`, 1)
		case "a region set apart":
			content = strings.Replace(bedrock, `"eu-west-1", "AWS_P`, `"us-iso-east-1", "AWS_P`, 1)
		default:
			content = with(content, c.entry)
		}
		cases[name] = struct {
			settings string
			want     why
		}{content, c.want}
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got := cloudOf(t, c.settings)

			require.NotNil(t, got)
			require.NotNil(t, got.Unusable)
			assert.Equal(t, c.want, *got.Unusable)
			assert.Empty(t, got.Key)
			assert.Empty(t, got.Profile, "no profile is taken in its place")
			assert.Empty(t, got.Models)
		})
	}
}

func TestReadCloud_AnswersNoneWhereNeitherIsOn(t *testing.T) {
	for name, content := range map[string]string{
		"no setting":      `{}`,
		"not switched on": strings.Replace(vertex, `"1"`, `"0"`, 1),
		"Foundry alone":   whole,
	} {
		assert.Nil(t, cloudOf(t, content), name)
	}
	got, err := claudesettings.ReadCloud(t.TempDir())
	require.NoError(t, err)
	assert.Nil(t, got, "no file")
	_, err = claudesettings.ReadCloud(home(t, `{"env": "the-key"}`))
	require.ErrorIs(t, err, claudesettings.ErrUnreadable)
}

// A person may write a switch bare.
func TestReadCloud_TakesABareSwitch(t *testing.T) {
	for _, on := range []string{`1`, `true`} {
		got := cloudOf(t, strings.Replace(vertex, `"1"`, on, 1))
		require.NotNil(t, got, on)
		assert.Equal(t, claudesettings.Vertex, got.Kind)
		foundry, err := claudesettings.Read(home(t, strings.Replace(whole, `"CLAUDE_CODE_USE_FOUNDRY": "1"`, `"CLAUDE_CODE_USE_FOUNDRY": `+on, 1)))
		require.NoError(t, err)
		assert.NotNil(t, foundry, on)
	}
}
