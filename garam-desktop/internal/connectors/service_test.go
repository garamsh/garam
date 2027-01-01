package connectors_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/connectors"
	"github.com/garamsh/garam/garam-desktop/internal/connectors/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	messagesqlite "github.com/garamsh/garam/garam-desktop/internal/message/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	participantsqlite "github.com/garamsh/garam/garam-desktop/internal/participant/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
	permissionsqlite "github.com/garamsh/garam/garam-desktop/internal/permission/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

const token = "ghp_s3cret-token-value"

type bots struct{}

func (bots) Declare(context.Context, participant.Declaration) error { return nil }

func (bots) Holds(context.Context, participant.Declaration) (bool, error) { return false, nil }
func (bots) Remove(context.Context, string) error                         { return nil }

func (bots) SetHarness(context.Context, string, string, []string) error       { return nil }
func (bots) SetModel(context.Context, string, string) error                   { return nil }
func (bots) Kinds(context.Context) ([]participant.KindStatus, error)          { return nil, nil }
func (bots) SetKind(context.Context, string, participant.WorkspaceKind) error { return nil }

// keyring is the Secret Service as a map. Absent answers as a computer
// without one; refuse fails a Set with an error that echoes the token.
type keyring struct {
	tokens  map[string]string
	absent  bool
	refuse  bool
	deletes []string
	// refuseOnce is a reference whose next keeping is refused.
	refuseOnce string
	// deadline is the one the latest keeping was given.
	deadline time.Time
}

func (k *keyring) Available(context.Context) error {
	if k.absent {
		return connectors.ErrNoKeyring
	}
	return nil
}

func (k *keyring) Get(_ context.Context, ref string) (connectors.Token, error) {
	token, ok := k.tokens[ref]
	if !ok {
		return "", connectors.ErrSignInAgain
	}
	return connectors.Token(token), nil
}

func (k *keyring) Set(ctx context.Context, ref, token string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	k.deadline, _ = ctx.Deadline()
	if k.refuseOnce == ref {
		k.refuseOnce = ""
		return errors.New("the keyring would not keep it")
	}
	if k.refuse {
		return errors.New("the keyring would not keep " + token + " under " + ref)
	}
	k.tokens[ref] = token
	return nil
}

func (k *keyring) Delete(_ context.Context, ref string) error {
	k.deletes = append(k.deletes, ref)
	delete(k.tokens, ref)
	return nil
}

// daemon is a daemon holding no bot; a tool call's grant never reaches
// it.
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

// client is a connector's server that notes what it is asked, and
// refuses the tokens in refused.
type client struct {
	servers []string
	tokens  []connectors.Token
	calls   []connectors.Call
	refused map[connectors.Token]bool
	// during runs as a listing is asked of the server.
	during func()
	// ran has a refused call be one whose tool may have run.
	ran bool
}

func (c *client) Tools(_ context.Context, server string, token connectors.Token) ([]connectors.Tool, error) {
	c.servers = append(c.servers, server)
	c.tokens = append(c.tokens, token)
	if c.during != nil {
		c.during()
	}
	if c.refused[token] {
		return nil, connectors.ErrSignInAgain
	}
	return []connectors.Tool{{Name: "search", Schema: json.RawMessage(`{"type":"object"}`), ReadOnly: true}}, nil
}

func (c *client) Call(
	_ context.Context, server string, token connectors.Token, call connectors.Call,
) (connectors.Answer, error) {
	c.servers = append(c.servers, server)
	c.tokens = append(c.tokens, token)
	c.calls = append(c.calls, call)
	if c.refused[token] {
		if c.ran {
			return connectors.Answer{}, connectors.ErrSignInAgain
		}
		return connectors.Answer{}, errors.Join(connectors.ErrNotSent, connectors.ErrSignInAgain)
	}
	return connectors.Answer{Text: "found"}, nil
}

type hub struct {
	connectors  connectors.Service
	permissions permission.Service
	messages    message.Service
	keyring     *keyring
	client      *client
	authorizer  *authorizer
}

