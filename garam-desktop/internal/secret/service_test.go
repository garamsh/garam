package secret_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	messagesqlite "github.com/garamsh/garam/garam-desktop/internal/message/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/orgpolicy"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	participantsqlite "github.com/garamsh/garam/garam-desktop/internal/participant/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
	permissionsqlite "github.com/garamsh/garam/garam-desktop/internal/permission/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
	"github.com/garamsh/garam/garam-desktop/internal/secret/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

// value is a secret's value, which a URL escapes.
const value = "sk-live/0123+456789abcdef"

type bots struct{}

func (bots) Declare(context.Context, participant.Declaration) error { return nil }

func (bots) Holds(context.Context, participant.Declaration) (bool, error) { return false, nil }
func (bots) Remove(context.Context, string) error                         { return nil }

func (bots) SetHarness(context.Context, string, string, []string) error       { return nil }
func (bots) SetModel(context.Context, string, string) error                   { return nil }
func (bots) Kinds(context.Context) ([]participant.KindStatus, error)          { return nil, nil }
func (bots) SetKind(context.Context, string, participant.WorkspaceKind) error { return nil }

// daemon is a daemon holding no bot; a grant request never reaches it.
type daemon struct{}

func (daemon) Fits(string) bool { return true }

func (daemon) Carries(context.Context) error           { return nil }
func (daemon) Converses(context.Context) (bool, error) { return false, nil }

func (daemon) Give(context.Context, string, string, message.Given) error {
	return message.ErrGone
}

func (daemon) Read(context.Context, string, string) (message.Result, error) {
	return message.Result{}, message.ErrGone
}

func (daemon) Take(context.Context, string, string) error { return nil }

func (daemon) Steps(context.Context, string, string, int64) (message.StepChanges, error) {
	return message.StepChanges{}, nil
}

func (daemon) Stop(context.Context, string, string) error { return message.ErrGone }

func (daemon) Forget(context.Context, string, []string) (message.Kept, error) {
	return message.Kept{}, message.ErrGone
}

// keyring is the Secret Service as a map. Absent answers as a computer
// without one; refuse fails a Set with an error that echoes the value.
type keyring struct {
	values  map[string]string
	absent  bool
	refuse  bool
	deletes []string
	reads   int
	locked  bool
	// fails is why it answers no value, nil where it does.
	fails error
	// reading is called at the start of each read.
	reading func()
}

func (k *keyring) Available(context.Context) error {
	if k.absent {
		return secret.ErrNoKeyring
	}
	return nil
}

func (k *keyring) Get(_ context.Context, ref string) (secret.Value, error) {
	k.reads++
	if k.reading != nil {
		k.reading()
	}
	if k.locked {
		return "", secret.ErrKeyringLocked
	}
	if k.fails != nil {
		return "", k.fails
	}
	v, ok := k.values[ref]
	if !ok {
		return "", secret.ErrValueGone
	}
	return secret.Value(v), nil
}

func (k *keyring) Set(_ context.Context, ref string, v secret.Value) error {
	if k.refuse {
		return errors.New("the keyring would not keep " + string(v) + " under " + ref)
	}
	k.values[ref] = string(v)
	return nil
}

func (k *keyring) Delete(_ context.Context, ref string) error {
	k.deletes = append(k.deletes, ref)
	delete(k.values, ref)
	return nil
}

type hub struct {
	secrets  secret.Service
	messages message.Service
	keyring  *keyring
}

func open(t *testing.T, path string, k *keyring, transport http.RoundTripper) hub {
	t.Helper()
	return openWith(t, path, k, transport)
}

// openWith is open with options on the permission service.
func openWith(
	t *testing.T, path string, k *keyring, transport http.RoundTripper, options ...permission.Option,
) hub {
	t.Helper()
	db, err := store.Open(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	participants := participant.NewService(participantsqlite.New(db), bots{})
	require.NoError(t, participants.EnsureOwner(t.Context(), "Ada"))
	permissions := permission.NewService(permissionsqlite.New(db), participants, messagesqlite.New(db), time.Now, options...)
	messages := message.NewService(messagesqlite.New(db), participants, permissions, daemon{}, time.Now)
	secrets := secret.NewService(sqlite.New(db), k, permissions, messages, transport)
	return hub{secrets: secrets, messages: messages, keyring: k}
}

// seeded is a hub holding the bots ann and bob, and path its database.
func seeded(t *testing.T, transport http.RoundTripper) (hub, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "hub.db")
	h := open(t, path, &keyring{values: map[string]string{}}, transport)
	db, err := store.Open(t.Context(), path)
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()
	for _, name := range []string{"ann", "bob"} {
		_, err = participant.NewService(participantsqlite.New(db), bots{}).
			CreateBot(t.Context(), participant.NewBot{Name: name})
		require.NoError(t, err)
	}
	return h, path
}

