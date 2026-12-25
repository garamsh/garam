package daemon

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/api/egresssocket"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/internal/daemon/accounts"
)

// authKeys are a model key of each harness's model API.
var authKeys = []egresssocket.Model{
	{Provider: "anthropic", Secret: "s", Placeholder: "p"}, {Provider: "openai", Secret: "s", Placeholder: "p"},
}

// keysDir is a folder of the egress gateway that lists every Bot's model keys, and keys as ada's.
func keysDir(t *testing.T, keys []egresssocket.Model) string {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(egresssocket.Sockets(dir), 0o700))
	require.NoError(t, egresssocket.WriteModels(dir, "ada", keys))
	require.NoError(t, egresssocket.MarkModelsListed(dir))
	return dir
}

// putAdaAs declares ada of the harness, with more of her agent's fields.
func putAdaAs(t *testing.T, s *service, harness, more string) {
	t.Helper()
	_, _, err := s.PutObject(v1alpha1.KindBot, "ada", []byte(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot","metadata":{"name":"ada"},`+
		`"spec":{"persona":{"role":"Helper"},"agent":{"harness":"`+harness+`"`+more+`},`+
		`"workspaces":[{"name":"main","template":{"class":"standard","lifetime":"Bot"}}]}}`), Precondition{})
	require.NoError(t, err)
}

// kindOf is ada's auth kind as the daemon reports her, which is what an automation asks before it runs
// her unattended, and as her workspace's destinations are made from.
func kindOf(t *testing.T, s *service) string {
	t.Helper()
	entry, err := s.Object(v1alpha1.KindBot, "ada")
	require.NoError(t, err)
	access, ok, err := s.AccessBot("ada")
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, entry.AuthKind, access.AuthKind, "the report and the workspace agree")
	return entry.AuthKind
}

func TestAuthKind_IsOfWhatTheBotRunsOn_OBJ9(t *testing.T) {
	for _, harness := range []string{"claude-code", "codex"} {
		for _, confined := range []bool{false, true} {
			name, more := harness, ""
			if confined {
				name, more = harness+", confined", `,"confined":true},"permissions":{"egress":[{"host":"api.anthropic.com"}]`
			}
			t.Run(name+" where the place keeps its login", func(t *testing.T) {
				dir := keysDir(t, nil)
				s, _ := guardedPlaceOf(t, &loginEngine{}, WorkspaceProvider{Name: "host-sandbox", EgressGateway: dir})
				if confined {
					require.NoError(t, s.DeleteObject(v1alpha1.KindBot, "ada", "", Precondition{}))
				}
				putAdaAs(t, s, harness, more)
				assert.Equal(t, v1alpha1.AuthKindSubscription, kindOf(t, s), "with no model key")

				require.NoError(t, egresssocket.WriteModels(dir, "ada", authKeys))
				assert.Equal(t, v1alpha1.AuthKindSubscription, kindOf(t, s), "her workspace was not asked for since the daemon started")
				s.WorkspaceOnKey("ada", true)
				assert.Equal(t, v1alpha1.AuthKindAPIKey, kindOf(t, s), "with a model key")

				require.NoError(t, egresssocket.WriteModels(dir, "ada", nil))
				assert.Equal(t, v1alpha1.AuthKindSubscription, kindOf(t, s), "the moment its key is taken away")
			})
			t.Run(name+" where the place keeps no login", func(t *testing.T) {
				dir := keysDir(t, nil)
				s := loginFoldersPlace(t)
				s.SetLoginless(&WorkspaceProvider{Name: "host-sandbox", EgressGateway: dir})
				putAdaAs(t, s, harness, more)
				for _, keys := range [][]egresssocket.Model{nil, authKeys, nil} {
					require.NoError(t, egresssocket.WriteModels(dir, "ada", keys))
					assert.Equal(t, v1alpha1.AuthKindAPIKey, kindOf(t, s), "with %d model keys", len(keys))
				}
			})
		}
	}
}