func open(t *testing.T, path string, k *keyring, options ...permission.Option) hub {
	t.Helper()
	db, err := store.Open(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	participants := participant.NewService(participantsqlite.New(db), bots{})
	require.NoError(t, participants.EnsureOwner(t.Context(), "Ada"))
	permissions := permission.NewService(
		permissionsqlite.New(db), participants, messagesqlite.New(db), time.Now, options...)
	messages := message.NewService(messagesqlite.New(db), participants, permissions, daemon{}, time.Now)
	c := &client{refused: map[connectors.Token]bool{}}
	a := newAuthorizer()
	return hub{
		connectors:  connectors.NewService(sqlite.New(db), k, permissions, messages, c, a, provider, byCode),
		permissions: permissions,
		messages:    messages,
		keyring:     k,
		client:      c,
		authorizer:  a,
	}
}

func seeded(t *testing.T) (hub, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "hub.db")
	h := open(t, path, &keyring{tokens: map[string]string{}})
	db, err := store.Open(t.Context(), path)
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()
	_, err = participant.NewService(participantsqlite.New(db), bots{}).
		CreateBot(t.Context(), participant.NewBot{Name: "ann"})
	require.NoError(t, err)
	return h, path
}

func TestAdd_IsListedRemovedAndSurvivesARestart(t *testing.T) {
	h, path := seeded(t)

	github, err := h.connectors.Add(t.Context(), connectors.NewConnector{
		Name: "GitHub", ServerURL: "https://api.githubcopilot.com/mcp/", Token: token,
	})
	require.NoError(t, err)
	plain, err := h.connectors.Add(t.Context(), connectors.NewConnector{
		Name: "GitHub", ServerURL: "http://localhost:8080/mcp",
	})
	require.NoError(t, err)

	assert.Equal(t, connectors.Connector{
		ID: "github", Name: "GitHub", ServerURL: "https://api.githubcopilot.com/mcp/",
		KeyringRef: "connector/github", Bots: []string{}, Connected: github.Connected,
	}, github)
	assert.NotEmpty(t, github.Connected)
	assert.Equal(t, "github-2", plain.ID)
	assert.Empty(t, plain.KeyringRef)
	assert.Equal(t, map[string]string{"connector/github": token}, h.keyring.tokens)

	again := open(t, path, h.keyring)
	listed, err := again.connectors.List(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []connectors.Connector{github, plain}, listed)

	require.NoError(t, again.connectors.Remove(t.Context(), "github-2"))
	assert.Empty(t, h.keyring.deletes, "a connector without a token has no keyring entry to delete")
	require.ErrorIs(t, again.connectors.Remove(t.Context(), "github-2"), connectors.ErrNotFound)
	listed, err = open(t, path, h.keyring).connectors.List(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []connectors.Connector{github}, listed)
}

// No token value reaches hub.db, a log, an error or what the page
// reads.
func TestToken_IsOnlyInTheKeyring(t *testing.T) {
	var logged bytes.Buffer
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	h, path := seeded(t)

	added, err := h.connectors.Add(t.Context(), connectors.NewConnector{
		Name: "GitHub", ServerURL: "https://example.com/mcp", Token: token,
	})
	require.NoError(t, err)
	require.NoError(t, h.connectors.Give(t.Context(), added.ID, "ann"))
	listed, err := h.connectors.List(t.Context())
	require.NoError(t, err)

	var failures []error
	_, err = h.connectors.Add(t.Context(), connectors.NewConnector{
		Name: "plain", ServerURL: "http://example.com/mcp", Token: token,
	})
	failures = append(failures, err)
	h.keyring.refuse = true
	_, err = h.connectors.Add(t.Context(), connectors.NewConnector{
		Name: "refused", ServerURL: "https://example.com/mcp", Token: token,
	})
	failures = append(failures, err)
	h.keyring.refuse = false
	h.keyring.absent = true
	_, err = h.connectors.Add(t.Context(), connectors.NewConnector{
		Name: "absent", ServerURL: "https://example.com/mcp", Token: token,
	})
	failures = append(failures, err)

	page, err := json.Marshal([]any{added, listed})
	require.NoError(t, err)
	assert.NotContains(t, string(page), token)
	for _, failure := range failures {
		require.Error(t, failure)
		assert.NotContains(t, failure.Error(), token)
	}
	assert.NotContains(t, logged.String(), token)
	files, err := filepath.Glob(path + "*")
	require.NoError(t, err)
	require.NotEmpty(t, files)
	for _, file := range files {
		kept, err := os.ReadFile(file)
		require.NoError(t, err)
		assert.NotContains(t, string(kept), token, file)
	}
	assert.Equal(t, map[string]string{"connector/github": token}, h.keyring.tokens)
}

