package declaration_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"encoding/pem"
	"io"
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

	"github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1/reference"
	daemon "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	daemonreference "github.com/garamsh/garam/bot/api/daemon/v1alpha1/reference"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/connector/internal/bottoken"
	bottokendaemonapi "github.com/garamsh/garam/connector/internal/bottoken/daemonapi"
	"github.com/garamsh/garam/connector/internal/declaration"
	"github.com/garamsh/garam/connector/internal/handover/daemonapi"
	"github.com/garamsh/garam/connector/internal/identity"
	"github.com/garamsh/garam/connector/internal/identity/clusterconnection"
	"github.com/garamsh/garam/connector/internal/identity/file"
)

const declarations = "/cluster-connection/v1alpha1/clusters/self/declarations"

// exchange is where the reference server answers the token exchange.
const exchange = "/oauth/token"

// harness is the connector's declarations over both reference servers.
type harness struct {
	t      *testing.T
	garam  *reference.Server
	daemon *daemonapi.Client
	app    *http.Client
	held   identity.Service
	client *clusterconnection.Client
	url    string
	root   []byte
	log    *bytes.Buffer
	// socket is the daemon's, for a client of its bindings.
	socket string
	// namespace is the daemon's.
	namespace string

	mu sync.Mutex
	// faults are the statuses the next declarations reads answer.
	faults []int
	reads  int
	// revoked is set to answer the exchange as garam does a record
	// whose key it withdrew: invalid_client marked `client_revoked`.
	revoked bool
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	h := &harness{t: t, log: &bytes.Buffer{}}
	listening := httptest.NewUnstartedServer(nil)
	h.url = "https://" + listening.Listener.Addr().String()
	h.garam = reference.New(reference.Config{BaseURL: h.url,
		PageSize: 2, RegistrationLimit: 100, Now: time.Now,
		Random: rand.Reader})
	served := h.garam.Handler()
	listening.Config.Handler = http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			var status int
			h.mu.Lock()
			if r.URL.Path == declarations {
				h.reads++
				if len(h.faults) > 0 {
					status, h.faults = h.faults[0], h.faults[1:]
				}
			}
			revoked := h.revoked
			h.mu.Unlock()
			if status == 0 {
				if revoked && r.URL.Path == exchange {
					serveRevoked(w, r, served)
					return
				}
				served.ServeHTTP(w, r)
				return
			}
			w.Header().Set("Retry-After", "7")
			w.WriteHeader(status)
		})
	listening.StartTLS()
	t.Cleanup(listening.Close)
	h.root = pem.EncodeToMemory(&pem.Block{
		Type: "CERTIFICATE", Bytes: listening.Certificate().Raw})
	var err error
	h.client, err = clusterconnection.New(clusterconnection.Config{
		BaseURL: h.url, Version: "test", RootPEM: h.root})
	require.NoError(t, err)
	store, err := file.Open(filepath.Join(t.TempDir(), "state"),
		slog.Default())
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, store.Close()) })
	h.held, err = identity.NewService(context.Background(),
		identity.Config{Store: store, Garam: h.client})
	require.NoError(t, err)
	h.startDaemon()
	h.namespace, err = h.daemon.Namespace(context.Background())
	require.NoError(t, err)
	return h
}

// revoke makes the exchange answer as garam does a record whose key it
// withdrew: invalid_client marked `client_revoked`.
func (h *harness) revoke() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.revoked = true
}

// serveRevoked answers the exchange through served, marking an
// invalid_client with the reason garam gives a record whose key it
// withdrew, which the reference server does not carry.
func serveRevoked(w http.ResponseWriter, r *http.Request, served http.Handler) {
	recorder := httptest.NewRecorder()
	served.ServeHTTP(recorder, r)
	body := recorder.Body.Bytes()
	if bytes.Contains(body, []byte(`"invalid_client"`)) {
		body = []byte(`{"error":"invalid_client","reason":"client_revoked"}`)
	}
	for name, values := range recorder.Header() {
		w.Header()[name] = values
	}
	w.WriteHeader(recorder.Code)
	_, _ = w.Write(body)
}

func (h *harness) startDaemon() {
	h.t.Helper()
	// A socket's path is short, which t.TempDir's is not.
	dir, err := os.MkdirTemp("", "d")
	require.NoError(h.t, err)
	h.t.Cleanup(func() { assert.NoError(h.t, os.RemoveAll(dir)) })
	socket := filepath.Join(dir, "run", "api.sock")
	listener, err := daemon.Listen(socket, -1)
	require.NoError(h.t, err)
	server := daemonreference.New(daemonreference.Options{
		Admitted: []int{os.Getuid()}})
	ctx, cancel := context.WithCancel(context.Background())
	served := make(chan error, 1)
	go func() {
		served <- daemonreference.Serve(ctx, listener, server.Handler())
	}()
	h.t.Cleanup(func() { cancel(); <-served })
	h.socket = socket
	h.daemon = daemonapi.New(socket)
	h.app = &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", socket)
		},
	}}
}

