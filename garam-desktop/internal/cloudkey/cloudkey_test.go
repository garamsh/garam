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
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/claudesettings"
	"github.com/garamsh/garam/garam-desktop/internal/cloudkey"
)

// place is a home of files made for one test, which is HOME too, and
// the clock the keys are made by.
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

// The signatures are what botocore 2.37.9's SigV4QueryAuth makes, as
// AWS's own token generator for Python does, of the same credentials,
// address and time.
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

// google serves Google's token endpoint to the made-up credentials,
// which are those `gcloud auth application-default login` writes: the
// library asks its one address, whatever the file holds.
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

// The command is the settings', as they have it, and only a sign-in
// runs it.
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
	err = p.SignIn(t.Context())
	require.ErrorIs(t, err, cloudkey.ErrUnusable)
	assert.ErrorContains(t, err, "awsCredentialExport")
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

// tokens answers a token of its own to each ask.
type tokens struct {
	mu    sync.Mutex
	asked int
	// held is waited on before an answer, where it is set.
	held chan struct{}
}

func (g *tokens) RoundTrip(r *http.Request) (*http.Response, error) {
	g.mu.Lock()
	g.asked++
	n := g.asked
	g.mu.Unlock()
	if g.held != nil {
		select {
		case <-g.held:
		case <-r.Context().Done():
			return nil, r.Context().Err()
		}
	}
	w := httptest.NewRecorder()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "token-" + strconv.Itoa(n), "expires_in": 3600, "token_type": "Bearer"})
	return w.Result(), nil
}

func (g *tokens) count() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.asked
}

const adc = ".config/gcloud/application_default_credentials.json"

func vertexPlace(t *testing.T, refresh string) *place {
	t.Helper()
	content := vertex
	if refresh != "" {
		content = strings.Replace(vertex, `{"env"`, `{"gcpAuthRefresh": "`+refresh+`", "env"`, 1)
	}
	p := placeOf(t, map[string]string{settings: content, adc: authorized})
	p.now = time.Now()
	return p
}

// A sign-in may be as another account, in the same profile or file, so
// a key is made anew however good the one before.
func TestSignIn_MakesAKeyAnew(t *testing.T) {
	p := vertexPlace(t, "true")
	g := &tokens{}
	ctx := cloudkey.WithClient(t.Context(), &http.Client{Transport: g})
	require.NoError(t, p.Renew(ctx))
	require.Equal(t, "token-1", p.key(t))

	require.NoError(t, p.SignIn(ctx))

	assert.Equal(t, "token-2", p.key(t))
}

// Someone who signs in as another in a terminal changes the file.
func TestRenew_MakesAKeyAnewWhereItsFilesChanged(t *testing.T) {
	p := vertexPlace(t, "")
	g := &tokens{}
	ctx := cloudkey.WithClient(t.Context(), &http.Client{Transport: g})
	require.NoError(t, p.Renew(ctx))
	require.NoError(t, p.Renew(ctx))
	require.Equal(t, 1, g.count())

	p.write(t, adc, strings.Replace(authorized, "made-up-refresh", "another-refresh-of-another", 1))
	assert.Equal(t, "token-1", p.key(t), "used until the next is made")
	require.NoError(t, p.Renew(ctx))

	assert.Equal(t, "token-2", p.key(t))
}

func TestRenew_MakesOneKeyAtATimeAndGivesUp(t *testing.T) {
	p := vertexPlace(t, "")
	g := &tokens{held: make(chan struct{})}
	ctx := cloudkey.WithClient(t.Context(), &http.Client{Transport: g})
	done := make(chan error, 2)
	go func() { done <- p.Renew(ctx) }()
	require.Eventually(t, func() bool { return g.count() == 1 }, 10*time.Second, time.Millisecond)
	short, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()

	require.ErrorIs(t, p.Renew(short), context.DeadlineExceeded, "one that waits leaves with its context")
	go func() { done <- p.Renew(ctx) }()
	close(g.held)

	require.NoError(t, <-done)
	require.NoError(t, <-done)
	assert.Equal(t, 1, g.count())
}

