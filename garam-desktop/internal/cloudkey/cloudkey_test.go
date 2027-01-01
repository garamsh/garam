package cloudkey_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/cloudkey"
)

// place is a home of files made for one test, which is HOME too, and the
// clock the keys are made by.
type place struct {
	*cloudkey.Keys
	home string
	now  time.Time
}

func placeOf(t *testing.T, files map[string]string) *place {
	t.Helper()
	p := &place{home: t.TempDir(), now: time.Date(2026, 12, 27, 1, 2, 3, 0, time.UTC)}
	t.Setenv("HOME", p.home)
	// The app's own environment is not the owner's settings.
	t.Setenv("AWS_ACCESS_KEY_ID", "AKIDOFTHEAPP")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "of-the-app")
	t.Setenv("AWS_PROFILE", "of-the-app")
	for path, content := range files {
		p.write(t, path, content)
	}
	p.Keys = cloudkey.New(func() (string, error) { return p.home, nil }, func() time.Time { return p.now })
	return p
}

func (p *place) write(t *testing.T, path, content string) {
	t.Helper()
	file := filepath.Join(p.home, path)
	require.NoError(t, os.MkdirAll(filepath.Dir(file), 0o700))
	require.NoError(t, os.WriteFile(file, []byte(content), 0o600))
}

func (p *place) key(t *testing.T) string {
	t.Helper()
	found, err := p.Read()
	require.NoError(t, err)
	require.NotNil(t, found)
	return found.Key
}

const settings = ".claude/settings.json"

const bedrock = `{"env": {"CLAUDE_CODE_USE_BEDROCK": "1", "AWS_REGION": "eu-west-1", "AWS_PROFILE": "work", "ANTHROPIC_MODEL": "m"}}`

// The signatures are what botocore 2.37.9's SigV4QueryAuth makes, as AWS's
// own token generator for Python does, of the same credentials, address
// and time.
func TestRenew_MakesTheShortTermKeyAWSsOwnGeneratorsDo(t *testing.T) {
	for name, c := range map[string]struct{ session, signature string }{
		"lasting credentials": {signature: "5b101f829bb9eaffa75d36ed9e61512dd65c29553fbe9fbcea0b7dafff267633"},
		"a session's":         {session: "made/up+session==", signature: "98144f64aedc5f52324b1cfabda253a6b264acae190e1142d32a0eafbe078cf0"},
	} {
		t.Run(name, func(t *testing.T) {
			credentials := "[default]\naws_access_key_id = AKIDDEFAULT\naws_secret_access_key = other\n[work]\naws_access_key_id = AKIDMADEUP\naws_secret_access_key = made-up-secret\n"
			if c.session != "" {
				credentials += "aws_session_token = " + c.session + "\n"
			}
			p := placeOf(t, map[string]string{settings: bedrock, ".aws/credentials": credentials})
			assert.Empty(t, p.key(t), "none is made until it is asked for")

			require.NoError(t, p.Renew(t.Context()))

			encoded, is := strings.CutPrefix(p.key(t), "bedrock-api-key-")
			require.True(t, is)
			raw, err := base64.StdEncoding.DecodeString(encoded)
			require.NoError(t, err)
			called, err := url.Parse("https://" + string(raw))
			require.NoError(t, err)
			assert.Equal(t, "bedrock.amazonaws.com", called.Host)
			assert.Equal(t, "/", called.Path)
			want := url.Values{
				"Action": {"CallWithBearerToken"}, "Version": {"1"}, "X-Amz-Algorithm": {"AWS4-HMAC-SHA256"},
				"X-Amz-Credential": {"AKIDMADEUP/20261227/eu-west-1/bedrock/aws4_request"}, "X-Amz-Date": {"20261227T010203Z"},
				"X-Amz-Expires": {"43200"}, "X-Amz-SignedHeaders": {"host"}, "X-Amz-Signature": {c.signature},
			}
			if c.session != "" {
				want.Set("X-Amz-Security-Token", c.session)
			}
			assert.Equal(t, want, called.Query())
		})
	}
}