// site is an https server that notes each request it is sent and
// answers with answer.
type site struct {
	server *httptest.Server
	mu     sync.Mutex
	seen   []*http.Request
	bodies []string
}

func newSite(t *testing.T, answer http.HandlerFunc) *site {
	t.Helper()
	s := &site{}
	s.server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		s.mu.Lock()
		s.seen, s.bodies = append(s.seen, r), append(s.bodies, string(body))
		s.mu.Unlock()
		answer(w, r)
	}))
	t.Cleanup(s.server.Close)
	return s
}

// host is the site's host and port, as a secret's site names it.
func (s *site) host() string { return strings.TrimPrefix(s.server.URL, "https://") }

func (s *site) requests() []*http.Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.seen
}

func TestAdd_IsListedChangedRemovedAndSurvivesARestart(t *testing.T) {
	h, path := seeded(t, nil)

	added, err := h.secrets.Add(t.Context(), secret.NewSecret{
		Name: " OpenAI key ", Value: value, Sites: []string{"API.openai.com:443", "*.Example.org:8443", "api.openai.com"},
	})
	require.NoError(t, err)
	again, err := h.secrets.Add(t.Context(), secret.NewSecret{Name: "OpenAI key", Value: "other"})
	require.NoError(t, err)

	assert.Equal(t, secret.Secret{
		ID: "openai-key", Name: "OpenAI key", Kind: secret.KindHTTP, AllowedModels: []string{},
		Sites: []string{"api.openai.com", "*.example.org:8443"}, Uses: []secret.Use{},
	}, added)
	assert.Equal(t, "openai-key-2", again.ID)
	assert.Equal(t, []string{}, again.Sites)
	assert.Equal(t, map[string]string{"secret/openai-key": value, "secret/openai-key-2": "other"}, h.keyring.values)

	restarted := open(t, path, h.keyring, nil)
	listed, err := restarted.secrets.List(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []secret.Secret{added, again}, listed)

	changed, err := restarted.secrets.Change(t.Context(), "openai-key-2", secret.Change{
		Name: "Spare key", Sites: []string{"[::1]:8443"},
	})
	require.NoError(t, err)
	assert.Equal(t, secret.Secret{
		ID: "openai-key-2", Name: "Spare key", Kind: secret.KindHTTP, AllowedModels: []string{},
		Sites: []string{"[::1]:8443"}, Uses: []secret.Use{},
	}, changed)
	assert.Equal(t, "other", h.keyring.values["secret/openai-key-2"], "an empty value keeps the one the keyring holds")
	_, err = restarted.secrets.Change(t.Context(), "openai-key-2", secret.Change{Name: "Spare key", Value: "new"})
	require.NoError(t, err)
	assert.Equal(t, "new", h.keyring.values["secret/openai-key-2"])

	require.NoError(t, restarted.secrets.Remove(t.Context(), "openai-key-2"))
	assert.Equal(t, []string{"secret/openai-key-2"}, h.keyring.deletes)
	require.ErrorIs(t, restarted.secrets.Remove(t.Context(), "openai-key-2"), secret.ErrNotFound)
	_, err = restarted.secrets.Change(t.Context(), "openai-key-2", secret.Change{Name: "back"})
	require.ErrorIs(t, err, secret.ErrNotFound)
	listed, err = open(t, path, h.keyring, nil).secrets.List(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []secret.Secret{added}, listed)
}