func TestRenew_BoundsWhatItAsksOfTheCloud(t *testing.T) {
	p := vertexPlace(t, "")
	cloudkey.SetLimit(p.Keys, 50*time.Millisecond)
	g := &tokens{held: make(chan struct{})}
	defer close(g.held)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	require.ErrorIs(t, p.Renew(cloudkey.WithClient(ctx, &http.Client{Transport: g})), cloudkey.ErrSignIn)
	require.NoError(t, ctx.Err())
}

func TestSignIn_RunsOneAtATimeAndEndsWhatItStarted(t *testing.T) {
	p := vertexPlace(t, `: > \"$HOME/started\"; (sleep 1; : > \"$HOME/outlived\") & sleep 60`)
	ctx, cancel := context.WithCancel(t.Context())
	first := make(chan error, 1)
	go func() { first <- p.SignIn(ctx) }()
	require.Eventually(t, func() bool {
		_, err := os.Stat(filepath.Join(p.home, "started"))
		return err == nil
	}, 10*time.Second, time.Millisecond)

	require.ErrorIs(t, p.SignIn(t.Context()), cloudkey.ErrSigningIn)
	cancel()
	require.ErrorIs(t, <-first, cloudkey.ErrSignIn)
	time.Sleep(1500 * time.Millisecond)

	assert.NoFileExists(t, filepath.Join(p.home, "outlived"))
}

func TestSignIn_GivesTheCommandTheSettingsEnvironment(t *testing.T) {
	refresh := `printf '%s %s %s' \"$AWS_PROFILE\" \"$AWS_REGION\" \"$OURS\" > \"$HOME/seen\"`
	content := strings.Replace(bedrock, `{"env": {`, `{"awsAuthRefresh": "`+refresh+`", "env": {"OURS": 7,`, 1)
	p := placeOf(t, map[string]string{settings: content, ".aws/credentials": "[work]\naws_access_key_id = A\naws_secret_access_key = b\n"})

	require.NoError(t, p.SignIn(t.Context()))

	seen, err := os.ReadFile(filepath.Join(p.home, "seen"))
	require.NoError(t, err)
	assert.Equal(t, "work eu-west-1 7", string(seen))
}

// The app stops using the cloud while the owner is in the browser.
func TestSignIn_KeepsNoKeyDroppedWhileItRan(t *testing.T) {
	p := vertexPlace(t, `: > \"$HOME/started\"; while [ ! -e \"$HOME/go\" ]; do sleep 0.01; done`)
	g := &tokens{}
	done := make(chan error, 1)
	go func() { done <- p.SignIn(cloudkey.WithClient(t.Context(), &http.Client{Transport: g})) }()
	require.Eventually(t, func() bool {
		_, err := os.Stat(filepath.Join(p.home, "started"))
		return err == nil
	}, 10*time.Second, time.Millisecond)

	p.Drop()
	p.write(t, "go", "")

	require.NoError(t, <-done)
	assert.Empty(t, p.key(t))
	assert.Zero(t, g.count())
}

func TestSignIn_IsByHandOnWindows(t *testing.T) {
	p := vertexPlace(t, `: > \"$HOME/ran\"`)
	cloudkey.SetSystem(p.Keys, "windows")
	t.Setenv("APPDATA", filepath.Join(p.home, "roaming"))

	require.ErrorIs(t, p.SignIn(t.Context()), cloudkey.ErrByHand)
	assert.NoFileExists(t, filepath.Join(p.home, "ran"))

	p.write(t, "roaming/gcloud/application_default_credentials.json", authorized)
	g := &tokens{}
	require.NoError(t, p.Renew(cloudkey.WithClient(t.Context(), &http.Client{Transport: g})))
	assert.Equal(t, "token-1", p.key(t))
}