func TestAdd_WithoutAKeyringIsRefusedAndKeepsNothing(t *testing.T) {
	h, _ := seeded(t)
	h.keyring.absent = true

	for _, c := range []connectors.NewConnector{
		{Name: "GitHub", ServerURL: "https://example.com/mcp", Token: token},
		{Name: "GitHub", ServerURL: "https://example.com/mcp"},
	} {
		_, err := h.connectors.Add(t.Context(), c)
		require.ErrorIs(t, err, connectors.ErrNoKeyring)
		assert.Contains(t, err.Error(), "Secret Service")
	}
	listed, err := h.connectors.List(t.Context())
	require.NoError(t, err)
	assert.Empty(t, listed)
	assert.Empty(t, h.keyring.tokens)
}

func TestAdd_RefusedByTheKeyringKeepsNoConnector(t *testing.T) {
	h, _ := seeded(t)
	h.keyring.refuse = true

	_, err := h.connectors.Add(t.Context(), connectors.NewConnector{
		Name: "GitHub", ServerURL: "https://example.com/mcp", Token: token,
	})

	require.Error(t, err)
	listed, err := h.connectors.List(t.Context())
	require.NoError(t, err)
	assert.Empty(t, listed)
}

func TestAdd_RefusesAServerURLThatWouldLeakOrIsNoURL(t *testing.T) {
	h, _ := seeded(t)

	for _, c := range []struct {
		url, token string
		want       error
	}{
		{"http://example.com/mcp", token, connectors.ErrInsecure},
		{"https://user:pass@example.com/mcp", "", connectors.ErrCredentialInURL},
		{"https://example.com/mcp?api_key=s3cret", "", connectors.ErrCredentialInURL},
		{"https://example.com/mcp#s3cret", "", connectors.ErrCredentialInURL},
		{"ftp://example.com", "", connectors.ErrServerURL},
		{"example.com/mcp", "", connectors.ErrServerURL},
		{"https://", "", connectors.ErrServerURL},
	} {
		_, err := h.connectors.Add(t.Context(), connectors.NewConnector{Name: "x", ServerURL: c.url, Token: c.token})
		require.ErrorIs(t, err, c.want, c.url)
	}
	_, err := h.connectors.Add(t.Context(), connectors.NewConnector{Name: " ", ServerURL: "https://example.com"})
	require.ErrorIs(t, err, connectors.ErrNoName)
	_, err = h.connectors.Add(t.Context(), connectors.NewConnector{
		Name: "x", ServerURL: "https://example.com:8443/v1/mcp", Token: token,
	})
	require.NoError(t, err)
}

func TestGive_AllowsTheToolCallUntilTakenBack(t *testing.T) {
	h, _ := seeded(t)
	added, err := h.connectors.Add(t.Context(), connectors.NewConnector{Name: "GitHub", ServerURL: "https://example.com"})
	require.NoError(t, err)
	check := func() permission.Answer {
		answer, err := h.permissions.Check(t.Context(), "ann", permission.ActionToolCall, added.ID, permission.About{})
		require.NoError(t, err)
		return answer
	}

	require.NoError(t, h.connectors.Give(t.Context(), added.ID, "ann"))
	assert.Equal(t, permission.AnswerAllow, check())
	listed, err := h.connectors.List(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []string{"ann"}, listed[0].Bots)

	require.NoError(t, h.connectors.TakeBack(t.Context(), added.ID, "ann"))
	assert.Equal(t, permission.AnswerNeedsGrant, check())
	require.ErrorIs(t, h.connectors.Give(t.Context(), "nothing", "ann"), connectors.ErrNotFound)
}

// working is every bot working for an organization once it is set.
type working struct{ for_ *bool }

func (w working) Standing(context.Context, string) (permission.Standing, string, error) {
	if *w.for_ {
		return permission.StandingActive, "org:acme", nil
	}
	return permission.StandingNone, "", nil
}

func TestList_NamesTheBotsAnOrganizationBlocks(t *testing.T) {
	registered := false
	_, path := seeded(t)
	h := open(t, path, &keyring{tokens: map[string]string{}},
		permission.WithRegistrations(working{for_: &registered}))
	added, err := h.connectors.Add(t.Context(), connectors.NewConnector{Name: "Files", ServerURL: "https://example.com"})
	require.NoError(t, err)
	require.NoError(t, h.connectors.Give(t.Context(), added.ID, "ann"))
	blocked := func() []string {
		listed, err := h.connectors.List(t.Context())
		require.NoError(t, err)
		return listed[0].Blocked
	}
	assert.Empty(t, blocked())

	registered = true

	assert.Equal(t, []string{"ann"}, blocked())
}