func TestAdd_KeepsTheKindWithWhatItNeedsAndNothingElse(t *testing.T) {
	h, path := seeded(t, nil)

	model, err := h.secrets.Add(t.Context(), secret.NewSecret{
		Name: "Claude key", Value: value, Kind: secret.KindModel, Provider: secret.ProviderAnthropic,
		AllowedModels: []string{"claude-sonnet-5-5", " claude-haiku-5-5 ", "claude-sonnet-5-5"},
		Limits:        secret.Limits{TokensPerDay: 200000},
		Sites:         []string{"evil.example.com"},
	})
	require.NoError(t, err)
	http, err := h.secrets.Add(t.Context(), secret.NewSecret{
		Name: "Search key", Value: "pw", Kind: secret.KindHTTP, Sites: []string{"search.example.com"},
		AllowedModels: []string{"claude-sonnet-5-5"}, Limits: secret.Limits{TokensPerDay: 5},
	})
	require.NoError(t, err)

	assert.Equal(t, secret.Secret{
		ID: "claude-key", Name: "Claude key", Kind: secret.KindModel, Provider: secret.ProviderAnthropic,
		AllowedModels: []string{"claude-sonnet-5-5", "claude-haiku-5-5"},
		Limits:        secret.Limits{TokensPerDay: 200000},
		Sites:         []string{"api.anthropic.com"}, Uses: []secret.Use{},
	}, model, "a model key goes to its provider's host alone")
	assert.Equal(t, secret.Secret{
		ID: "search-key", Name: "Search key", Kind: secret.KindHTTP,
		AllowedModels: []string{}, Sites: []string{"search.example.com"}, Uses: []secret.Use{},
	}, http, "a secret that is not a model key has no model or limit")

	listed, err := open(t, path, h.keyring, nil).secrets.List(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []secret.Secret{model, http}, listed)

	changed, err := h.secrets.Change(t.Context(), "claude-key", secret.Change{
		Name: "Claude key", AllowedModels: []string{"claude-opus-5-5"}, Limits: secret.Limits{TokensPerDay: 5},
		Sites: []string{"evil.example.com"},
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"claude-opus-5-5"}, changed.AllowedModels)
	assert.Equal(t, secret.Limits{TokensPerDay: 5}, changed.Limits)
	assert.Equal(t, secret.KindModel, changed.Kind, "a change keeps the kind")
	assert.Equal(t, []string{"api.anthropic.com"}, changed.Sites)
}

func TestAdd_RefusesWhatItCannotKeep(t *testing.T) {
	tests := []struct {
		name   string
		secret secret.NewSecret
		absent bool
		want   error
	}{
		{"no name", secret.NewSecret{Name: " ", Value: value}, false, secret.ErrNoName},
		{"a name too long", secret.NewSecret{Name: strings.Repeat("n", 201), Value: value}, false, secret.ErrNoName},
		{"no value", secret.NewSecret{Name: "key"}, false, secret.ErrNoValue},
		{"a value too long", secret.NewSecret{Name: "key", Value: strings.Repeat("v", 16<<10+1)}, false, secret.ErrNoValue},
		{"an OAuth token as a model key", secret.NewSecret{
			Name: "key", Value: "sk-ant-oat01-made-up", Kind: secret.KindModel, Provider: secret.ProviderAnthropic,
			AllowedModels: []string{"claude-opus"}}, false, secret.ErrOAuthToken},
		{"an OAuth token behind space as a model key", secret.NewSecret{
			Name: "key", Value: " \nsk-ant-oat01-made-up", Kind: secret.KindModel, Provider: secret.ProviderOpenAI,
			AllowedModels: []string{"gpt"}}, false, secret.ErrOAuthToken},
		{"a path in a site", secret.NewSecret{Name: "key", Value: value, Sites: []string{"api.example.com/v1"}}, false, secret.ErrSite},
		{"a scheme in a site", secret.NewSecret{Name: "key", Value: value, Sites: []string{"https://api.example.com"}}, false, secret.ErrSite},
		{"an unknown kind", secret.NewSecret{Name: "key", Value: value, Kind: "vault"}, false, secret.ErrKind},
		{"a model key of no provider", secret.NewSecret{Name: "key", Value: value, Kind: secret.KindModel}, false, secret.ErrKind},
		{"a model key of an unknown provider", secret.NewSecret{
			Name: "key", Value: value, Kind: secret.KindModel, Provider: "acme"}, false, secret.ErrKind},
		{"an empty allowed model", secret.NewSecret{
			Name: "key", Value: value, Kind: secret.KindModel, Provider: secret.ProviderAnthropic,
			AllowedModels: []string{" "}}, false, secret.ErrModels},
		{"no allowed model, which the LLM gateway needs", secret.NewSecret{
			Name: "key", Value: value, Kind: secret.KindModel, Provider: secret.ProviderAnthropic}, false, secret.ErrModels},
		{"a model the LLM gateway cannot read", secret.NewSecret{
			Name: "key", Value: value, Kind: secret.KindModel, Provider: secret.ProviderAnthropic,
			AllowedModels: []string{`claude"opus`}}, false, secret.ErrModels},
		{"too many allowed models", secret.NewSecret{
			Name: "key", Value: value, Kind: secret.KindModel, Provider: secret.ProviderAnthropic,
			AllowedModels: make([]string, 65)}, false, secret.ErrModels},
		{"a limit below zero", secret.NewSecret{
			Name: "key", Value: value, Kind: secret.KindModel, Provider: secret.ProviderOpenAI,
			Limits: secret.Limits{TokensPerDay: -1}}, false, secret.ErrLimits},
		{"port 0", secret.NewSecret{Name: "key", Value: value, Sites: []string{"api.example.com:0"}}, false, secret.ErrSite},
		{"no keyring", secret.NewSecret{Name: "key", Value: value}, true, secret.ErrNoKeyring},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, _ := seeded(t, nil)
			h.keyring.absent = tt.absent

			_, err := h.secrets.Add(t.Context(), tt.secret)

			require.ErrorIs(t, err, tt.want)
			listed, err := h.secrets.List(t.Context())
			require.NoError(t, err)
			assert.Empty(t, listed)
			assert.Empty(t, h.keyring.values)
		})
	}
}