// A file of Google credentials says who is asked, and is sent what it
// names: only Google is asked, by the kinds the app knows.
func TestRead_TakesNoCredentialsThatAskAnotherThanGoogle(t *testing.T) {
	external := func(token, source string) string {
		return `{"type": "external_account", "audience": "a", "subject_token_type": "t", "token_url": "` + token + `", "credential_source": ` + source + `}`
	}
	const sts, file = "https://sts.googleapis.com/v1/token", `{"file": "/tmp/made-up"}`
	for name, c := range map[string]struct {
		content string
		taken   bool
	}{
		"gcloud's":              {authorized, true},
		"a service account":     {`{"type": "service_account", "token_uri": "https://oauth2.googleapis.com/token"}`, true},
		"an older address":      {`{"type": "service_account", "token_uri": "https://accounts.google.com/o/oauth2/token"}`, true},
		"a workload's file":     {external(sts, file), true},
		"another token address": {external("https://elsewhere.example/token", file), false},
		"no https":              {external("http://sts.googleapis.com/v1/token", file), false},
		"a name that ends like": {external("https://evilgoogleapis.com/token", file), false},
		"a user before":         {external("https://sts.googleapis.com@elsewhere.example/", file), false},
		"a service's elsewhere": {`{"type": "service_account", "token_uri": "https://elsewhere.example"}`, false},
		"a token from a URL":    {external(sts, `{"url": "http://169.254.169.254/token"}`), false},
		"a command":             {external(sts, `{"executable": {"command": "x"}}`), false},
		"AWS's metadata":        {external(sts, `{"environment_id": "aws1"}`), false},
		"an impersonation":      {`{"type": "impersonated_service_account", "service_account_impersonation_url": "https://elsewhere.example"}`, false},
		"one started elsewhere": {`{"type": "impersonated_service_account", "source_credentials": {"type": "service_account", "token_uri": "https://elsewhere.example"}}`, false},
		"another universe":      {`{"type": "service_account", "universe_domain": "elsewhere.example"}`, false},
		"a kind not known":      {`{"type": "gdch_service_account"}`, false},
	} {
		t.Run(name, func(t *testing.T) {
			p := placeOf(t, map[string]string{settings: vertex, adc: c.content})

			found, err := p.Read()

			require.NoError(t, err)
			if c.taken {
				assert.Nil(t, found.Unusable)
				return
			}
			require.NotNil(t, found.Unusable)
			assert.Equal(t, claudesettings.OtherCredentials, found.Unusable.Reason)
			g := &tokens{}
			require.NoError(t, p.Renew(cloudkey.WithClient(t.Context(), &http.Client{Transport: g})))
			assert.Zero(t, g.count())
		})
	}
}

// work is a credentials file of the profile the settings name.
const work = "[work]\naws_access_key_id = AKIDMADEUP\naws_secret_access_key = made-up-secret\n"

// ends is a credential_process that answers credentials ending at end,
// and says what it was run with.
func ends(id string, end time.Time) string {
	return `env > "$HOME/env"; echo a-secret >&2; echo '{"Version": 1, "AccessKeyId": "` + id +
		`", "SecretAccessKey": "s", "SessionToken": "t", "Expiration": "` + end.UTC().Format(time.RFC3339) + `"}'`
}

func processPlace(t *testing.T, config string) *place {
	t.Helper()
	p := placeOf(t, map[string]string{settings: bedrock})
	p.now = time.Now()
	p.write(t, ".aws/config", config)
	p.write(t, "run", "#!/bin/sh\n"+ends("AKIDPROCESS", p.now.Add(30*time.Minute))+"\n")
	require.NoError(t, os.Chmod(filepath.Join(p.home, "run"), 0o700))
	return p
}

// signer is the access key a key of Bedrock was signed with.
func signer(t *testing.T, key string) string {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(key, "bedrock-api-key-"))
	require.NoError(t, err)
	called, err := url.Parse("https://" + string(raw))
	require.NoError(t, err)
	id, _, _ := strings.Cut(called.Query().Get("X-Amz-Credential"), "/")
	return id
}

