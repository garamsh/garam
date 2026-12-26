package daemon_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/api/daemon/v1alpha1/reference"
	declared "github.com/garamsh/garam/bot/api/declaration/v1alpha1"

	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/outside"
	"github.com/garamsh/garam/garam-desktop/internal/outside/daemon"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// serve starts the reference daemon and answers the Bots written to it
// by name.
func serve(t *testing.T) map[string]v1alpha1.Bot {
	t.Helper()
	dir, err := os.MkdirTemp("", "outd-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "api.sock")
	listener, err := v1alpha1.Listen(socket, -1)
	require.NoError(t, err)
	api := reference.New(reference.Options{Admitted: []int{os.Getuid()}, Owners: []int{os.Getuid()}}).Handler()
	written := map[string]v1alpha1.Bot{}
	server := &http.Server{ConnContext: v1alpha1.ConnContext, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut && filepath.Dir(r.URL.Path) == v1alpha1.Prefix+"/objects/Bot" {
			var body bytes.Buffer
			_, _ = body.ReadFrom(r.Body)
			var bot v1alpha1.Bot
			if json.Unmarshal(body.Bytes(), &bot) == nil {
				written[bot.Name] = bot
			}
			r.Body = io.NopCloser(&body)
		}
		api.ServeHTTP(w, r)
	})}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	t.Setenv(v1alpha1.SocketEnv, socket)
	return written
}

func TestDeclare_GivesTheConfinedBotWhoItIsAndAKeyAlone(t *testing.T) {
	written := serve(t)
	client := place.New(nil)
	bot := v1alpha1.Bot{}
	bot.Name = "scout"
	bot.Spec = declared.BotSpec{
		Persona: declared.Persona{
			Role: "Lead", Soul: "Calm.", Instructions: "Answer in Korean.\n\n" + participant.MemoryNote,
			Config: []declared.ConfigFile{{Path: "skills/report/SKILL.md", Content: "How."}, {Path: "settings.json", Content: `{}`}},
		},
		// The owner's bot leaves how it reaches its model to the place.
		Agent: declared.Agent{Harness: "claude-code", Model: "claude-opus-5-5"},
		Permissions: declared.Permissions{
			Tools:   []declared.ToolPermission{{Name: place.HubEntry}, {Name: "mail", Server: "https://mail.example.com/mcp"}},
			Secrets: []declared.SecretKeyRef{"github/token"},
			Egress:  []declared.EgressPermission{{Host: "github.com"}},
		},
		Placement: declared.PlacementShared,
	}
	_, err := client.Create(t.Context(), place.OfBot(bot))
	require.NoError(t, err)

	require.NoError(t, daemon.New(client).Declare(t.Context(), "errand-1", "scout",
		[]bottool.Tool{{Name: bottool.SendChat, Schema: json.RawMessage(`{"type":"object"}`)}}))

	assert.Equal(t, declared.BotSpec{
		Persona: declared.Persona{
			Role: "Lead", Soul: "Calm.", Instructions: "Answer in Korean.\n\n" + outside.Rules,
			Config: []declared.ConfigFile{{Path: "skills/report/SKILL.md", Content: "How."}},
		},
		Agent: declared.Agent{Harness: "claude-code", Model: "claude-opus-5-5", Auth: declared.AuthAPIKey, Confined: true},
		Permissions: declared.Permissions{
			Tools:  []declared.ToolPermission{{Name: place.HubEntry}},
			Egress: []declared.EgressPermission{{Host: "api.anthropic.com"}, {Host: "platform.claude.com"}},
		},
		Workspaces: []declared.WorkspaceAttachment{{Name: "home", Template: &declared.WorkspaceTemplate{
			Lifetime: declared.LifetimeBot,
		}}},
		Placement: declared.PlacementShared,
	}, written["errand-1"].Spec, "a field that is not named here is one the confined Bot must not have")
	assert.Equal(t, v1alpha1.OldForm{Classes: map[string]string{"home": place.StandardClass}}, written["errand-1"].OldForm)
}

func TestDeclareErrand_KeepsHowTheOwnersBotReachesItsModel(t *testing.T) {
	written := serve(t)
	client := place.New(nil)
	bot := v1alpha1.Bot{}
	bot.Name = "scout"
	bot.Spec = declared.BotSpec{
		Persona:   declared.Persona{Role: "Lead"},
		Agent:     declared.Agent{Harness: "claude-code", Model: "claude-opus-5-5", Auth: declared.AuthSubscription},
		Placement: declared.PlacementShared,
	}
	_, err := client.Create(t.Context(), place.OfBot(bot))
	require.NoError(t, err)

	require.NoError(t, client.DeclareErrand(t.Context(), "errand-2", "scout", "a soul", "instructions", ""))

	assert.Equal(t, declared.AuthSubscription, written["errand-2"].Spec.Agent.Auth)
}