func TestGive_ListsEachBotGivenTheSecretWithNoVariable(t *testing.T) {
	h, path := seeded(t, nil)
	added, err := h.secrets.Add(t.Context(), secret.NewSecret{Name: "key", Value: value})
	require.NoError(t, err)

	require.NoError(t, h.secrets.Give(t.Context(), added.ID, "ann"))
	require.NoError(t, h.secrets.Give(t.Context(), added.ID, "bob"))
	require.ErrorIs(t, h.secrets.Give(t.Context(), "nothing", "bob"), secret.ErrNotFound)

	listed, err := open(t, path, h.keyring, nil).secrets.List(t.Context())
	require.NoError(t, err)
	require.Len(t, listed, 1)
	assert.Equal(t, []secret.Use{{Bot: "ann", ForWorkers: &onForWorkers}, {Bot: "bob", ForWorkers: &onForWorkers}}, listed[0].Uses)

	require.NoError(t, h.secrets.TakeBack(t.Context(), added.ID, "ann"))
	listed, err = h.secrets.List(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []secret.Use{{Bot: "bob", ForWorkers: &onForWorkers}}, listed[0].Uses)
}

func TestTakeAllBack_LeavesNoSecretGivenToTheBotAndTheOthersAsTheyWere(t *testing.T) {
	h, _ := seeded(t, nil)
	first, err := h.secrets.Add(t.Context(), secret.NewSecret{Name: "first", Value: value})
	require.NoError(t, err)
	second, err := h.secrets.Add(t.Context(), secret.NewSecret{Name: "second", Value: value})
	require.NoError(t, err)
	require.NoError(t, h.secrets.Give(t.Context(), first.ID, "ann"))
	require.NoError(t, h.secrets.Give(t.Context(), first.ID, "bob"))
	require.NoError(t, h.secrets.Give(t.Context(), second.ID, "ann"))

	require.NoError(t, h.secrets.TakeAllBack(t.Context(), "ann"))

	listed, err := h.secrets.List(t.Context())
	require.NoError(t, err)
	require.Len(t, listed, 2)
	assert.Equal(t, []secret.Use{{Bot: "bob", ForWorkers: &onForWorkers}}, listed[0].Uses)
	assert.Empty(t, listed[1].Uses)
}