// send makes a request of the daemon's as the desktop app does.
func (h *harness) send(method, path string, body []byte) {
	h.t.Helper()
	request, err := http.NewRequest(method,
		"http://localhost/daemon/v1alpha1"+path, bytes.NewReader(body))
	require.NoError(h.t, err)
	request.Header.Set("Content-Type", "application/json")
	response, err := h.app.Do(request)
	require.NoError(h.t, err)
	read, err := io.ReadAll(response.Body)
	require.NoError(h.t, err)
	require.NoError(h.t, response.Body.Close())
	require.Less(h.t, response.StatusCode, 300, string(read))
}

// bind puts the `garam` binding.
func (h *harness) bind() {
	h.t.Helper()
	body, err := json.Marshal(daemon.Binding{Name: "garam",
		BotTokenURL: h.url + "/token", Trust: string(h.root)})
	require.NoError(h.t, err)
	h.send(http.MethodPut, "/bindings/garam", body)
}

func (h *harness) fix(action string,
	q reference.FixtureRequest) map[string]any {
	h.t.Helper()
	body, err := json.Marshal(q)
	require.NoError(h.t, err)
	recorder := httptest.NewRecorder()
	h.garam.Fixture().ServeHTTP(recorder, httptest.NewRequest(
		http.MethodPost, "/"+action, bytes.NewReader(body)))
	require.Equal(h.t, http.StatusOK, recorder.Code, recorder.Body.String())
	answered := map[string]any{}
	require.NoError(h.t, json.Unmarshal(recorder.Body.Bytes(), &answered))
	return answered
}

// register registers as record grn, or a new one where it is empty.
func (h *harness) register(grn string) string {
	h.t.Helper()
	minted := h.fix("mint-token",
		reference.FixtureRequest{Cluster: reference.GRN(grn)})
	record, err := h.held.Register(context.Background(),
		identity.RegistrationToken(minted["registrationToken"].(string)))
	require.NoError(h.t, err)
	return string(record.GRN)
}

func (h *harness) bot(namespace, name, role string) json.RawMessage {
	h.t.Helper()
	encoded, err := json.Marshal(map[string]any{
		"apiVersion": "bot.garam.sh/v1alpha1", "kind": "Bot",
		"metadata": map[string]any{"namespace": namespace, "name": name},
		"spec": map[string]any{
			"persona": map[string]any{"role": role},
			"agent":   map[string]any{"harness": "claude-code"},
		}})
	require.NoError(h.t, err)
	return encoded
}

// declare declares a Bot on record grn, again where id is set.
func (h *harness) declare(grn, id, name, role string) string {
	h.t.Helper()
	return h.fix("declare", reference.FixtureRequest{
		Cluster: reference.GRN(grn), ID: id,
		Object: h.bot(h.namespace, name, role)})["id"].(string)
}

// service answers a Service as a started process holds one.
func (h *harness) service() declaration.Service {
	wait := time.Duration(0)
	return declaration.NewService(declaration.Config{
		Feed: h.client, Identity: h.held, Place: h.daemon, Wait: &wait,
		Log: slog.New(slog.NewTextHandler(h.log, nil))})
}

// step steps until the pages read leave nothing to follow.
func (h *harness) step(s declaration.Service) {
	h.t.Helper()
	for range 4 {
		require.NoError(h.t, s.Step(context.Background()))
	}
}

// objects answers the daemon's objects by name.
func (h *harness) objects() map[string]declaration.Object {
	h.t.Helper()
	listed, err := h.daemon.Objects(context.Background())
	require.NoError(h.t, err)
	out := map[string]declaration.Object{}
	for _, object := range listed {
		out[object.Name] = object
	}
	return out
}

func results(s declaration.Service) map[string]declaration.Result {
	out := map[string]declaration.Result{}
	for id, outcome := range s.Outcomes().ByID {
		out[id] = outcome.Result
	}
	return out
}

