package connectors_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/connectors"
	"github.com/garamsh/garam/garam-desktop/internal/connectors/sqlite"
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

// keyring is the Secret Service as a map. Absent answers as a computer
// without one; refuse fails a Set with an error that echoes the token.
type keyring struct {
	tokens  map[string]string
	absent  bool
	refuse  bool
	deletes []string
}

func (k *keyring) Available(context.Context) error {
	if k.absent {
		return connectors.ErrNoKeyring
	}
	return nil
}

func (k *keyring) Set(_ context.Context, ref, token string) error {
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

type hub struct {
	connectors  connectors.Service
	permissions permission.Service
	keyring     *keyring
}

func open(t *testing.T, path string, k *keyring) hub {
	t.Helper()
	db, err := store.Open(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	participants := participant.NewService(participantsqlite.New(db), bots{})
	require.NoError(t, participants.EnsureOwner(t.Context(), "Ada"))
	permissions := permission.NewService(
		permissionsqlite.New(db), participants, messagesqlite.New(db), time.Now)
	return hub{
		connectors:  connectors.NewService(sqlite.New(db), k, permissions),
		permissions: permissions,
		keyring:     k,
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
		KeyringRef: "connector/github", Bots: []string{},
	}, github)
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
		{"ftp://example.com", "", connectors.ErrServerURL},
		{"example.com/mcp", "", connectors.ErrServerURL},
		{"https://", "", connectors.ErrServerURL},
	} {
		_, err := h.connectors.Add(t.Context(), connectors.NewConnector{Name: "x", ServerURL: c.url, Token: c.token})
		require.ErrorIs(t, err, c.want, c.url)
	}
	_, err := h.connectors.Add(t.Context(), connectors.NewConnector{Name: " ", ServerURL: "https://example.com"})
	require.ErrorIs(t, err, connectors.ErrNoName)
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