// A secret of kind other reaches no bot (ADR-0324): none is added, and
// one kept from before is listed and removed but given and sent with by
// no bot, and its owner is asked for no grant of it.
func TestKindOther_IsAddedGivenAndSentWithByNoBot(t *testing.T) {
	h, path := seeded(t, nil)
	_, err := h.secrets.Add(t.Context(), secret.NewSecret{Name: "Database password", Value: "pw", Kind: secret.KindOther})
	require.ErrorIs(t, err, secret.ErrNoRoute)

	db, err := store.Open(t.Context(), path)
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()
	kept := secret.Secret{ID: "database-password", Name: "Database password", Kind: secret.KindOther}
	require.NoError(t, sqlite.New(db).Add(t.Context(), kept))
	require.NoError(t, h.keyring.Set(t.Context(), "secret/"+kept.ID, "pw"))

	listed, err := h.secrets.List(t.Context())
	require.NoError(t, err)
	require.Len(t, listed, 1)
	assert.Equal(t, secret.KindOther, listed[0].Kind)
	require.ErrorIs(t, h.secrets.Give(t.Context(), kept.ID, "ann"), secret.ErrNoRoute)
	_, err = h.secrets.Send(t.Context(), "ann", secret.Request{Secret: kept.ID, URL: "https://db.example.com/" + secret.Placeholder})
	require.ErrorIs(t, err, secret.ErrNoRoute)
	requests, err := h.messages.Requests(t.Context())
	require.NoError(t, err)
	assert.Empty(t, requests, "no grant of it is asked")

	require.NoError(t, h.secrets.Remove(t.Context(), kept.ID))
	_, err = h.keyring.Get(t.Context(), "secret/"+kept.ID)
	require.ErrorIs(t, err, secret.ErrValueGone)
}

// No value reaches hub.db, a log, an error or what the page reads.
func TestValue_IsOnlyInTheKeyring(t *testing.T) {
	var logged bytes.Buffer
	defaultLogger := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
	t.Cleanup(func() { slog.SetDefault(defaultLogger) })
	h, path := seeded(t, nil)

	added, err := h.secrets.Add(t.Context(), secret.NewSecret{Name: "key", Value: value, Sites: []string{"example.com"}})
	require.NoError(t, err)
	require.NoError(t, h.secrets.Give(t.Context(), added.ID, "ann"))
	listed, err := h.secrets.List(t.Context())
	require.NoError(t, err)
	got, err := h.keyring.Get(t.Context(), "secret/"+added.ID)
	require.NoError(t, err)
	require.Equal(t, value, string(got))
	slog.Info("read the value", "value", got)

	h.keyring.refuse = true
	_, err = h.secrets.Add(t.Context(), secret.NewSecret{Name: "refused", Value: value})
	require.Error(t, err)
	_, changeErr := h.secrets.Change(t.Context(), added.ID, secret.Change{Name: "key", Value: value + "-2"})
	require.Error(t, changeErr)

	page, err := json.Marshal([]any{added, listed})
	require.NoError(t, err)
	assert.NotContains(t, string(page), value)
	assert.NotContains(t, logged.String(), value)
	assert.Contains(t, logged.String(), "[secret]")
	files, err := filepath.Glob(path + "*")
	require.NoError(t, err)
	require.NotEmpty(t, files)
	for _, file := range files {
		data, err := os.ReadFile(file)
		require.NoError(t, err)
		assert.NotContains(t, string(data), value, file)
	}
	_ = err
}

// echo answers with the request's Authorization header in its body and
// in a header of its own, as a site that echoes what it is sent.
func echo(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Echo", r.Header.Get("Authorization"))
	_, _ = io.WriteString(w, "you sent "+r.Header.Get("Authorization")+" for "+r.URL.Query().Get("key"))
}

func bearer(s *site) secret.Request {
	return secret.Request{
		Method:  "post",
		URL:     s.server.URL + "/v1/chat?key=" + url.QueryEscape(secret.Placeholder),
		Headers: map[string]string{"Authorization": "Bearer " + secret.Placeholder, "Accept": "text/plain"},
		Body:    `{"key":"` + secret.Placeholder + `"}`,
	}
}