func TestRenew_RunsACredentialProcessWithWhatItNeedsAlone(t *testing.T) {
	p := processPlace(t, "[profile work]\ncredential_process = \"$HOME/run\"\n")
	t.Setenv("OF_THE_APP", "its-own")
	said, err := os.CreateTemp(p.home, "stderr")
	require.NoError(t, err)
	was := os.Stderr
	os.Stderr = said
	defer func() { os.Stderr = was }()

	require.NoError(t, p.Renew(t.Context()))

	assert.Equal(t, "AKIDPROCESS", signer(t, p.key(t)))
	env, err := os.ReadFile(filepath.Join(p.home, "env"))
	require.NoError(t, err)
	assert.NotContains(t, string(env), "OF_THE_APP")
	assert.NotContains(t, string(env), "of-the-app")
	assert.Contains(t, string(env), "AWS_PROFILE=work\n")
	assert.Contains(t, string(env), filepath.Join(p.home, ".local", "bin"))
	heard, err := os.ReadFile(said.Name())
	require.NoError(t, err)
	assert.Empty(t, string(heard))
	// The credentials' own end is the key's.
	p.now = p.now.Add(29 * time.Minute)
	assert.NotEmpty(t, p.key(t))
	p.now = p.now.Add(time.Minute)
	assert.Empty(t, p.key(t))
	// Ones that have ended are no sign-in.
	p.write(t, "run", "#!/bin/sh\n"+ends("AKIDPROCESS", p.now.Add(-time.Minute))+"\n")
	require.ErrorIs(t, p.Renew(t.Context()), cloudkey.ErrSignIn)
}

func TestRenew_AssumesARoleFromACredentialProcess(t *testing.T) {
	var asked string
	sts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "text/xml")
		_, _ = io.WriteString(w, `<AssumeRoleResponse><AssumeRoleResult><Credentials><AccessKeyId>AKIDROLE</AccessKeyId>`+
			`<SecretAccessKey>s</SecretAccessKey><SessionToken>t</SessionToken><Expiration>2099-01-01T00:00:00Z</Expiration>`+
			`</Credentials></AssumeRoleResult></AssumeRoleResponse>`)
	}))
	defer sts.Close()
	p := processPlace(t, "[profile work]\nrole_arn = arn:aws:iam::111111111111:role/made-up\nsource_profile = base\n"+
		"[profile base]\ncredential_process = \"$HOME/run\"\n")
	t.Setenv("AWS_ENDPOINT_URL_STS", sts.URL)

	require.NoError(t, p.Renew(t.Context()))

	assert.Contains(t, asked, "AKIDPROCESS")
	assert.Equal(t, "AKIDROLE", signer(t, p.key(t)))
}

func TestRenew_TakesPastedSessionCredentialsForAnHour(t *testing.T) {
	p := placeOf(t, map[string]string{settings: bedrock, ".aws/credentials": work + "aws_session_token = t\n"})
	require.NoError(t, p.Renew(t.Context()))

	p.now = p.now.Add(59 * time.Minute)
	assert.NotEmpty(t, p.key(t))
	p.now = p.now.Add(time.Minute)
	assert.Empty(t, p.key(t))
}

func TestRenew_ReadsTheProfileFromTheHomeItWasGiven(t *testing.T) {
	for _, file := range []string{".aws/config", ".aws/credentials"} {
		head := map[string]string{".aws/config": "[profile work]", ".aws/credentials": "[work]"}[file]
		p := placeOf(t, map[string]string{settings: bedrock, file: head + strings.TrimPrefix(work, "[work]")})
		t.Setenv("HOME", t.TempDir())

		require.NoError(t, p.Renew(t.Context()), file)
		assert.Equal(t, "AKIDMADEUP", signer(t, p.key(t)))
	}
}

// A profile with no sign-in of its own is not given the machine's.
func TestRenew_AsksNoInstanceMetadata(t *testing.T) {
	var asked atomic.Int32
	metadata := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked.Add(1)
		w.WriteHeader(http.StatusNotFound)
	}))
	defer metadata.Close()
	p := placeOf(t, map[string]string{settings: bedrock, ".aws/config": "[profile work]\nregion = eu-west-1\n"})
	t.Setenv("AWS_EC2_METADATA_SERVICE_ENDPOINT", metadata.URL)
	t.Setenv("AWS_EC2_METADATA_DISABLED", "false")

	require.ErrorIs(t, p.Renew(t.Context()), cloudkey.ErrSignIn)
	assert.Zero(t, asked.Load())
}

// A time with a monotonic reading is compared by that clock, which
// stands still while the PC sleeps.
func TestRenew_KeepsTheEndByTheWallClock(t *testing.T) {
	p := placeOf(t, map[string]string{settings: bedrock, ".aws/credentials": work})
	p.now = time.Now()

	require.NoError(t, p.Renew(t.Context()))

	assert.NotContains(t, cloudkey.Until(p.Keys).String(), "m=")
}