func TestRenew_MakesAnotherBeforeTheKeyEnds(t *testing.T) {
	p := placeOf(t, map[string]string{settings: bedrock, ".aws/credentials": "[work]\naws_access_key_id = A\naws_secret_access_key = b\n"})
	require.NoError(t, p.Renew(t.Context()))
	first := p.key(t)

	p.now = p.now.Add(11*time.Hour + 49*time.Minute)
	require.NoError(t, p.Renew(t.Context()))
	assert.Equal(t, first, p.key(t))
	p.now = p.now.Add(2 * time.Minute)
	require.NoError(t, p.Renew(t.Context()))
	second := p.key(t)
	assert.NotEqual(t, first, second)

	// Signed out, the key is used to its end and no longer.
	require.NoError(t, os.Remove(filepath.Join(p.home, ".aws/credentials")))
	p.now = p.now.Add(11*time.Hour + 55*time.Minute)
	require.ErrorIs(t, p.Renew(t.Context()), cloudkey.ErrSignIn)
	assert.Equal(t, second, p.key(t))
	p.now = p.now.Add(5 * time.Minute)
	assert.Empty(t, p.key(t))
}

func TestRead_AnswersTheKeyOfTheSettingsNamedNowAlone(t *testing.T) {
	p := placeOf(t, map[string]string{settings: bedrock, ".aws/credentials": "[work]\naws_access_key_id = A\naws_secret_access_key = b\n"})
	require.NoError(t, p.Renew(t.Context()))
	require.NotEmpty(t, p.key(t))

	p.write(t, settings, strings.Replace(bedrock, `"work"`, `"another"`, 1))
	assert.Empty(t, p.key(t))
	require.ErrorIs(t, p.Renew(t.Context()), cloudkey.ErrSignIn)
	p.write(t, settings, strings.Replace(bedrock, `"AWS_PROFILE": "work"`, `"AWS_BEARER_TOKEN_BEDROCK": "typed"`, 1))
	require.NoError(t, p.Renew(t.Context()))
	assert.Equal(t, "typed", p.key(t))
}

const vertex = `{"env": {"CLAUDE_CODE_USE_VERTEX": "1", "CLOUD_ML_REGION": "global", "ANTHROPIC_VERTEX_PROJECT_ID": "our-project", "ANTHROPIC_MODEL": "m"}}`

const authorized = `{"type": "authorized_user", "client_id": "c", "client_secret": "s", "refresh_token": "made-up-refresh"}`

// google serves Google's token endpoint to the made-up credentials, which
// are those `gcloud auth application-default login` writes: the library
// asks its one address, whatever the file holds.
type google struct {
	// asking is run while a token is asked for.
	asking  func()
	refused bool
	asked   url.Values
}