// A registered connector keeps the daemon's `garam` binding even where
// no Bot is declared, so the desktop app reads this PC as connected
// (garam#2227).
func TestStep_KeepsTheBindingWhereNoBotIsDeclared(t *testing.T) {
	h := newHarness(t)
	h.register("")
	wait := time.Duration(0)
	bindings := bottokendaemonapi.New(h.socket)
	s := declaration.NewService(declaration.Config{
		Feed: h.client, Identity: h.held, Place: h.daemon, Wait: &wait,
		Binder: bottoken.NewBinder(bindings, h.url+"/token", string(h.root),
			slog.New(slog.NewTextHandler(h.log, nil)))})

	require.NoError(t, s.Step(context.Background()))

	held, ok, err := bindings.Binding(context.Background(), bottoken.BindingName)
	require.NoError(t, err)
	require.True(t, ok, "the connector is registered, so the daemon holds its binding")
	assert.Equal(t, h.url+"/token", held.BotTokenURL)
	assert.Equal(t, string(h.root), held.Trust)
}

// A record whose key garam withdrew takes the daemon's `garam` binding
// and this connector's objects with it, so the desktop app offers
// Connect again (garam#2227).
func TestStep_DropsTheBindingWhereTheKeyIsWithdrawn(t *testing.T) {
	h := newHarness(t)
	wait := time.Duration(0)
	bindings := bottokendaemonapi.New(h.socket)
	s := declaration.NewService(declaration.Config{
		Feed: h.client, Identity: h.held, Place: h.daemon, Wait: &wait,
		Binder: bottoken.NewBinder(bindings, h.url+"/token", string(h.root),
			slog.New(slog.NewTextHandler(h.log, nil)))})
	grn := h.register("")
	h.declare(grn, "", "a", "reviewer")

	h.step(s)
	_, held, err := bindings.Binding(context.Background(), bottoken.BindingName)
	require.NoError(t, err)
	require.True(t, held, "the binding is kept while the record is live")
	require.Contains(t, h.objects(), "a")

	// garam withdraws the record's key: it no longer authenticates,
	// and the exchange is refused as a record whose key garam
	// withdrew.
	h.fix("revoke-keys", reference.FixtureRequest{Cluster: reference.GRN(grn)})
	h.revoke()

	err = s.Step(context.Background())

	require.ErrorIs(t, err, identity.ErrClientRevoked)
	_, held, err = bindings.Binding(context.Background(), bottoken.BindingName)
	require.NoError(t, err)
	assert.False(t, held, "the binding follows the record")
	assert.NotContains(t, h.objects(), "a", "the connector's objects go with it")
	_, _, registered := h.held.Registration()
	assert.False(t, registered, "the connector forgets the record")
}

// The drop removes the revoked record's objects and no other's
// (DECL-14): an object the connector wrote under an earlier record is
// left, as docs/architecture/clusters.md says.
func TestStep_DropsOnlyTheRevokedRecordsObjects(t *testing.T) {
	h := newHarness(t)
	wait := time.Duration(0)
	bindings := bottokendaemonapi.New(h.socket)
	s := declaration.NewService(declaration.Config{
		Feed: h.client, Identity: h.held, Place: h.daemon, Wait: &wait,
		Binder: bottoken.NewBinder(bindings, h.url+"/token", string(h.root),
			slog.New(slog.NewTextHandler(h.log, nil)))})
	first := h.register("")
	h.declare(first, "", "older", "reviewer")
	h.step(s)

	// The same connector registers as another record: the first
	// record's object is left (DECL-14).
	second := h.register("")
	h.declare(second, "", "newer", "reviewer")
	h.step(s)
	require.Contains(t, h.objects(), "older")
	require.Contains(t, h.objects(), "newer")

	// garam withdraws the second record's key: only its object goes.
	h.fix("revoke-keys", reference.FixtureRequest{Cluster: reference.GRN(second)})
	h.revoke()
	require.ErrorIs(t, s.Step(context.Background()), identity.ErrClientRevoked)

	objects := h.objects()
	assert.NotContains(t, objects, "newer")
	assert.Contains(t, objects, "older", "another record's object is left")
}

// An unregistered connector removes a stale binding left by one before
// it, which is the uninstall path (connector/README.md §Uninstall).
func TestStep_DropsAStaleBindingWhereNoneIsRegistered(t *testing.T) {
	h := newHarness(t)
	wait := time.Duration(0)
	bindings := bottokendaemonapi.New(h.socket)
	s := declaration.NewService(declaration.Config{
		Feed: h.client, Identity: h.held, Place: h.daemon, Wait: &wait,
		Binder: bottoken.NewBinder(bindings, h.url+"/token", string(h.root),
			slog.New(slog.NewTextHandler(h.log, nil)))})
	h.bind()
	_, held, err := bindings.Binding(context.Background(), bottoken.BindingName)
	require.NoError(t, err)
	require.True(t, held)

	require.ErrorIs(t, s.Step(context.Background()), identity.ErrNotRegistered)

	_, held, err = bindings.Binding(context.Background(), bottoken.BindingName)
	require.NoError(t, err)
	assert.False(t, held, "a stale binding is removed")
}