func TestSetAsks_ANewGrantDoesNotAskAndTakingItBackDropsTheValue(t *testing.T) {
	h, _ := seeded(t)
	added, err := h.connectors.Add(t.Context(), connectors.NewConnector{Name: "Files", ServerURL: "https://example.com"})
	require.NoError(t, err)
	require.ErrorIs(t, h.connectors.SetAsks(t.Context(), added.ID, "ann", true), permission.ErrNotGiven)
	require.NoError(t, h.connectors.Give(t.Context(), added.ID, "ann"))
	asks := func() bool {
		asks, err := h.connectors.Asks(t.Context(), added.ID, "ann")
		require.NoError(t, err)
		return asks
	}
	assert.False(t, asks())

	require.NoError(t, h.connectors.SetAsks(t.Context(), added.ID, "ann", true))
	require.NoError(t, h.connectors.Give(t.Context(), added.ID, "ann"))
	assert.True(t, asks(), "giving it again keeps the value")
	listed, err := h.connectors.List(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []string{"ann"}, listed[0].Asking)

	require.NoError(t, h.connectors.TakeBack(t.Context(), added.ID, "ann"))
	require.NoError(t, h.connectors.Give(t.Context(), added.ID, "ann"))
	assert.False(t, asks())
}

func TestTools_BelievesReadOnlyOfAServiceOfGaramsListAlone(t *testing.T) {
	h, _ := seeded(t)
	added, err := h.connectors.Add(t.Context(), connectors.NewConnector{Name: "Files", ServerURL: "https://example.com"})
	require.NoError(t, err)
	signedIn := signIn(t, h, connectors.Tokens{Access: "access"})

	byHand, err := h.connectors.Tools(t.Context(), added.ID)
	require.NoError(t, err)
	listed, err := h.connectors.Tools(t.Context(), signedIn.Connector.ID)
	require.NoError(t, err)

	assert.False(t, byHand[0].ReadOnly)
	assert.True(t, listed[0].ReadOnly)
}

func TestRemove_DeletesTheKeyringEntryAndEveryGrant(t *testing.T) {
	h, _ := seeded(t)
	added, err := h.connectors.Add(t.Context(), connectors.NewConnector{
		Name: "GitHub", ServerURL: "https://example.com", Token: token,
	})
	require.NoError(t, err)
	require.NoError(t, h.connectors.Give(t.Context(), added.ID, "ann"))

	require.NoError(t, h.connectors.Remove(t.Context(), added.ID))

	assert.Equal(t, []string{"connector/github"}, h.keyring.deletes)
	assert.Empty(t, h.keyring.tokens)
	principals, err := h.permissions.Principals(t.Context(), permission.ActionToolCall, added.ID)
	require.NoError(t, err)
	assert.Empty(t, principals)
	answer, err := h.permissions.Check(t.Context(), "ann", permission.ActionToolCall, added.ID, permission.About{})
	require.NoError(t, err)
	assert.Equal(t, permission.AnswerNeedsGrant, answer)
}

// A grant, or a grant request, left on an identifier by a connector
// that is gone does not pass to the next connector given it.
func TestAdd_GrantsNothingLeftByAnEarlierConnectorOfItsIdentifier(t *testing.T) {
	h, _ := seeded(t)
	first, err := h.connectors.Add(t.Context(), connectors.NewConnector{Name: "GitHub", ServerURL: "https://example.com"})
	require.NoError(t, err)
	require.ErrorIs(t, h.messages.UseTool(t.Context(), "ann", first.ID), message.ErrNeedsGrant)
	asked, err := h.messages.Requests(t.Context())
	require.NoError(t, err)
	require.Len(t, asked, 1)

	require.NoError(t, h.connectors.Remove(t.Context(), first.ID))
	require.ErrorIs(t, h.messages.Grant(t.Context(), asked[0].ID), message.ErrUnknown,
		"a request for a removed connector stayed open")

	// What a bot asking after the removal, and a Give racing it, leave.
	require.ErrorIs(t, h.messages.UseTool(t.Context(), "ann", first.ID), message.ErrNeedsGrant)
	late, err := h.messages.Requests(t.Context())
	require.NoError(t, err)
	require.Len(t, late, 1)
	require.NoError(t, h.permissions.Grant(t.Context(),
		permission.Grant{Principal: "ann", Action: permission.ActionToolCall, Resource: first.ID}))

	second, err := h.connectors.Add(t.Context(), connectors.NewConnector{Name: "GitHub", ServerURL: "https://elsewhere.example"})
	require.NoError(t, err)
	require.Equal(t, first.ID, second.ID)
	answer, err := h.permissions.Check(t.Context(), "ann", permission.ActionToolCall, second.ID, permission.About{})
	require.NoError(t, err)
	assert.Equal(t, permission.AnswerNeedsGrant, answer)
	require.ErrorIs(t, h.messages.Grant(t.Context(), late[0].ID), message.ErrUnknown)

	// A request asked of the new connector is granted as ever.
	require.ErrorIs(t, h.messages.UseTool(t.Context(), "ann", second.ID), message.ErrNeedsGrant)
	fresh, err := h.messages.Requests(t.Context())
	require.NoError(t, err)
	require.Len(t, fresh, 1)
	require.NoError(t, h.messages.Grant(t.Context(), fresh[0].ID))
	require.NoError(t, h.messages.UseTool(t.Context(), "ann", second.ID))
}