func (g *google) RoundTrip(r *http.Request) (*http.Response, error) {
	if g.asking != nil {
		g.asking()
	}
	body, _ := io.ReadAll(r.Body)
	g.asked, _ = url.ParseQuery(string(body))
	g.asked.Set("at", r.URL.String())
	w := httptest.NewRecorder()
	w.Header().Set("Content-Type", "application/json")
	if g.refused {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"error": "invalid_grant", "error_description": "ada@example.com"}`)
	} else {
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "made-up-access", "expires_in": 3600, "token_type": "Bearer"})
	}
	return w.Result(), nil
}

func TestRenew_AsksGoogleWithTheOwnersCredentials(t *testing.T) {
	for name, c := range map[string]struct{ at, settings string }{
		"gcloud's own": {".config/gcloud/application_default_credentials.json", vertex},
		"those named":  {"ours.json", ""},
	} {
		t.Run(name, func(t *testing.T) {
			p := placeOf(t, map[string]string{c.at: authorized})
			p.now = time.Now()
			if c.settings == "" {
				c.settings = strings.Replace(vertex, `"env": {`, `"env": {"GOOGLE_APPLICATION_CREDENTIALS": "`+filepath.Join(p.home, c.at)+`",`, 1)
			}
			p.write(t, settings, c.settings)
			g := &google{}
			ctx := cloudkey.WithClient(t.Context(), &http.Client{Transport: g})

			require.NoError(t, p.Renew(ctx))

			assert.Equal(t, "made-up-access", p.key(t))
			assert.Equal(t, "made-up-refresh", g.asked.Get("refresh_token"))
			assert.Equal(t, "https://oauth2.googleapis.com/token", g.asked.Get("at"))
			p.now = p.now.Add(55 * time.Minute)
			g.refused = true
			err := p.Renew(ctx)
			require.ErrorIs(t, err, cloudkey.ErrSignIn)
			assert.NotContains(t, err.Error(), "ada")
		})
	}
	p := placeOf(t, map[string]string{settings: vertex})
	require.ErrorIs(t, p.Renew(t.Context()), cloudkey.ErrSignIn)
}

// The command is the settings', as they have it, and only a sign-in runs it.
func TestSignIn_RunsTheCommandOfTheSettingsAndNothingElseDoes(t *testing.T) {
	refresh := `printf '[work]\naws_access_key_id = A\naws_secret_access_key = b\n' > \"$HOME/.aws/credentials\"; echo ran >> \"$HOME/ran\"`
	p := placeOf(t, map[string]string{
		settings:      strings.Replace(bedrock, `{"env"`, `{"awsAuthRefresh": "`+strings.ReplaceAll(refresh, `\n`, `\\n`)+`", "env"`, 1),
		".aws/config": "",
		// A folder a bot or a project has says nothing.
		"work/.claude/settings.json": `{"awsAuthRefresh": "echo other >> \"$HOME/ran\""}`,
	})
	ran := func() string {
		raw, _ := os.ReadFile(filepath.Join(p.home, "ran"))
		return string(raw)
	}
	assert.Empty(t, p.key(t))
	require.ErrorIs(t, p.Renew(t.Context()), cloudkey.ErrSignIn)
	require.Empty(t, ran())

	require.NoError(t, p.SignIn(t.Context()))

	assert.Equal(t, "ran\n", ran())
	assert.NotEmpty(t, p.key(t))
	p.write(t, settings, strings.Replace(bedrock, `{"env"`, `{"awsAuthRefresh": "echo a-secret; exit 1", "env"`, 1))
	err := p.SignIn(t.Context())
	require.ErrorIs(t, err, cloudkey.ErrSignIn)
	assert.NotContains(t, err.Error(), "a-secret")
	p.write(t, settings, bedrock)
	require.ErrorIs(t, p.SignIn(t.Context()), cloudkey.ErrNoRefresh)
	ended, cancel := context.WithCancel(t.Context())
	cancel()
	p.write(t, settings, strings.Replace(bedrock, `{"env"`, `{"awsAuthRefresh": "sleep 60", "env"`, 1))
	require.Error(t, p.SignIn(ended), "it ends with the app")
}

func TestDrop_ForgetsTheKeyAndOneBeingMade(t *testing.T) {
	p := placeOf(t, map[string]string{settings: bedrock, ".aws/credentials": "[work]\naws_access_key_id = A\naws_secret_access_key = b\n"})
	require.NoError(t, p.Renew(t.Context()))
	require.NotEmpty(t, p.key(t))

	p.Drop()

	assert.Empty(t, p.key(t))

	// Dropped while Google is asked, what it answers is not kept.
	p = placeOf(t, map[string]string{settings: vertex, ".config/gcloud/application_default_credentials.json": authorized})
	p.now = time.Now()
	g := &google{asking: p.Drop}
	require.NoError(t, p.Renew(cloudkey.WithClient(t.Context(), &http.Client{Transport: g})))
	require.NotEmpty(t, g.asked)
	assert.Empty(t, p.key(t))
}

func TestRenew_MakesNoKeyForSettingsThatSignInAnotherWay(t *testing.T) {
	p := placeOf(t, map[string]string{
		settings:           strings.Replace(bedrock, `"env": {`, `"awsCredentialExport": "x", "awsAuthRefresh": "echo ran >> \"$HOME/ran\"", "env": {`, 1),
		".aws/credentials": "[work]\naws_access_key_id = A\naws_secret_access_key = b\n",
	})

	require.NoError(t, p.Renew(t.Context()))

	found, err := p.Read()
	require.NoError(t, err)
	require.NotNil(t, found.Unusable)
	assert.Empty(t, found.Key)
	require.ErrorIs(t, p.SignIn(t.Context()), cloudkey.ErrNoRefresh)
	assert.NoFileExists(t, filepath.Join(p.home, "ran"))
}

// An app opened from a menu has a short PATH, and the cloud's tool is
// installed outside it.
func TestSignIn_FindsAToolInstalledOutsideTheAppsPATH(t *testing.T) {
	p := placeOf(t, map[string]string{
		settings:           strings.Replace(bedrock, `{"env"`, `{"awsAuthRefresh": "made-up-tool", "env"`, 1),
		".aws/credentials": "[work]\naws_access_key_id = A\naws_secret_access_key = b\n",
	})
	p.write(t, ".local/bin/made-up-tool", "#!/bin/sh\n: > \"$HOME/ran\"\n")
	require.NoError(t, os.Chmod(filepath.Join(p.home, ".local/bin/made-up-tool"), 0o700))
	t.Setenv("PATH", "/usr/bin:/bin")

	require.NoError(t, p.SignIn(t.Context()))

	assert.FileExists(t, filepath.Join(p.home, "ran"))
}