func TestSend_PutsTheValueInAndCutsItOutOfTheAnswer(t *testing.T) {
	s := newSite(t, echo)
	h, _ := seeded(t, s.server.Client().Transport)
	added, err := h.secrets.Add(t.Context(), secret.NewSecret{Name: "key", Value: value, Sites: []string{s.host()}})
	require.NoError(t, err)
	require.NoError(t, h.secrets.Give(t.Context(), added.ID, "ann"))
	r := bearer(s)
	r.Secret = added.ID

	answer, err := h.secrets.Send(t.Context(), "ann", r)

	require.NoError(t, err)
	require.Len(t, s.requests(), 1)
	sent := s.requests()[0]
	assert.Equal(t, http.MethodPost, sent.Method)
	assert.Equal(t, "Bearer "+value, sent.Header.Get("Authorization"))
	assert.Equal(t, value, sent.URL.Query().Get("key"))
	assert.Equal(t, `{"key":"`+value+`"}`, s.bodies[0])
	assert.Equal(t, http.StatusOK, answer.Status)
	assert.Equal(t, "you sent Bearer [secret] for [secret]", answer.Body)
	assert.Equal(t, "Bearer [secret]", answer.Headers["X-Echo"])
	assert.False(t, answer.Truncated)
}

func TestSend_IsRefusedByThePermissionCheckUntilTheBotIsGiven(t *testing.T) {
	s := newSite(t, echo)
	h, _ := seeded(t, s.server.Client().Transport)
	added, err := h.secrets.Add(t.Context(), secret.NewSecret{Name: "key", Value: value, Sites: []string{s.host()}})
	require.NoError(t, err)
	require.NoError(t, h.secrets.Give(t.Context(), added.ID, "bob"))
	r := bearer(s)
	r.Secret = added.ID

	_, err = h.secrets.Send(t.Context(), "ann", r)

	require.ErrorIs(t, err, message.ErrNeedsGrant)
	assert.Empty(t, s.requests(), "a bot not given the secret sends nothing")
	requests, err := h.messages.Requests(t.Context())
	require.NoError(t, err)
	require.Len(t, requests, 1)
	assert.Equal(t, message.Request{
		ID: requests[0].ID, Principal: "ann", Action: permission.ActionSecretUse, Resource: added.ID,
		State: message.RequestOpen, AskedAt: requests[0].AskedAt,
	}, requests[0])

	_, err = h.secrets.Send(t.Context(), "bob", r)
	require.NoError(t, err, "the bot given the secret sends")
	require.NoError(t, h.messages.Grant(t.Context(), requests[0].ID))
	_, err = h.secrets.Send(t.Context(), "ann", r)
	require.NoError(t, err, "the owner's grant gives the bot the secret")
	assert.Len(t, s.requests(), 2)
}

func TestSend_GoesToTheSecretsSitesAlone(t *testing.T) {
	s := newSite(t, echo)
	other := newSite(t, echo)
	tests := []struct {
		name string
		url  string
		want error
	}{
		{"another site", other.server.URL + "/?key=" + secret.Placeholder, secret.ErrNotASite},
		{"the site's host on another port", "https://127.0.0.1:1/?key=" + secret.Placeholder, secret.ErrNotASite},
		{"http", strings.Replace(s.server.URL, "https", "http", 1) + "/?key=" + secret.Placeholder, secret.ErrURL},
		{"the value in the host", "https://" + secret.Placeholder + ".example.com/", secret.ErrURL},
		{"a user", "https://user@" + s.host() + "/?key=" + secret.Placeholder, secret.ErrURL},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, _ := seeded(t, s.server.Client().Transport)
			added, err := h.secrets.Add(t.Context(), secret.NewSecret{Name: "key", Value: value, Sites: []string{s.host()}})
			require.NoError(t, err)
			require.NoError(t, h.secrets.Give(t.Context(), added.ID, "ann"))

			_, err = h.secrets.Send(t.Context(), "ann", secret.Request{Secret: added.ID, URL: tt.url})
			require.ErrorIs(t, err, tt.want)
			assert.Empty(t, other.requests())

			_, err = h.secrets.Send(t.Context(), "ann", secret.Request{
				Secret: added.ID, URL: s.server.URL + "/?key=" + secret.Placeholder,
			})
			require.NoError(t, err, "the secret's own site is sent to")
		})
	}
	assert.Empty(t, other.requests())
}