// The token is read from the keyring for each listing and call, so a
// token kept anew is the one sent next.
func TestTools_ReadsTheTokenFromTheKeyringForEachCall(t *testing.T) {
	h, _ := seeded(t)
	added, err := h.connectors.Add(t.Context(), connectors.NewConnector{
		Name: "GitHub", ServerURL: "https://example.com/mcp", Token: token,
	})
	require.NoError(t, err)
	plain, err := h.connectors.Add(t.Context(), connectors.NewConnector{Name: "Local", ServerURL: "http://localhost:8080/mcp"})
	require.NoError(t, err)

	tools, err := h.connectors.Tools(t.Context(), added.ID)
	require.NoError(t, err)
	assert.Equal(t, "search", tools[0].Name)
	h.keyring.tokens[added.KeyringRef] = "ghp_kept-anew"
	answer, err := h.connectors.Call(t.Context(), added.ID, connectors.Call{
		Tool: "search", Arguments: json.RawMessage(`{"q":"garam"}`),
	})
	require.NoError(t, err)
	assert.Equal(t, "found", answer.Text)
	_, err = h.connectors.Tools(t.Context(), plain.ID)
	require.NoError(t, err)

	assert.Equal(t, []string{"https://example.com/mcp", "https://example.com/mcp", "http://localhost:8080/mcp"},
		h.client.servers)
	assert.Equal(t, []connectors.Token{token, "ghp_kept-anew", ""}, h.client.tokens)
	assert.Equal(t, []connectors.Call{{Tool: "search", Arguments: json.RawMessage(`{"q":"garam"}`)}}, h.client.calls)
	_, err = h.connectors.Tools(t.Context(), "nothing")
	require.ErrorIs(t, err, connectors.ErrNotFound)
}

func TestTools_ATokenGoneFromTheKeyringSaysToSignInAgain(t *testing.T) {
	h, _ := seeded(t)
	added, err := h.connectors.Add(t.Context(), connectors.NewConnector{
		Name: "GitHub", ServerURL: "https://example.com/mcp", Token: token,
	})
	require.NoError(t, err)
	delete(h.keyring.tokens, added.KeyringRef)

	_, err = h.connectors.Tools(t.Context(), added.ID)

	require.ErrorIs(t, err, connectors.ErrSignInAgain)
	assert.Empty(t, h.client.servers, "the server was asked without the token")
}

func TestCall_RefusesArgumentsThatAreNoObject(t *testing.T) {
	h, _ := seeded(t)
	added, err := h.connectors.Add(t.Context(), connectors.NewConnector{Name: "GitHub", ServerURL: "https://example.com"})
	require.NoError(t, err)

	for _, arguments := range []string{`[1]`, `"x"`, `null`, `{`} {
		_, err := h.connectors.Call(t.Context(), added.ID, connectors.Call{Tool: "search", Arguments: json.RawMessage(arguments)})
		require.ErrorIs(t, err, connectors.ErrArguments, arguments)
	}
	assert.Empty(t, h.client.calls)
	for _, arguments := range []string{`{}`, ``} {
		_, err := h.connectors.Call(t.Context(), added.ID, connectors.Call{Tool: "search", Arguments: json.RawMessage(arguments)})
		require.NoError(t, err, arguments)
	}
	assert.Len(t, h.client.calls, 2)
}

// A token prints as [token] in an error or a log line.
func TestToken_PrintsAsNoValue(t *testing.T) {
	var logged bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logged, nil))
	value := connectors.Token(token)

	logger.Info("listing", "token", value)
	printed := fmt.Sprintf("%v %s %+v %#v %q", value, value, value, value, value)

	assert.NotContains(t, logged.String(), token)
	assert.Contains(t, logged.String(), "[token]")
	assert.NotContains(t, printed, token)
	assert.Equal(t, token, string(value))
}