func TestStep_CarriesDeclarationsIntoTheDaemon(t *testing.T) {
	h := newHarness(t)
	s := h.service()
	require.ErrorIs(t, s.Step(context.Background()),
		identity.ErrNotRegistered)
	grn := h.register("")
	a := h.declare(grn, "", "a", "reviewer")
	b := h.declare(grn, "", "b", "reviewer")
	c := h.declare(grn, "", "c", "reviewer")

	// Without a binding the daemon admits none of garam's objects.
	h.step(s)
	assert.Empty(t, h.objects())
	assert.Empty(t, s.Outcomes().ByID)

	h.bind()
	h.step(s)
	objects := h.objects()
	require.Len(t, objects, 3)
	assert.Equal(t, "garam", objects["a"].Owner)
	assert.Equal(t, &declaration.Marker{Record: grn, ID: a, Generation: 1},
		objects["a"].Marker)
	assert.Equal(t, map[string]declaration.Result{a: declaration.Applied,
		b: declaration.Applied, c: declaration.Applied}, results(s))
	assert.Equal(t, grn, s.Outcomes().Record)

	h.declare(grn, a, "a", "writer")
	h.fix("tombstone", reference.FixtureRequest{ID: b})
	h.step(s)
	objects = h.objects()
	assert.Len(t, objects, 2)
	assert.NotContains(t, objects, "b")
	assert.Equal(t, int64(2), objects["a"].Marker.Generation)
	assert.Equal(t, int64(2), s.Outcomes().ByID[a].Generation)
}

func TestStep_ReportsWhatCannotBeApplied(t *testing.T) {
	h := newHarness(t)
	s := h.service()
	grn := h.register("")
	h.bind()
	// An object a person holds is not written over (DECL-11).
	h.send(http.MethodPut, "/objects/Bot/mine",
		h.bot(h.namespace, "mine", "reviewer"))
	held := h.declare(grn, "", "mine", "writer")
	elsewhere := h.fix("declare", reference.FixtureRequest{
		Cluster: reference.GRN(grn),
		Object:  h.bot("elsewhere", "x", "reviewer")})["id"].(string)
	// The control: what nothing refuses is applied.
	free := h.declare(grn, "", "free", "reviewer")

	h.step(s)

	assert.Equal(t, map[string]declaration.Result{
		free:      declaration.Applied,
		held:      declaration.Conflict,
		elsewhere: declaration.NamespaceNotWatched}, results(s))
	assert.Nil(t, h.objects()["mine"].Marker)

	// One declaration's object is not another's to replace.
	second := h.declare(grn, "", "free", "writer")
	h.step(s)
	assert.Equal(t, declaration.Conflict, results(s)[second])
	assert.Equal(t, free, h.objects()["free"].Marker.ID)
}

func TestStep_ExchangesAgainOnceAfterA401AndReadsA429sWait(t *testing.T) {
	h := newHarness(t)
	s := h.service()
	h.register("")
	h.bind()

	h.faults = []int{http.StatusUnauthorized}
	require.NoError(t, s.Step(context.Background()))
	assert.Equal(t, 2, h.reads)

	h.faults = []int{http.StatusUnauthorized, http.StatusUnauthorized}
	require.ErrorIs(t, s.Step(context.Background()),
		identity.ErrUnauthorized)
	assert.Equal(t, 4, h.reads)

	h.faults = []int{http.StatusTooManyRequests}
	var throttled *identity.ThrottledError
	require.ErrorAs(t, s.Step(context.Background()), &throttled)
	assert.Equal(t, 7*time.Second, throttled.After)
}

func TestStep_ResumesAfterARestartAndAnExpiredCursor(t *testing.T) {
	h := newHarness(t)
	grn := h.register("")
	h.bind()
	a := h.declare(grn, "", "a", "reviewer")
	b := h.declare(grn, "", "b", "reviewer")
	first := h.service()
	h.step(first)
	before := h.objects()

	// Declared away while the connector was down: the full set omits
	// it, and its object is reported, not deleted (DECL-13).
	h.fix("tombstone", reference.FixtureRequest{ID: b})
	s := h.service()
	h.step(s)
	// A Bot is written again, so that Applied answers for it, and once.
	written := h.objects()["a"]
	assert.NotEqual(t, before["a"].Stamp, written.Stamp)
	assert.Equal(t, before["a"].Marker, written.Marker)
	h.step(s)
	assert.Equal(t, written.Revision, h.objects()["a"].Revision)
	_, stamp, ok := s.Applied(h.namespace, "a")
	assert.True(t, ok)
	assert.Equal(t, written.Stamp, stamp)
	assert.Contains(t, h.objects(), "b")
	assert.Equal(t, []string{b}, s.Orphaned())
	assert.Equal(t, declaration.Applied, results(s)[a])

	h.fix("expire-cursors",
		reference.FixtureRequest{Cluster: reference.GRN(grn)})
	h.fix("tombstone", reference.FixtureRequest{ID: a})
	h.step(s)
	assert.ElementsMatch(t, []string{a, b}, s.Orphaned())
}