func TestSend_FollowsNoRedirect(t *testing.T) {
	elsewhere := newSite(t, echo)
	s := newSite(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, elsewhere.server.URL+"/?"+r.URL.RawQuery, http.StatusFound)
	})
	h, _ := seeded(t, s.server.Client().Transport)
	added, err := h.secrets.Add(t.Context(), secret.NewSecret{Name: "key", Value: value, Sites: []string{s.host()}})
	require.NoError(t, err)
	require.NoError(t, h.secrets.Give(t.Context(), added.ID, "ann"))

	answer, err := h.secrets.Send(t.Context(), "ann", secret.Request{
		Secret: added.ID, URL: s.server.URL + "/?key=" + secret.Placeholder,
	})

	require.NoError(t, err)
	assert.Equal(t, http.StatusFound, answer.Status)
	assert.Equal(t, elsewhere.server.URL+"/?key=[secret]", answer.Headers["Location"])
	assert.Len(t, s.requests(), 1)
	assert.Empty(t, elsewhere.requests(), "the hub follows no redirect")
}

func TestSend_CutsALongAnswerWithoutSplittingTheValue(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{
			"the value at the limit",
			strings.Repeat("a", secret.MaxBodyBytes-5) + value + strings.Repeat("b", 64),
			strings.Repeat("a", secret.MaxBodyBytes-5) + "[secr",
		},
		{
			// The two values cut out before it bring the start of the
			// one the read split within the limit.
			"the value split by the read",
			value + value + strings.Repeat("a", secret.MaxBodyBytes+14-2*len(value)) + value + strings.Repeat("b", 64),
			"[secret][secret]" + strings.Repeat("a", secret.MaxBodyBytes+14-2*len(value)),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newSite(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, tt.body) })
			h, _ := seeded(t, s.server.Client().Transport)
			added, err := h.secrets.Add(t.Context(), secret.NewSecret{Name: "key", Value: value, Sites: []string{s.host()}})
			require.NoError(t, err)
			require.NoError(t, h.secrets.Give(t.Context(), added.ID, "ann"))

			answer, err := h.secrets.Send(t.Context(), "ann", secret.Request{
				Secret: added.ID, URL: s.server.URL + "/", Headers: map[string]string{"X-Key": secret.Placeholder},
			})

			require.NoError(t, err)
			assert.True(t, answer.Truncated)
			assert.Len(t, answer.Body, len(tt.want))
			assert.True(t, answer.Body == tt.want, "the answer ends %q", answer.Body[len(answer.Body)-24:])
			assert.NotContains(t, answer.Body, value[:10])
		})
	}
}

func TestSend_RefusesARequestThatPutsTheValueNowhere(t *testing.T) {
	s := newSite(t, echo)
	h, _ := seeded(t, s.server.Client().Transport)
	added, err := h.secrets.Add(t.Context(), secret.NewSecret{Name: "key", Value: value, Sites: []string{s.host()}})
	require.NoError(t, err)
	require.NoError(t, h.secrets.Give(t.Context(), added.ID, "ann"))

	_, err = h.secrets.Send(t.Context(), "ann", secret.Request{Secret: added.ID, URL: s.server.URL + "/"})
	require.ErrorIs(t, err, secret.ErrNoPlaceholder)
	_, err = h.secrets.Send(t.Context(), "ann", secret.Request{
		Secret: added.ID, Method: "TRACE", URL: s.server.URL + "/?key=" + secret.Placeholder,
	})
	require.ErrorIs(t, err, secret.ErrMethod)
	_, err = h.secrets.Send(t.Context(), "ann", secret.Request{Secret: "nothing", URL: s.server.URL + "/"})
	require.ErrorIs(t, err, secret.ErrNotFound)
	assert.Empty(t, s.requests())
	requests, err := h.messages.Requests(t.Context())
	require.NoError(t, err)
	assert.Empty(t, requests, "a secret the hub does not hold asks the owner nothing")
}

