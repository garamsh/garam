package daemon

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	declaration "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/api/workspace/v1alpha1/workspacefake"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// chatOf is the declaration of the Bot name that works for lead as a chat, with the spec of its workspace.
func chatOf(name, lead, agent, template string) string {
	return `{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot","metadata":{"name":"` + name + `"},` +
		`"spec":{"persona":{"role":"Helper"},"agent":{` + agent + `},` +
		`"workspaces":[{"name":"main","template":{` + template + `}}],"worksFor":{"bot":"` + lead + `","as":"Chat"}}}`
}

const (
	chatAgent    = `"harness":"claude-code"`
	chatTemplate = `"class":"standard","lifetime":"Bot"`
)

// sharing is newStopped at a place whose provider "host" shares a Bot's data volume.
func sharing(t *testing.T) *stopped {
	t.Helper()
	p := newStopped(t)
	p.opts.SharingProvider = "host"
	p.restarts("child-1")

	return p
}

// A chat is made where a provider shares a data volume, and neither it nor the Bot it works for names another.
func TestWorksFor_AChatIsMadeWhereItsHomeCanBeShared_OBJ13(t *testing.T) {
	p := sharing(t)
	require.NoError(t, p.puts("chat", chatOf("chat", "ada", chatAgent, `"lifetime":"Bot"`)), "control: it asks no sandbox")
	_, _, err := p.PutObject(v1alpha1.KindWorkspaceClass, "elsewhere", []byte(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"WorkspaceClass",`+
		`"metadata":{"name":"elsewhere"},"spec":{"provider":"container","resources":{"cpu":"1","memory":"1Gi","disk":"1Gi"}}}`), Precondition{})
	require.NoError(t, err)

	err = p.puts("other", chatOf("other", "ada", chatAgent, `"class":"elsewhere","lifetime":"Bot"`))
	require.ErrorContains(t, err, "shares another bot's home", "its own class")

	_, _, err = p.PutObject(v1alpha1.KindBot, "away", []byte(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot","metadata":{"name":"away"},`+
		`"spec":{"persona":{"role":"Helper"},"agent":{"harness":"claude-code"},"workspaces":[{"name":"main","template":{"class":"elsewhere","lifetime":"Bot"}}]}}`), Precondition{})
	require.NoError(t, err)
	err = p.puts("other", chatOf("other", "away", chatAgent, `"lifetime":"Bot"`))
	require.ErrorContains(t, err, "shares another bot's home", "the class of the one it works for")
}

// What holds the tasks of a Bot holds those of its chats, whose runs use the same volume.
func TestMessageEnvironment_AChatBeginsNoTaskWhileTheOneItWorksForIsHeld(t *testing.T) {
	p := sharing(t)
	require.NoError(t, p.puts("chat", chatOf("chat", "ada", chatAgent, `"lifetime":"Bot"`)))
	_, err := p.GiveMessage("chat", "m", v1alpha1.NewMessage{Content: "hello"})
	require.NoError(t, err)

	for name, hold := range map[string]func(string) func(){"held": p.HoldTasks, "moving": p.HoldNewTasks} {
		release := hold("ada")
		_, err = p.MessageEnvironment("chat", "m")
		require.ErrorIs(t, err, ErrNotKept, name)
		release()
	}

	_, err = p.MessageEnvironment("chat", "m")
	require.NoError(t, err, "control")
}

// turnedOffWithAChat is turnedOff with the chat "chat" of ada.
func turnedOffWithAChat(t *testing.T) (*accessServer, *onePlace, workspace.Provider, *service, string) {
	t.Helper()
	s, place, provider, kept := turnedOff(t)
	kept.opts.SharingProvider = "container"
	_, _, err := kept.PutObject(v1alpha1.KindBot, "chat", []byte(chatOf("chat", "ada", `"harness":"claude-code","auth":"apiKey"`, chatTemplate)), Precondition{})
	require.NoError(t, err)
	uid, ok := kept.BotUID("chat")
	require.True(t, ok)

	return s, place, provider, kept, uid
}

// The one entry that turns the isolation of a Bot off turns that of its chats off: a chat has none of its own.
func TestUnisolated_AChatGoesByTheEntryOfTheOneItWorksFor(t *testing.T) {
	_, place, _, kept, uid := turnedOffWithAChat(t)

	assert.True(t, kept.Unisolated(uid))
	entry, err := kept.Object(v1alpha1.KindBot, "chat")
	require.NoError(t, err)
	assert.True(t, entry.IsolationOff)

	kept.opts.Unisolates = func(held string) bool { return held == uid }
	assert.False(t, kept.Unisolated(uid), "an entry that names the chat opens nothing")
	assert.NotEqual(t, uid, place.uid, "control")
}

// A run of a chat is known by the identity of the one it works for, so the chat is said unisolated while one goes on.
func TestUnisolated_AChatIsSaidOpenWhileARunOfTheOneItWorksForIs(t *testing.T) {
	_, place, _, kept, _ := turnedOffWithAChat(t)
	kept.opts.Unisolates = func(string) bool { return false }
	said := func() bool {
		entry, err := kept.Object(v1alpha1.KindBot, "chat")
		require.NoError(t, err)

		return entry.Unisolated
	}
	require.False(t, said(), "control")

	kept.SetOpenRuns([]OpenRuns{opened{place.uid}})

	assert.True(t, said())
}

