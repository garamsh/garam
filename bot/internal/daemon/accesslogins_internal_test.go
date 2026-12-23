package daemon

import (
	"crypto/ecdsa"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	declaration "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"github.com/garamsh/garam/bot/api/egresssocket"
	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/internal/daemon/accounts"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// loginsAccess is gatewayAccess at a place of login folders, whose moves are p's.
func loginsAccess(t *testing.T, p *movePlace, models []egresssocket.Model) (*accessServer, *onePlace, *service) {
	t.Helper()
	s, place, svc := gatewayAccess(t, "", models)
	provider := s.providers["container"]
	require.NoError(t, egresssocket.MarkModelsListed(provider.EgressGateway))
	provider.Images = map[string]string{}
	for _, harness := range []string{"claude-code", "codex", "opencode", "antigravity"} {
		provider.Images[harness] = "registry.example/" + harness + "@sha256:" + strings.Repeat("0", 64)
	}
	provider.Logins = p.open(t)
	kept := svc.(*service)
	kept.opts.Accounts = provider.Logins.opts.Accounts
	return s, place, kept
}

// accountOf acquires ada's workspace, waiting while the place says to, and answers the account it is
// named for.
func accountOf(t *testing.T, s *accessServer, place *onePlace, key *ecdsa.PrivateKey) (string, bool) {
	t.Helper()
	require.EventuallyWithT(t, func(c *assert.CollectT) {
		answer := send(t, s, place, key, http.MethodPut, access.WorkspacesPath+"main")
		assert.Equal(c, http.StatusOK, answer.Code, "%s", answer.Body)
	}, 10*time.Second, 100*time.Millisecond)
	all, err := s.providers["container"].Provider.List(t.Context())
	require.NoError(t, err)
	require.Len(t, all, 1)
	account, ok := all[0].Spec.Labels[hostworkspace.LabelAccount]
	return account, ok
}

func TestAccessServer_NamesTheAccountOfAWorkspaceOnLoginFolders(t *testing.T) {
	key := []egresssocket.Model{{Provider: "anthropic", Secret: "s", Placeholder: "p"}, {Provider: "openai", Secret: "s", Placeholder: "p"}}
	for name, tt := range map[string]struct {
		harness, model string
		models         []egresssocket.Model
		account        string
	}{
		"claude-code's sign-in":     {harness: "claude-code", account: "default"},
		"claude-code on a key":      {harness: "claude-code", models: key},
		"codex's sign-in":           {harness: "codex", account: "default"},
		"codex on a key":            {harness: "codex", models: key},
		"opencode's own login":      {harness: "opencode", model: "anthropic/x", account: "default"},
		"opencode on a key":         {harness: "opencode", model: "anthropic/x", models: key},
		"antigravity, of a keyring": {harness: "antigravity"},
	} {
		t.Run(name, func(t *testing.T) {
			s, place, svc := loginsAccess(t, newMovePlace(t), tt.models)
			svc.using["ada"] = "default"
			putAdaRuns(t, svc, tt.harness, tt.model)
			account, named := accountOf(t, s, place, newKey(t))
			assert.Equal(t, tt.account, account)
			assert.Equal(t, tt.account != "", named, "a workspace on no login names none")
			if tt.models != nil {
				assert.NotContains(t, svc.using, "ada", "a refusal of its key is no account's")
			}
		})
	}
}

// A workspace made before the login folders names no account; it is named before it runs again.
func TestAccessServer_NamesAWorkspaceOfBeforeOnceItsRecordsAreCopied(t *testing.T) {
	p := newMovePlace(t)
	p.setShown(hostworkspace.ErrShown)
	s, place, _ := loginsAccess(t, p, nil)
	provider := s.providers["container"]
	logins := provider.Logins
	provider.Logins = nil
	key := newKey(t)
	require.Equal(t, http.StatusOK, send(t, s, place, key, http.MethodPut, access.WorkspacesPath+"main").Code)
	all, err := provider.Provider.List(t.Context())
	require.NoError(t, err)
	name := all[0].Name
	unnamed := all[0].Spec
	delete(unnamed.Labels, hostworkspace.LabelAccount)
	require.NoError(t, provider.Provider.Delete(t.Context(), name))
	_, _, err = provider.Provider.Create(t.Context(), name, unnamed)
	require.NoError(t, err)
	_, err = provider.Provider.Stop(t.Context(), name, 0)
	require.NoError(t, err)

	provider.Logins = logins
	waiting := send(t, s, place, key, http.MethodPut, access.WorkspacesPath+"main")
	require.Equal(t, http.StatusServiceUnavailable, waiting.Code)
	held, err := provider.Provider.Get(t.Context(), name)
	require.NoError(t, err)
	assert.NotEqual(t, workspace.PhaseRunning, held.Status.Phase)
	assert.NotContains(t, held.Spec.Labels, hostworkspace.LabelAccount)

	p.setShown(nil)
	account, _ := accountOf(t, s, place, key)
	assert.Equal(t, "default", account)
}

func TestAccessServer_ABotOnAKeyThePlaceDoesNotHoldIsGivenNoLogin(t *testing.T) {
	for _, harness := range []string{"claude-code", "codex", "opencode"} {
		t.Run(harness, func(t *testing.T) {
			s, place, svc := loginsAccess(t, newMovePlace(t), nil)
			putAdaRuns(t, svc, harness, "anthropic/x")
			key := newKey(t)
			account, _ := accountOf(t, s, place, key)
			require.Equal(t, "default", account, "it runs where it declares nothing")
			svc.mu.Lock()
			ada, ok := svc.botLocked("ada")
			require.True(t, ok)
			ada.Spec.Agent.Auth = declaration.AuthAPIKey
			svc.mu.Unlock()
			answer := send(t, s, place, key, http.MethodPut, access.WorkspacesPath+"main")
			assert.Equal(t, http.StatusServiceUnavailable, answer.Code)
			assert.Contains(t, answer.Body.String(), "no model key")
		})
	}
}

func TestAccessServer_ABotWhoseKeysCannotBeReadWaits(t *testing.T) {
	for _, harness := range []string{"claude-code", "codex", "opencode"} {
		for _, auth := range []declaration.AgentAuth{"", declaration.AuthAPIKey} {
			t.Run(harness+" "+string(auth), func(t *testing.T) {
				key := []egresssocket.Model{{Provider: "anthropic", Secret: "s", Placeholder: "p"}, {Provider: "openai", Secret: "s", Placeholder: "p"}}
				s, place, svc := loginsAccess(t, newMovePlace(t), key)
				putAdaRuns(t, svc, harness, "anthropic/x")
				svc.mu.Lock()
				ada, ok := svc.botLocked("ada")
				require.True(t, ok)
				ada.Spec.Agent.Auth = auth
				svc.mu.Unlock()
				file := egresssocket.ModelsFile(s.providers["container"].EgressGateway, "ada")
				require.NoError(t, os.WriteFile(file, []byte("[{"), 0o600))
				asked := newKey(t)
				answer := send(t, s, place, asked, http.MethodPut, access.WorkspacesPath+"main")
				assert.Equal(t, http.StatusServiceUnavailable, answer.Code)
				assert.Contains(t, answer.Body.String(), "cannot be read")
				require.NoError(t, egresssocket.WriteModels(s.providers["container"].EgressGateway, "ada", key))
				_, named := accountOf(t, s, place, asked)
				assert.False(t, named)
			})
		}
	}
}

// A Bot whose key the desktop has not listed yet looks as one that has none: it is not run on the
// owner's login meanwhile.
func TestAccessServer_ABotWaitsUntilTheModelKeysAreListed(t *testing.T) {
	s, place, svc := loginsAccess(t, newMovePlace(t), nil)
	putAdaRuns(t, svc, "claude-code", "")
	dir := s.providers["container"].EgressGateway
	require.NoError(t, egresssocket.UnmarkModelsListed(dir))
	key := newKey(t)
	answer := send(t, s, place, key, http.MethodPut, access.WorkspacesPath+"main")
	assert.Equal(t, http.StatusServiceUnavailable, answer.Code)
	assert.Contains(t, answer.Body.String(), "has not listed the bots' model keys yet")

	require.NoError(t, egresssocket.MarkModelsListed(dir))
	account, _ := accountOf(t, s, place, key)
	assert.Equal(t, "default", account)
}

// A key the owner gave that the gateway cannot put in is no reason to run on their login, unless
// another of the same provider can be.
func TestAccessServer_ABotWithAKeyOfNoUseIsGivenNoLogin(t *testing.T) {
	for missing, why := range map[string]string{
		egresssocket.MissingValue: "not in the owner's keyring", egresssocket.MissingRefused: "may not use it now", "aLaterOne": "may not use it now",
	} {
		s, place, svc := loginsAccess(t, newMovePlace(t), []egresssocket.Model{{Provider: "anthropic", Missing: missing}})
		putAdaRuns(t, svc, "claude-code", "")
		key := newKey(t)
		answer := send(t, s, place, key, http.MethodPut, access.WorkspacesPath+"main")
		assert.Equal(t, http.StatusServiceUnavailable, answer.Code)
		assert.Contains(t, answer.Body.String(), why)

		require.NoError(t, egresssocket.WriteModels(s.providers["container"].EgressGateway, "ada", []egresssocket.Model{
			{Provider: "anthropic", Missing: missing}, {Provider: "anthropic", Secret: "s", Placeholder: "p"},
		}))
		_, onAccount := accountOf(t, s, place, key)
		assert.False(t, onAccount, "it runs on the other key")
	}
}

func TestAccessServer_ABotWhoseHarnessTakesNoModelKeyWaitsForNoList(t *testing.T) {
	s, place, svc := loginsAccess(t, newMovePlace(t), nil)
	require.NoError(t, egresssocket.UnmarkModelsListed(s.providers["container"].EgressGateway))
	putAdaRuns(t, svc, "antigravity", "")
	accountOf(t, s, place, newKey(t))
}

func TestEngineAccount_ALoginFoldersRefusedAccountWaitsForASignIn(t *testing.T) {
	s, store, _, _, second := accountPlace(t)
	require.NoError(t, store.Remove(hostworkspace.ClaudeHarness, second))
	require.NoError(t, s.opts.Accounts.Expire(hostworkspace.ClaudeHarness, "default"))
	_, err := s.EngineAccount("mira")
	require.ErrorIs(t, err, ErrAuthExhausted)
	require.NoError(t, s.opts.Accounts.Renewed(hostworkspace.ClaudeHarness, "default"))
	got, err := s.EngineAccount("mira")
	require.NoError(t, err)
	assert.Equal(t, "default", got.ID)
}

// A place without login folders has no login for a Bot whose workspace of before still has its HOME: the
// Bot waits with its messages, rather than fail each on an engine that is not signed in, and goes on by
// itself on a login or a model key.
func TestAccessServer_ABotWithNoLoginAndNoModelKeyWaitsUntilThePlaceHasOne(t *testing.T) {
	keys := []egresssocket.Model{{Provider: "anthropic", Secret: "s", Placeholder: "p"}, {Provider: "openai", Secret: "s", Placeholder: "p"}}
	for harness, account := range map[string]string{"claude-code": "default", "codex": "default", "opencode": "default", "antigravity": ""} {
		for _, auth := range []declaration.AgentAuth{"", declaration.AuthSubscription} {
			t.Run(harness+" "+string(auth), func(t *testing.T) {
				s, place, svc := loginsAccess(t, newMovePlace(t), nil)
				provider := s.providers["container"]
				putAdaRuns(t, svc, harness, "anthropic/x")
				svc.mu.Lock()
				ada, ok := svc.botLocked("ada")
				require.True(t, ok)
				ada.Spec.Agent.Auth = auth
				svc.mu.Unlock()
				key := newKey(t)
				accountOf(t, s, place, key)
				logins := provider.Logins
				provider.Logins, provider.Loginless = nil, true

				answer := send(t, s, place, key, http.MethodPut, access.WorkspacesPath+"main")
				assert.Equal(t, http.StatusServiceUnavailable, answer.Code, "%s", answer.Body)
				assert.Contains(t, answer.Body.String(), noLogin)

				if auth == "" && harness != "antigravity" {
					require.NoError(t, egresssocket.WriteModels(provider.EgressGateway, "ada", keys))
					assert.Equal(t, http.StatusOK, send(t, s, place, key, http.MethodPut, access.WorkspacesPath+"main").Code, "on a model key")
					require.NoError(t, egresssocket.WriteModels(provider.EgressGateway, "ada", nil))
				}
				provider.Logins, provider.Loginless = logins, false
				got, _ := accountOf(t, s, place, key)
				assert.Equal(t, account, got)
			})
		}
	}
}

// opencode runs a model on the computer or a free one with no login and no key, so a Bot on one waits for
// neither, whether the place has login folders or not.
func TestAccessServer_OpencodeOnAModelThatNeedsNoLoginWaitsForNone(t *testing.T) {
	for _, model := range []string{"ollama/x", "opencode/free", ""} {
		for name, change := range map[string]func(p *WorkspaceProvider){
			"with login folders": func(*WorkspaceProvider) {},
			"with login folders, on a PC with no folder of its own": func(p *WorkspaceProvider) { delete(p.Logins.opts.Own, "opencode") },
			"with none": func(p *WorkspaceProvider) { p.Logins, p.Loginless = nil, true },
		} {
			t.Run(model+" "+name, func(t *testing.T) {
				s, place, svc := loginsAccess(t, newMovePlace(t), nil)
				provider := s.providers["container"]
				require.NoError(t, egresssocket.UnmarkModelsListed(provider.EgressGateway))
				putAdaRuns(t, svc, "opencode", model)
				change(provider)
				accountOf(t, s, place, newKey(t))
			})
		}
	}
}

// opencode's login is in the person's own folder of it, so a PC with none has no login for it.
func TestAccessServer_OpencodeWithNoLoginOnThePCWaitsForAKey_MSG12(t *testing.T) {
	s, place, svc := loginsAccess(t, newMovePlace(t), nil)
	provider := s.providers["container"]
	delete(provider.Logins.opts.Own, "opencode")
	svc.SetLoginFolders(&WorkspaceProvider{Name: "container", Guard: openGuard(t, svc.opts.StateDir, &loginEngine{}), Logins: provider.Logins, EgressGateway: provider.EgressGateway})
	putAdaRuns(t, svc, "opencode", "anthropic/x")
	_, err := svc.GiveMessage("ada", "m", "hello", nil, nil)
	require.NoError(t, err)
	key := newKey(t)
	answer := send(t, s, place, key, http.MethodPut, access.WorkspacesPath+"main")
	assert.Equal(t, http.StatusServiceUnavailable, answer.Code)
	assert.Contains(t, answer.Body.String(), "no model key")
	assert.Equal(t, v1alpha1.ReasonNoModelKey, reasonOf(t, svc, "ada", "m"))

	require.NoError(t, egresssocket.WriteModels(provider.EgressGateway, "ada", []egresssocket.Model{{Provider: "anthropic", Secret: "s", Placeholder: "p"}}))
	accountOf(t, s, place, key)
	assert.Empty(t, reasonOf(t, svc, "ada", "m"))
}

// The person signs in to opencode after the daemon started, and the Bot that waits goes on by itself.
func TestAccessServer_OpencodeGoesOnOnceThePersonSignedInOnThePC_MSG12(t *testing.T) {
	s, place, svc := loginsAccess(t, newMovePlace(t), nil)
	provider := s.providers["container"]
	own := filepath.Join(t.TempDir(), "opencode")
	provider.Logins.opts.Own["opencode"] = own
	svc.SetLoginFolders(&WorkspaceProvider{Name: "container", Guard: openGuard(t, svc.opts.StateDir, &loginEngine{}), Logins: provider.Logins, EgressGateway: provider.EgressGateway})
	putAdaRuns(t, svc, "opencode", "anthropic/x")
	_, err := svc.GiveMessage("ada", "m", "hello", nil, nil)
	require.NoError(t, err)
	key := newKey(t)
	assert.Equal(t, http.StatusServiceUnavailable, send(t, s, place, key, http.MethodPut, access.WorkspacesPath+"main").Code)
	assert.Equal(t, v1alpha1.ReasonNoModelKey, reasonOf(t, svc, "ada", "m"))

	require.NoError(t, os.Mkdir(own, 0o700))
	account, _ := accountOf(t, s, place, key)
	assert.Equal(t, "default", account)
	assert.Empty(t, reasonOf(t, svc, "ada", "m"))
}

// The place links both kinds: ada's workspace is the container provider's, where she signed in inside it,
// and the logins and the keys are the host sandbox's, whose engine is not even on the PC.
func TestAccessServer_ABotOfAContainerWaitsForNoLoginOfThePlace(t *testing.T) {
	for _, harness := range []string{"claude-code", "codex"} {
		t.Run(harness, func(t *testing.T) {
			s, place, svc := loginsAccess(t, newMovePlace(t), nil)
			of := func(provider string) {
				_, _, err := svc.PutObject(v1alpha1.KindWorkspaceClass, "standard", []byte(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"WorkspaceClass",`+
					`"metadata":{"name":"standard"},"spec":{"provider":"`+provider+`","resources":{"cpu":"1","memory":"1Gi","disk":"1Gi"}}}`), Precondition{})
				require.NoError(t, err)
			}
			container := s.providers["container"]
			host := *container
			host.Name, host.Guard = "host-sandbox", openGuard(t, svc.opts.StateDir, &loginEngine{unfit: ErrNoEngine})
			container.Name, container.Logins, container.EgressGateway = "container", nil, ""
			s.providers["host-sandbox"] = &host
			svc.SetLoginFolders(&host)
			require.NoError(t, egresssocket.UnmarkModelsListed(host.EgressGateway))
			require.NoError(t, svc.opts.Accounts.Expire(harness, accounts.DefaultID))
			of("container")
			putAdaRuns(t, svc, harness, "")
			_, err := svc.GiveMessage("ada", "m", "hello", nil, nil)
			require.NoError(t, err)
			svc.mu.Lock()
			svc.using["ada"] = accounts.DefaultID
			svc.mu.Unlock()

			key := newKey(t)
			answer := send(t, s, place, key, http.MethodPut, access.WorkspacesPath+"main")
			require.Equal(t, http.StatusOK, answer.Code, "%s", answer.Body)
			svc.mu.Lock()
			assert.NotContains(t, svc.using, "ada", "she runs on no account of the place's")
			svc.mu.Unlock()
			assert.Empty(t, svc.LoginWaits(t.Context(), "ada"), "her tasks run")
			assert.Empty(t, reasonOf(t, svc, "ada", "m"))
			assert.Empty(t, svc.waitingBots(harness))
			svc.mu.Lock()
			ada, ok := svc.botLocked("ada")
			require.True(t, ok)
			_, exhausted := svc.authExhaustedLocked(ada)
			svc.mu.Unlock()
			assert.False(t, exhausted)

			// The same Bot in the host sandbox waits for the login there.
			of("host-sandbox")
			require.NoError(t, egresssocket.MarkModelsListed(host.EgressGateway))
			assert.Equal(t, v1alpha1.ReasonSignInNeeded, reasonOf(t, svc, "ada", "m"))
			assert.Equal(t, []string{"ada"}, svc.waitingBots(harness)[accounts.DefaultID])
			answer = send(t, s, place, key, http.MethodPut, access.WorkspacesPath+"main")
			assert.Equal(t, http.StatusServiceUnavailable, answer.Code, "%s", answer.Body)
		})
	}
}

func TestAccessServer_NamesTheWorkspaceOfAConfinedBot(t *testing.T) {
	for _, confined := range []bool{true, false} {
		s, place, _, svc := socketAccess(t, v1alpha1.PlacePC, "")
		_, _, err := svc.PutObject(v1alpha1.KindBot, "ada", []byte(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot","metadata":{"name":"ada"},`+
			`"spec":{"persona":{"role":"Helper"},"agent":{"harness":"claude-code","confined":`+strconv.FormatBool(confined)+`},`+
			`"permissions":{"egress":[{"host":"api.anthropic.com"}]},"workspaces":[{"name":"main","template":{"class":"standard","lifetime":"Bot"}}]}}`), Precondition{})
		require.NoError(t, err)
		acquired(t, s, place, newKey(t))
		all, err := s.providers["container"].Provider.List(t.Context())
		require.NoError(t, err)
		require.Len(t, all, 1)
		_, named := all[0].Spec.Labels[hostworkspace.LabelConfined]
		assert.Equal(t, confined, named)
	}
}
