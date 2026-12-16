package registration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/api/daemon/v1alpha1/reference"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/registration"
	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/grn"
	"github.com/garamsh/garam/lib/session"
)

const token = "one-time-secret-token"

// api is garam's public API as far as connecting a PC reaches it: the
// device grant, one organization's connector installation, the
// permission checks and the instance's creation. role is what the
// person is in every organization: "owner", "admin" or "member".
type api struct {
	mu        sync.Mutex
	orgs      []string
	role      string
	installed bool
	hosting   bool
	writes    []string
}

// may is the API's role rule for the three actions hosting takes.
func (f *api) may(action string) bool {
	switch f.role {
	case "owner":
		return true
	case "admin":
		return action == "iam:instance.register"
	}
	return false
}

func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (f *api) installation(org string) map[string]any {
	return map[string]any{"grn": grn.New(org, "installation", "garam-bot-connector").String(), "botHosting": f.hosting}
}

func (f *api) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api")
	switch path {
	case "/v1/auth/device":
		reply(w, 200, map[string]any{"device_code": "d", "user_code": "ABCD", "verification_uri": "/device",
			"verification_uri_complete": "/device", "expires_in": 600, "interval": 0})
		return
	case "/v1/auth/device/token":
		reply(w, 200, map[string]any{"access_token": "access-1", "token_type": "Bearer", "expires_in": 3600,
			"refresh_token": "refresh-1", "refresh_token_expires_in": 86400})
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	parts := strings.Split(strings.Trim(strings.TrimPrefix(path, "/v1"), "/"), "/")
	forbidden := func() { reply(w, 403, map[string]any{"kind": "x", "detail": "not allowed"}) }
	missing := func() { reply(w, 404, map[string]any{"kind": "x", "detail": "no such installation"}) }
	switch {
	case path == "/v1/orgs":
		out := []map[string]any{}
		for _, o := range f.orgs {
			out = append(out, map[string]any{"grn": grn.Org(o).String(), "name": o + " Inc", "createdAt": time.Unix(0, 0)})
		}
		reply(w, 200, map[string]any{"organizations": out})
	case len(parts) == 3 && parts[2] == "permission-checks":
		var body struct {
			Checks []map[string]any `json:"checks"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		results := []map[string]any{}
		for _, c := range body.Checks {
			decision := "deny"
			if f.may(c["action"].(string)) {
				decision = "allow"
			}
			results = append(results, map[string]any{"action": c["action"], "decision": decision})
		}
		reply(w, 200, map[string]any{"results": results})
	case len(parts) == 3 && parts[2] == "installations" && r.Method == http.MethodPost:
		if !f.may("iam:installation.create") {
			forbidden()
			return
		}
		f.installed = true
		f.writes = append(f.writes, "install")
		reply(w, 201, f.installation(parts[1]))
	case len(parts) == 4 && parts[2] == "installations":
		if !f.installed {
			missing()
			return
		}
		reply(w, 200, f.installation(parts[1]))
	case len(parts) == 5 && parts[4] == "bot-hosting":
		if !f.may("iam:installation.update") {
			forbidden()
			return
		}
		f.hosting = true
		f.writes = append(f.writes, "grant")
		reply(w, 200, f.installation(parts[1]))
	case len(parts) == 5 && parts[4] == "instances":
		if !f.may("iam:instance.register") {
			forbidden()
			return
		}
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.writes = append(f.writes, "instance "+body["name"]+" "+body["kind"])
		reply(w, 201, map[string]any{
			"instance":     map[string]any{"grn": grn.New(parts[1], "instance", "i-1").String(), "name": body["name"]},
			"registration": map[string]any{"registrationToken": token, "expiresAt": time.Now().Add(time.Hour)},
		})
	default:
		w.WriteHeader(404)
	}
}

func (f *api) done() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.writes
}

// signedIn is an account client signed in to f.
func signedIn(t *testing.T, f *api) *account.Client {
	t.Helper()
	server := httptest.NewServer(f)
	t.Cleanup(server.Close)
	path, err := account.SessionPath(t.TempDir())
	require.NoError(t, err)
	client := account.New(session.New(account.App, server.URL, path, server.Client()))
	_, err = client.StartSignIn(t.Context())
	require.NoError(t, err)
	require.NoError(t, client.FinishSignIn(t.Context()))
	return client
}

// listen serves handler on a socket the environment names. The
// socket's folder is short, which a socket path has to be.
func listen(t *testing.T, handler http.Handler) {
	t.Helper()
	dir, err := os.MkdirTemp("", "reg-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "api.sock")
	listener, err := v1alpha1.Listen(socket, -1)
	require.NoError(t, err)
	server := &http.Server{Handler: handler, ConnContext: v1alpha1.ConnContext}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	t.Setenv(v1alpha1.SocketEnv, socket)
}

// daemon serves the reference daemon, telling the time by now, and
// returns it so a test can restart it.
func daemon(t *testing.T, now func() time.Time) *reference.Server {
	t.Helper()
	server := reference.New(reference.Options{Admitted: []int{os.Getuid()}, Now: now})
	listen(t, server.Handler())
	return server
}

// report is the connector reporting the registration id (REG-5).
func report(t *testing.T, id string, r v1alpha1.Report) {
	t.Helper()
	body, err := json.Marshal(r)
	require.NoError(t, err)
	socket := os.Getenv(v1alpha1.SocketEnv)
	client := &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", socket)
		},
	}}
	resp, err := client.Post("http://daemon"+v1alpha1.Prefix+"/registrations/"+id+"/report",
		"application/json", bytes.NewReader(body))
	require.NoError(t, err)
	_ = resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
}

// bind puts the daemon's `garam` binding, as the connector keeps it
// once it is registered.
func bind(t *testing.T) {
	t.Helper()
	body, err := json.Marshal(map[string]string{"name": "garam",
		"botTokenUrl": "https://127.0.0.1:8445/token", "trust": "pem"})
	require.NoError(t, err)
	request, err := http.NewRequest(http.MethodPut,
		"http://daemon"+v1alpha1.Prefix+"/bindings/garam", bytes.NewReader(body))
	require.NoError(t, err)
	request.Header.Set("Content-Type", "application/json")
	call(t, request)
}

// unbind removes the daemon's `garam` binding, as the connector does
// once garam withdraws its record's key.
func unbind(t *testing.T) {
	t.Helper()
	request, err := http.NewRequest(http.MethodDelete,
		"http://daemon"+v1alpha1.Prefix+"/bindings/garam", nil)
	require.NoError(t, err)
	call(t, request)
}

// call makes request of the daemon's socket and checks it answered.
func call(t *testing.T, request *http.Request) {
	t.Helper()
	socket := os.Getenv(v1alpha1.SocketEnv)
	client := &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", socket)
		},
	}}
	resp, err := client.Do(request)
	require.NoError(t, err)
	_ = resp.Body.Close()
	require.Less(t, resp.StatusCode, 300)
}

func connector(t *testing.T, f *api) *registration.Connector {
	t.Helper()
	return registration.New(signedIn(t, f), place.New(nil))
}

func TestConnectHandsTheNewPlacesTokenToTheDaemon(t *testing.T) {
	var logged bytes.Buffer
	// SetDefault routes package log here too.
	previous, output := slog.Default(), log.Writer()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
	t.Cleanup(func() { slog.SetDefault(previous); log.SetOutput(output) })
	daemon(t, nil)
	f := &api{orgs: []string{"acme"}, role: "owner"}
	c := connector(t, f)

	orgs, err := c.Orgs(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []account.Org{{ID: "acme", Name: "acme Inc"}}, orgs)

	got, err := c.Connect(t.Context(), "acme", "desk")
	require.NoError(t, err)
	assert.Equal(t, []string{"install", "grant", "instance desk pc"}, f.done())
	assert.Equal(t, "i-1", got.Place.Instance)
	assert.Equal(t, place.RegistrationPending, got.Registration.State)
	page, err := json.Marshal(got)
	require.NoError(t, err)
	assert.NotContains(t, string(page), token)

	// The connector's side: it claims the token the app posted.
	claimed, err := place.New(nil).Claim(t.Context(), got.Registration.ID)
	require.NoError(t, err)
	assert.Equal(t, token, claimed)
	progress, err := c.Progress(t.Context(), got.Registration.ID)
	require.NoError(t, err)
	assert.Equal(t, place.RegistrationClaimed, progress.State)

	report(t, got.Registration.ID, v1alpha1.Report{State: v1alpha1.RegistrationRegistered, Message: "registered"})
	progress, err = c.Progress(t.Context(), got.Registration.ID)
	require.NoError(t, err)
	assert.Equal(t, place.Registration{
		ID: got.Registration.ID, State: place.RegistrationRegistered, Message: "registered",
	}, progress)
	assert.NotContains(t, logged.String(), token)
}

func TestProgressReadsTheConnectorsFailure(t *testing.T) {
	daemon(t, nil)
	c := connector(t, &api{orgs: []string{"acme"}, role: "admin", installed: true, hosting: true})
	got, err := c.Connect(t.Context(), "acme", "desk")
	require.NoError(t, err)
	_, err = place.New(nil).Claim(t.Context(), got.Registration.ID)
	require.NoError(t, err)
	report(t, got.Registration.ID, v1alpha1.Report{State: v1alpha1.RegistrationFailed, Message: "garam refused the token"})

	progress, err := c.Progress(t.Context(), got.Registration.ID)

	require.NoError(t, err)
	assert.Equal(t, place.RegistrationFailed, progress.State)
	assert.Equal(t, "garam refused the token", progress.Message)
}

func TestProgressReadsATokenNobodyClaimedAsExpired(t *testing.T) {
	var mu sync.Mutex
	now := time.Now()
	daemon(t, func() time.Time { mu.Lock(); defer mu.Unlock(); return now })
	c := connector(t, &api{orgs: []string{"acme"}, role: "owner"})
	got, err := c.Connect(t.Context(), "acme", "")
	require.NoError(t, err)

	mu.Lock()
	now = now.Add(time.Hour + time.Minute)
	mu.Unlock()
	progress, err := c.Progress(t.Context(), got.Registration.ID)

	require.NoError(t, err)
	assert.Equal(t, place.RegistrationExpired, progress.State)
}

func TestProgressOfARegistrationTheDaemonDroppedSaysSo(t *testing.T) {
	daemon(t, nil)

	_, err := connector(t, &api{}).Progress(t.Context(), "gone")

	assert.ErrorIs(t, err, place.ErrNoRegistration)
}

func TestConnectedFollowsTheDaemonsGaramBindingAcrossARestart(t *testing.T) {
	server := daemon(t, nil)
	c := connector(t, &api{orgs: []string{"acme"}, role: "owner"})
	connected := func() bool {
		t.Helper()
		got, err := c.Connected(t.Context())
		require.NoError(t, err)
		return got
	}
	assert.False(t, connected(), "nothing is bound")

	// The connector keeps the binding once it is registered, whether or
	// not a Bot is declared.
	bind(t)
	assert.True(t, connected())

	// A restarted daemon drops its registrations and keeps its
	// bindings (DMN-4), so the PC is still connected.
	server.Restart()
	assert.True(t, connected())

	// The connector drops the binding once garam withdraws its
	// record's key, so the app offers Connect again.
	unbind(t)
	assert.False(t, connected(), "a binding the daemon no longer holds")
}

func TestOrgs(t *testing.T) {
	for _, c := range []struct {
		name string
		api  *api
		want error
	}{
		{"no organization", &api{role: "owner"}, account.ErrNoOrg},
		{"member", &api{orgs: []string{"acme"}, role: "member", installed: true, hosting: true}, account.ErrNotAllowed},
		{"admin of an organization without the app", &api{orgs: []string{"acme"}, role: "admin"}, account.ErrNotAllowed},
		{"admin where hosting is not granted", &api{orgs: []string{"acme"}, role: "admin", installed: true}, account.ErrNotAllowed},
		{"admin where it is", &api{orgs: []string{"acme"}, role: "admin", installed: true, hosting: true}, nil},
		{"owner where hosting is not granted", &api{orgs: []string{"acme"}, role: "owner", installed: true}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			orgs, err := connector(t, c.api).Orgs(t.Context())

			if c.want != nil {
				assert.ErrorIs(t, err, c.want)
				return
			}
			require.NoError(t, err)
			assert.Len(t, orgs, 1)
		})
	}
}

func TestConnectRefusedByGaramPostsNothing(t *testing.T) {
	daemon(t, nil)
	f := &api{orgs: []string{"acme"}, role: "member"}

	_, err := connector(t, f).Connect(t.Context(), "acme", "desk")

	assert.True(t, errorx.IsKind(err, errorx.KindPermissionDenied), "got %v", err)
	assert.Empty(t, f.done())
}

func TestConnectCreatesNothingForAnUnsupportedDaemon(t *testing.T) {
	listen(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		reply(w, 200, map[string]any{"versions": []map[string]any{{"version": "v1alpha1", "specRelease": "0.0.4"}}})
	}))
	f := &api{orgs: []string{"acme"}, role: "owner"}

	_, err := connector(t, f).Connect(t.Context(), "acme", "desk")

	assert.ErrorIs(t, err, place.ErrUnsupported)
	assert.Empty(t, f.done())
}

func TestConnectDoesNotNameTheTokenWhereTheDaemonRefusesIt(t *testing.T) {
	listen(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == v1alpha1.VersionsPath {
			reply(w, 200, map[string]any{"versions": []map[string]any{{"version": "v1alpha1", "specRelease": "0.2.0"}}})
			return
		}
		reply(w, 503, map[string]any{"error": "temporarily_unavailable", "message": "stopping"})
	}))

	_, err := connector(t, &api{orgs: []string{"acme"}, role: "owner"}).Connect(t.Context(), "acme", "desk")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "the place desk was created")
	assert.NotContains(t, err.Error(), token)
	code, params, ok := errorx.CodeOf(err)
	assert.True(t, ok)
	assert.Equal(t, "registration.token_not_delivered", code)
	assert.Equal(t, map[string]string{"name": "desk"}, params)
}