func TestStep_FollowsANewRegistration(t *testing.T) {
	h := newHarness(t)
	s := h.service()
	first := h.register("")
	h.bind()
	a := h.declare(first, "", "a", "reviewer")
	h.step(s)

	// The same record again: the full set is read again.
	h.register(first)
	h.step(s)
	assert.Equal(t, declaration.Applied, results(s)[a])
	assert.NotContains(t, h.log.String(), "another record")

	second := h.register("")
	require.NotEqual(t, first, second)
	b := h.declare(second, "", "b", "reviewer")
	h.step(s)

	objects := h.objects()
	assert.Equal(t, first, objects["a"].Marker.Record)
	assert.Equal(t, second, objects["b"].Marker.Record)
	assert.Equal(t, map[string]declaration.Result{b: declaration.Applied},
		results(s))
	assert.Equal(t, second, s.Outcomes().Record)
	assert.Empty(t, s.Orphaned())
	assert.Equal(t, 1, strings.Count(h.log.String(),
		"an object of another record is left in place"))
}

// feed answers one page.
type feed declaration.Page

func (f feed) Declarations(context.Context, string, string,
	time.Duration) (declaration.Page, error) {
	return declaration.Page(f), nil
}

func TestStep_ReportsAnObjectInterface1RefusesAsInvalid(t *testing.T) {
	h := newHarness(t)
	h.register("")
	s := declaration.NewService(declaration.Config{
		Feed: feed{Cursor: "1", Changes: []declaration.Change{{
			Op: declaration.OpApply, ID: "d", Generation: 3,
			Object: json.RawMessage(`{"kind":"Bot"}`)}}},
		Identity: h.held, Place: h.daemon})

	require.NoError(t, s.Step(context.Background()))

	outcome := s.Outcomes().ByID["d"]
	assert.Equal(t, declaration.Invalid, outcome.Result)
	assert.Equal(t, int64(3), outcome.Generation)
	assert.NotEmpty(t, outcome.Message)
}

func TestApplied_AnswersOnlyForABotAppliedAndStillDeclared(t *testing.T) {
	h := newHarness(t)
	s := h.service()
	grn := h.register("")
	h.bind()
	h.send(http.MethodPut, "/objects/Bot/mine",
		h.bot(h.namespace, "mine", "reviewer"))
	h.declare(grn, "", "mine", "writer")
	a := h.declare(grn, "", "a", "reviewer")
	b := h.declare(grn, "", "b", "reviewer")
	applied := func(s declaration.Service, name string) string {
		id, _, ok := s.Applied(h.namespace, name)
		assert.Equal(t, id != "", ok)
		return id
	}
	// It is read from other goroutines while the service steps.
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 100 {
			s.Applied(h.namespace, "a")
		}
	}()
	h.step(s)
	<-done

	assert.Equal(t, a, applied(s, "a"))
	assert.Equal(t, b, applied(s, "b"))
	assert.Empty(t, applied(s, "mine"), "refused")
	_, _, ok := s.Applied("elsewhere", "a")
	assert.False(t, ok)

	h.fix("tombstone", reference.FixtureRequest{ID: b})
	h.step(s)
	assert.Empty(t, applied(s, "b"), "deleted")

	// A full set that omits a Bot leaves it orphaned.
	h.fix("expire-cursors",
		reference.FixtureRequest{Cluster: reference.GRN(grn)})
	h.fix("tombstone", reference.FixtureRequest{ID: a})
	h.step(s)
	assert.Equal(t, []string{a}, s.Orphaned())
	assert.Empty(t, applied(s, "a"), "orphaned")

	c := h.declare(grn, "", "c", "reviewer")
	h.step(s)
	assert.Equal(t, c, applied(s, "c"))
	// It stands across the same record's new registration, and not
	// under another record.
	h.register(grn)
	assert.Equal(t, c, applied(s, "c"))
	h.register("")
	assert.Empty(t, applied(s, "c"))
}