// A chat runs on the own login of the Bot it works for, and is given none of its own.
func TestOwnLogin_AChatRunsOnThatOfTheOneItWorksForAndTakesNone(t *testing.T) {
	s, _, open := ownPlace(t)
	s.mu.Lock()
	s.opts.SharingProvider = "host"
	s.mu.Unlock()
	_, _, err := s.PutObject(v1alpha1.KindBot, "chat", []byte(chatOf("chat", "ada", chatAgent, chatTemplate)), Precondition{})
	require.NoError(t, err)
	turn(s, open, true)

	s.mu.Lock()
	ada := s.botUIDs["ada"]
	chat, _ := s.botLocked("chat")
	of, own := s.ownLoginLocked(chat)
	takes := s.takesOwnLoginLocked(chat)
	s.mu.Unlock()

	require.True(t, own)
	assert.Equal(t, ada, of)
	assert.False(t, takes)
	_, err = s.StartOwnLogin(t.Context(), hostworkspace.ClaudeHarness, "chat", "")
	assert.Error(t, err)
}

// A chat's workspace shares the volume of that of the Bot it works for, and waits until there is one.
func TestAcquire_AChatSharesTheWorkspaceOfTheOneItWorksFor(t *testing.T) {
	s, place, _, svc := socketAccess(t, v1alpha1.PlacePC, "")
	provider := workspacefake.New(workspace.Capabilities{Labels: true, Sockets: true, SharedHome: true})
	s.providers["container"].Provider = provider
	kept := svc.(*service)
	kept.opts.SharingProvider = "container"
	_, _, err := kept.PutObject(v1alpha1.KindBot, "chat", []byte(chatOf("chat", "ada", chatAgent, chatTemplate)), Precondition{})
	require.NoError(t, err)
	uid, ok := kept.BotUID("chat")
	require.True(t, ok)
	place.uids = map[string]string{"ada": place.uid, "chat": uid}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	early := sendFor(t, s, place, key, "chat", http.MethodPut, access.WorkspacesPath+"main")
	require.Contains(t, early.Body.String(), "has no workspace yet")

	acquired(t, s, place, key)
	response := sendFor(t, s, place, key, "chat", http.MethodPut, access.WorkspacesPath+"main")
	require.Equal(t, http.StatusOK, response.Code, "acquire: %s", response.Body)

	all, err := provider.List(t.Context())
	require.NoError(t, err)
	require.Len(t, all, 2)
	of := workspaceName(place.Place().ID, "ada", place.uid, "main", false)
	own := workspaceName(place.Place().ID, "chat", uid, "main", false)
	for _, w := range all {
		if w.Name == own {
			assert.Equal(t, of, w.Spec.HomeOf)
		} else {
			assert.Equal(t, of, w.Name)
			assert.Empty(t, w.Spec.HomeOf)
		}
	}
}

// A chat is refused, or waits, where its workspace would not find the volume it is to share.
func TestShareHome_AsksForTheVolumeWhereItIsFound(t *testing.T) {
	_, place, _, _ := socketAccess(t, v1alpha1.PlacePC, "")
	routed := &WorkspaceProvider{Name: "host", Isolated: workspacefake.New(workspace.Capabilities{})}
	share := func(change func(*caller, *target, *workspace.Capabilities)) (workspace.Spec, error) {
		c := caller{attachment: "main", place: place, bot: AccessBot{UID: "side", Shares: &SharedBot{
			Name: "ada", UID: "now", Provider: "host", Attachments: []declaration.WorkspaceAttachment{{Name: "main"}},
		}}}
		tg, caps := target{provider: routed}, workspace.Capabilities{SharedHome: true}
		change(&c, &tg, &caps)
		var spec workspace.Spec

		return spec, shareHome(c, tg, caps, &spec)
	}
	id := place.Place().ID

	spec, err := share(func(*caller, *target, *workspace.Capabilities) {})
	require.NoError(t, err)
	assert.Equal(t, workspaceName(id, "ada", "now", "main", true), spec.HomeOf, "at the provider with no network")
	spec, err = share(func(c *caller, _ *target, _ *workspace.Capabilities) { c.bot.Egress, c.bot.Shares.Egress = true, true })
	require.NoError(t, err)
	assert.Equal(t, workspaceName(id, "ada", "now", "main", false), spec.HomeOf)

	for _, refused := range []struct {
		why    string
		change func(*caller, *target, *workspace.Capabilities)
	}{
		{"permissions.egress", func(c *caller, _ *target, _ *workspace.Capabilities) { c.bot.Egress = true }},
		{"shares another bot's home", func(_ *caller, _ *target, caps *workspace.Capabilities) { caps.SharedHome = false }},
		{"shares another bot's home", func(c *caller, _ *target, _ *workspace.Capabilities) { c.bot.Shares.Provider = "container" }},
		{"has no workspace main", func(c *caller, _ *target, _ *workspace.Capabilities) { c.bot.Shares.Attachments = nil }},
	} {
		_, err := share(refused.change)
		assert.ErrorContains(t, err, refused.why)
	}
}