func TestAuthKind_WhatCannotBeToldIsASubscription_OBJ9(t *testing.T) {
	missing := func(why string) func(t *testing.T, s *service, dir string) {
		return func(t *testing.T, _ *service, dir string) {
			t.Helper()
			require.NoError(t, egresssocket.WriteModels(dir, "ada", []egresssocket.Model{
				{Provider: "anthropic", Missing: why}, {Provider: "openai", Missing: why},
			}))
		}
	}
	for _, harness := range []string{"claude-code", "codex"} {
		other := map[string]string{"claude-code": "openai", "codex": "anthropic"}[harness]
		for name, tt := range map[string]struct {
			agent string
			does  func(t *testing.T, s *service, dir string)
		}{
			"the list of keys cannot be read": {"", func(t *testing.T, _ *service, dir string) {
				t.Helper()
				require.NoError(t, os.WriteFile(egresssocket.ModelsFile(dir, "ada"), []byte("[{"), 0o600))
			}},
			"the list has not come yet": {"", func(t *testing.T, _ *service, dir string) {
				t.Helper()
				require.NoError(t, egresssocket.WriteModels(dir, "ada", nil))
				require.NoError(t, egresssocket.UnmarkModelsListed(dir))
			}},
			"the key has no value": {"", missing(egresssocket.MissingValue)},
			"the key is refused":   {"", missing(egresssocket.MissingRefused)},
			"the key is of another model API": {"", func(t *testing.T, _ *service, dir string) {
				t.Helper()
				require.NoError(t, egresssocket.WriteModels(dir, "ada", []egresssocket.Model{{Provider: other, Secret: "s", Placeholder: "p"}}))
			}},
			"it declares a key and has none": {`,"auth":"apiKey"`, func(t *testing.T, _ *service, dir string) {
				t.Helper()
				require.NoError(t, egresssocket.WriteModels(dir, "ada", nil))
			}},
			"it declares a login and has a key": {`,"auth":"subscription"`, func(*testing.T, *service, string) {}},
			"it works at another provider": {"", func(t *testing.T, s *service, _ string) {
				t.Helper()
				_, _, err := s.PutObject(v1alpha1.KindWorkspaceClass, "standard", []byte(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"WorkspaceClass",`+
					`"metadata":{"name":"standard"},"spec":{"provider":"container","resources":{"cpu":"1","memory":"1Gi","disk":"1Gi"}}}`), Precondition{})
				require.NoError(t, err)
			}},
			"the place has no gateway of keys, and the daemon runs in a folder of some": {"", func(t *testing.T, s *service, dir string) {
				t.Helper()
				t.Chdir(dir)
				s.mu.Lock()
				defer s.mu.Unlock()
				s.modelKeys = ""
			}},
			"its workspace goes on with the login it was made on": {"", func(_ *testing.T, s *service, _ string) {
				s.WorkspaceGoesOn("ada", accounts.DefaultID, false)
			}},
			"its workspace was asked for on a login": {"", func(_ *testing.T, s *service, _ string) {
				s.WorkspaceOnKey("ada", false)
			}},
		} {
			t.Run(harness+": "+name, func(t *testing.T) {
				dir := keysDir(t, authKeys)
				s, _ := guardedPlaceOf(t, &loginEngine{}, WorkspaceProvider{Name: "host-sandbox", EgressGateway: dir})
				putAdaAs(t, s, harness, tt.agent)
				s.WorkspaceOnKey("ada", true)
				tt.does(t, s, dir)
				assert.Equal(t, v1alpha1.AuthKindSubscription, kindOf(t, s))
			})
		}
	}
}

// A Bot given a key goes on with the login its workspace was made on until the workspace is asked for
// again, and one whose key was taken away is a subscription's before that.
func TestAuthKind_ABotGivenAKeyIsOfTheKeyOnceItsWorkspaceIs_OBJ9(t *testing.T) {
	for _, harness := range []string{"claude-code", "codex"} {
		t.Run(harness, func(t *testing.T) {
			s, place, svc := loginsAccess(t, newMovePlace(t), nil)
			provider := s.providers["container"]
			putAdaRuns(t, svc, harness, "")
			svc.mu.Lock()
			svc.logins[harness] = &login{Login: v1alpha1.Login{Harness: harness, State: v1alpha1.LoginUnknown}}
			svc.modelKeys, svc.loginProvider = provider.EgressGateway, "container"
			svc.mu.Unlock()
			key := newKey(t)
			account, _ := accountOf(t, s, place, key)
			require.Equal(t, accounts.DefaultID, account)
			assert.Equal(t, v1alpha1.AuthKindSubscription, kindOf(t, svc))

			require.NoError(t, egresssocket.WriteModels(provider.EgressGateway, "ada", authKeys))
			assert.Equal(t, v1alpha1.AuthKindSubscription, kindOf(t, svc), "its workspace is still the login's")
			_, named := accountOf(t, s, place, key)
			require.False(t, named)
			assert.Equal(t, v1alpha1.AuthKindAPIKey, kindOf(t, svc))

			require.NoError(t, egresssocket.WriteModels(provider.EgressGateway, "ada", nil))
			assert.Equal(t, v1alpha1.AuthKindSubscription, kindOf(t, svc), "its next workspace is the login's")
		})
	}
}

// Where the place keeps no login of the harness nothing is asked of the keys, so a Bot of a cluster and
// one of OpenCode have the destinations they had.
func TestAuthKind_ABotOfNoLoginOfThePlaceKeepsItsDestinations_OBJ9(t *testing.T) {
	served := workspace.Capabilities{GatewayHosts: true}
	hosts := func(t *testing.T, s *service) []string {
		t.Helper()
		access, ok, err := s.AccessBot("ada")
		require.NoError(t, err)
		require.True(t, ok)
		return gatewayHostsOf(access, served)
	}
	t.Run("a cluster's", func(t *testing.T) {
		s := noClaudeSignInPlace(t)
		_, _, err := s.PutObject(v1alpha1.KindBot, "ada", []byte(strings.ReplaceAll(claudeBotDeclaration, "kai", "ada")), Precondition{})
		require.NoError(t, err)
		assert.Equal(t, v1alpha1.AuthKindAPIKey, kindOf(t, s))
		assert.Nil(t, hosts(t, s))
	})
	for name, keys := range map[string][]egresssocket.Model{"with no key": nil, "with a key": authKeys} {
		t.Run("OpenCode's "+name, func(t *testing.T) {
			s, _ := guardedPlaceOf(t, &loginEngine{}, WorkspaceProvider{Name: "host-sandbox", EgressGateway: keysDir(t, keys)})
			putAdaAs(t, s, "opencode", `,"model":"anthropic/x"`)
			assert.Equal(t, v1alpha1.AuthKindAPIKey, kindOf(t, s))
			assert.Nil(t, hosts(t, s))
		})
	}
}