func TestSend_FailureHoldsNoValue(t *testing.T) {
	s := newSite(t, echo)
	h, _ := seeded(t, s.server.Client().Transport)
	added, err := h.secrets.Add(t.Context(), secret.NewSecret{Name: "key", Value: value, Sites: []string{s.host()}})
	require.NoError(t, err)
	require.NoError(t, h.secrets.Give(t.Context(), added.ID, "ann"))
	s.server.Close()

	_, err = h.secrets.Send(t.Context(), "ann", secret.Request{
		Secret: added.ID, URL: s.server.URL + "/?key=" + secret.Placeholder,
	})

	require.ErrorIs(t, err, secret.ErrUnreachable)
	assert.Contains(t, err.Error(), "key=[secret]", "the failure names the URL with the value cut out")
	assert.NotContains(t, err.Error(), value)
}

func TestRemove_PassesNoGrantToASecretOfTheSameName(t *testing.T) {
	h, _ := seeded(t, nil)
	added, err := h.secrets.Add(t.Context(), secret.NewSecret{Name: "key", Value: value})
	require.NoError(t, err)
	require.NoError(t, h.secrets.Give(t.Context(), added.ID, "ann"))
	_, err = h.secrets.Send(t.Context(), "bob", secret.Request{Secret: added.ID})
	require.ErrorIs(t, err, message.ErrNeedsGrant)

	require.NoError(t, h.secrets.Remove(t.Context(), added.ID))
	again, err := h.secrets.Add(t.Context(), secret.NewSecret{Name: "key", Value: value})
	require.NoError(t, err)

	assert.NotEqual(t, added.ID, again.ID, "no identifier is used again")
	assert.Empty(t, again.Uses)
	requests, err := h.messages.Requests(t.Context())
	require.NoError(t, err)
	assert.Empty(t, requests, "the request for the secret removed is closed")
}

// denyingSites is an orgpolicy.Service whose organization denies the
// sites it names and allows all else.
type denyingSites struct {
	orgpolicy.Service
	denied []string
}

func (d denyingSites) Decide(_ context.Context, _ string, a orgpolicy.Action, target string) (orgpolicy.Decision, error) {
	return orgpolicy.Decision{Covered: true, Allow: a != orgpolicy.SiteReach || !slices.Contains(d.denied, target)}, nil
}

func TestSend_IsRefusedWhereTheOrganizationDeniesTheHostBeforeTheValueIsRead(t *testing.T) {
	s := newSite(t, echo)
	host := strings.Split(s.host(), ":")[0]
	path := filepath.Join(t.TempDir(), "hub.db")
	k := &keyring{values: map[string]string{}}
	h := openWith(t, path, k, s.server.Client().Transport,
		permission.WithOrganizations(denyingSites{denied: []string{host}}))
	db, err := store.Open(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	_, err = participant.NewService(participantsqlite.New(db), bots{}).
		CreateBot(t.Context(), participant.NewBot{Name: "ann"})
	require.NoError(t, err)
	added, err := h.secrets.Add(t.Context(), secret.NewSecret{Name: "key", Value: value, Sites: []string{s.host()}})
	require.NoError(t, err)
	require.NoError(t, h.secrets.Give(t.Context(), added.ID, "ann"))
	r := bearer(s)
	r.Secret = added.ID
	reads := k.reads

	_, err = h.secrets.Send(t.Context(), "ann", r)

	require.ErrorIs(t, err, message.ErrDenied)
	assert.Empty(t, s.requests(), "nothing is sent to a site the organization denies")
	assert.Equal(t, reads, k.reads, "the value is not read from the keyring")
}

func TestChange_RefusesAnOAuthTokenAsAModelKeyAndKeepsTheKey(t *testing.T) {
	h, _ := seeded(t, nil)
	added, err := h.secrets.Add(t.Context(), secret.NewSecret{
		Name: "key", Value: value, Kind: secret.KindModel, Provider: secret.ProviderAnthropic,
		AllowedModels: []string{"claude-opus"}})
	require.NoError(t, err)

	_, err = h.secrets.Change(t.Context(), added.ID, secret.Change{
		Name: "key", Value: "sk-ant-oat01-made-up", AllowedModels: added.AllowedModels})

	require.ErrorIs(t, err, secret.ErrOAuthToken)
	assert.NotContains(t, err.Error(), "made-up")
	kept, err := h.keyring.Get(t.Context(), "secret/"+added.ID)
	require.NoError(t, err)
	assert.Equal(t, secret.Value(value), kept)
}
