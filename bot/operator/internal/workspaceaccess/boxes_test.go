package workspaceaccess_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess"
)

const placeholder = "{sandbox-route:body}"

// boxes keep each Bot's last subjects, by its UID.
type boxes struct{ kept map[string]map[string]string }

func (b *boxes) Placeholder() string { return placeholder }

func (b *boxes) KeepSubjects(uid string, subjects map[string]string) {
	if b.kept == nil {
		b.kept = map[string]map[string]string{}
	}
	b.kept[uid] = subjects
}

// boxed is a place that keeps its tokens out of its workspaces, with a tool of each kind.
func boxed(t *testing.T) (*harness, *process, workspaceaccess.Declared, *boxes, *controllers) {
	t.Helper()
	kept, entries := &boxes{}, &controllers{served: []string{taskEntry}}
	h := newHarness(t, options{boxes: kept, controllers: entries})
	h.issuer.catalog = []workspaceaccess.PlaceTool{{Name: githubTool}, {Name: deployTool, Audience: deployAud}}
	declared := h.bot()
	declared.Tools = []string{githubTool, deployTool}
	h.declare(declared)
	p := h.instance(declared)
	p.running()
	return h, p, declared, kept, entries
}

// declare declares mira as declared.
func (h *harness) declare(declared workspaceaccess.Declared) {
	h.namespaces.mu.Lock()
	defer h.namespaces.mu.Unlock()
	h.namespaces.bots[workspaceaccess.Bot{Namespace: watched, Name: mira}] = declared
}

func TestTokens_OfAPlaceOfBoxesArePlaceholdersAndNoneIsMade(t *testing.T) {
	h, p, declared, kept, entries := boxed(t)
	refused := p.tokensWith(nil)
	assert.Equal(t, access.CodeWaitingForGateway, refused.code, "the tool proxy needs the Bot's own token for deploy")
	assert.Empty(t, kept.kept)
	subject := p.subject(deployAud)

	tokens := sessionTokensOf(t, p.tokensWith(map[string]string{deployTool: subject}))

	stands := access.Token{Token: placeholder, ExpiresIn: 90}
	assert.Equal(t, access.SessionTokens{
		Model: stands, Tools: map[string]access.Token{githubTool: stands, deployTool: stands, taskEntry: stands},
	}, tokens, "asked again soon, since a connector that starts again holds no subject")
	assert.Equal(t, map[string]map[string]string{declared.UID: {deployTool: subject}}, kept.kept)
	assert.NotContains(t, h.log.String(), subject)
	h.issuer.mu.Lock()
	assert.Empty(t, h.issuer.issued)
	assert.Empty(t, h.issuer.askedFor)
	h.issuer.mu.Unlock()
	assert.Empty(t, entries.issued)

	declared.Tools = []string{githubTool}
	h.declare(declared)
	assert.Equal(t, int64(3600), sessionTokensOf(t, p.tokens()).Tools[githubTool].ExpiresIn, "no subject to bring")
}

func TestWays_OfAPlaceOfBoxesAreOpenedAndAnswerPlaceholders(t *testing.T) {
	_, p, declared, _, entries := boxed(t)

	tokens := sessionTokensOf(t, p.call(http.MethodPut, waysPath+"/one", access.WayRequest{Run: oneRun}))

	assert.Equal(t, map[string]access.Token{taskEntry: {Token: placeholder, ExpiresIn: 600}}, tokens.Tools,
		"it stands as long as the way, so the way is asked for again")
	assert.Equal(t, []string{mira + "/" + declared.UID + "/hub/one/run-1"}, entries.issued)
}

func TestTool_AnswersTheToolsABotHasNow(t *testing.T) {
	h, _, declared, _, entries := boxed(t)
	bot := workspaceaccess.Bot{Namespace: watched, Name: mira}
	has := func(uid, tool string) (workspaceaccess.PlaceTool, bool) {
		t.Helper()
		got, ok, err := h.service.Tool(t.Context(), bot, uid, podProvider, tool)
		require.NoError(t, err)
		return got, ok
	}
	for name, want := range map[string]workspaceaccess.PlaceTool{
		githubTool: {Name: githubTool}, deployTool: {Name: deployTool, Audience: deployAud},
		taskEntry: {Name: taskEntry, Controller: true},
	} {
		got, ok := has(declared.UID, name)
		assert.True(t, ok, name)
		assert.Equal(t, want, got)
	}
	_, ok := has("uid-of-before", githubTool)
	assert.False(t, ok, "a Bot made again")
	_, ok, err := h.service.Tool(t.Context(), workspaceaccess.Bot{Namespace: watched, Name: "nobody"}, declared.UID,
		podProvider, githubTool)
	require.NoError(t, err)
	assert.False(t, ok)
	_, _, err = h.service.Tool(t.Context(), bot, declared.UID, "elsewhere", githubTool)
	require.Error(t, err)

	entries.served, entries.unread = nil, true
	_, _, err = h.service.Tool(t.Context(), bot, declared.UID, podProvider, taskEntry)
	require.Error(t, err, "a Bot not read yet has not lost its tool")
	entries.unread = false

	declared.Tools = []string{deployTool}
	h.declare(declared)
	_, ok = has(declared.UID, githubTool)
	assert.False(t, ok, "a tool taken from the declaration is gone at once")
	declared.NotFromGaram = true
	h.declare(declared)
	_, ok = has(declared.UID, deployTool)
	assert.False(t, ok)
}
