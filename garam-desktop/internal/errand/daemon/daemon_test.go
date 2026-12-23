package daemon_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/api/daemon/v1alpha1/reference"
	declared "github.com/garamsh/garam/bot/api/declaration/v1alpha1"

	"github.com/garamsh/garam/garam-desktop/internal/errand"
	"github.com/garamsh/garam/garam-desktop/internal/errand/daemon"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// served is the reference daemon, whose answers tell changes.
type served struct {
	*reference.Server
	tell func(path string, answer map[string]any)
	// written is the last Bot written by its name.
	written map[string]declared.Bot
}

func serve(t *testing.T) *served {
	t.Helper()
	dir, err := os.MkdirTemp("", "errand-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "api.sock")
	listener, err := v1alpha1.Listen(socket, -1)
	require.NoError(t, err)
	s := &served{Server: reference.New(reference.Options{Admitted: []int{os.Getuid()}, Owners: []int{os.Getuid()}}), written: map[string]declared.Bot{}}
	api := s.Handler()
	server := &http.Server{ConnContext: v1alpha1.ConnContext, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut && filepath.Dir(r.URL.Path) == v1alpha1.Prefix+"/objects/Bot" {
			var body bytes.Buffer
			_, _ = body.ReadFrom(r.Body)
			var bot declared.Bot
			if json.Unmarshal(body.Bytes(), &bot) == nil {
				s.written[bot.Name] = bot
			}
			r.Body = io.NopCloser(&body)
		}
		if s.tell == nil || r.Method != http.MethodGet {
			api.ServeHTTP(w, r)
			return
		}
		answer := httptest.NewRecorder()
		api.ServeHTTP(answer, r)
		body := answer.Body.Bytes()
		var object map[string]any
		if json.Unmarshal(body, &object) == nil {
			s.tell(r.URL.Path, object)
			body, _ = json.Marshal(object)
		}
		for name, values := range answer.Header() {
			w.Header()[name] = values
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		w.WriteHeader(answer.Code)
		_, _ = w.Write(body)
	})}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	t.Setenv(v1alpha1.SocketEnv, socket)
	return s
}

// scout is a bot of the owner's with everything a bot can have.
func scout(t *testing.T, client *place.Client) {
	t.Helper()
	bot := declared.Bot{}
	bot.Name = "scout"
	bot.Annotations = map[string]string{"garam.sh/definition": "d1"}
	start := metav1.Now()
	bot.Spec = declared.BotSpec{
		Persona: declared.Persona{
			Role: "Lead", Soul: "Calm.", Instructions: "Answer in Korean.\n\n" + participant.MemoryNote,
			Config: []declared.ConfigFile{
				{Path: "skills/report/SKILL.md", Content: "How to report."}, {Path: "skills/report/reference/a.md", Content: "More."},
				{Path: "CLAUDE.md", Content: "Be exact."}, {Path: "settings.json", Content: `{"hooks":{}}`},
				{Path: "agents/helper.md", Content: "Help."},
			},
		},
		Agent: declared.Agent{Harness: "claude-code", Model: "claude-opus-5-5", WorkerModel: "claude-haiku-5-5", PaidKeys: true},
		Permissions: declared.Permissions{
			Tools:   []declared.ToolPermission{{Name: place.HubEntry}, {Name: "mail", Server: "https://mail.example.com/mcp"}},
			Secrets: []declared.SecretKeyRef{"github/token"},
			Egress:  []declared.EgressPermission{{Host: "github.com"}},
		},
		Workspaces: []declared.WorkspaceAttachment{{Name: "home", Template: &declared.WorkspaceTemplate{
			Class: place.StandardClass, Lifetime: declared.LifetimeBot,
		}}},
		Placement: declared.PlacementShared, WorkspaceStart: &start,
	}
	_, err := client.Create(t.Context(), place.OfBot(bot))
	require.NoError(t, err)
}

func TestDeclare_GivesTheErrandsBotNothingButWhoItIs(t *testing.T) {
	s := serve(t)
	client := place.New(nil)
	scout(t, client)
	p := daemon.New(client)
	persona, err := p.Persona(t.Context(), "scout")
	require.NoError(t, err)
	assert.Equal(t, errand.Persona{
		Soul: "Calm.", Instructions: "Answer in Korean.", Guide: "Be exact.",
		Skills: []errand.Skill{{Name: "report", Files: map[string]string{"SKILL.md": "How to report.", "reference/a.md": "More."}}},
	}, persona)

	require.NoError(t, p.Declare(t.Context(), "errand-1", "scout", persona, errand.Tools()))

	written := s.written["errand-1"]
	assert.Equal(t, declared.BotSpec{
		Persona: declared.Persona{
			Role: "Lead", Soul: "Calm.", Instructions: persona.Declared(),
			Config: []declared.ConfigFile{
				{Path: "skills/report/SKILL.md", Content: "How to report."}, {Path: "skills/report/reference/a.md", Content: "More."},
				{Path: "CLAUDE.md", Content: "Be exact."},
			},
		},
		Agent: declared.Agent{Harness: "claude-code", Model: "claude-opus-5-5", WorkerModel: "claude-haiku-5-5", PaidKeys: true, Confined: true},
		Permissions: declared.Permissions{
			Tools:  []declared.ToolPermission{{Name: place.HubEntry}},
			Egress: []declared.EgressPermission{{Host: "api.anthropic.com"}, {Host: "platform.claude.com"}},
		},
		Workspaces: []declared.WorkspaceAttachment{{Name: "home", Template: &declared.WorkspaceTemplate{
			Class: place.StandardClass, Lifetime: declared.LifetimeBot,
		}}},
		Placement: declared.PlacementShared,
	}, written.Spec, "a field that is not named here is one the errand's bot must not have")
	assert.NotContains(t, written.Spec.Persona.Instructions, participant.MemoryNote)
}

func TestPlace_RunsAnErrandBesideTheOwnersBots(t *testing.T) {
	s := serve(t)
	client := place.New(nil)
	scout(t, client)
	p := daemon.New(client)
	persona, err := p.Persona(t.Context(), "scout")
	require.NoError(t, err)
	require.NoError(t, p.Declare(t.Context(), "errand-1", "scout", persona, errand.Tools()))
	require.NoError(t, p.Give(t.Context(), "errand-1", "m1", "Do it."))
	require.NoError(t, p.Give(t.Context(), "errand-1", "m1", "Do it."), "a message it holds is the same one")

	names, err := p.Names(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []string{"errand-1"}, names)
	owners, err := client.Bots(t.Context())
	require.NoError(t, err)
	require.Len(t, owners, 1, "no list of the owner's bots has it")
	assert.Equal(t, "scout", owners[0].Name)

	now, err := p.Read(t.Context(), "errand-1", "m1")
	require.NoError(t, err)
	assert.Equal(t, errand.Progress{}, now)
	require.NoError(t, s.StartMessageTask("errand-1", "work", "m1"))
	now, err = p.Read(t.Context(), "errand-1", "m1")
	require.NoError(t, err)
	assert.Equal(t, errand.Progress{Started: true}, now)
	require.NoError(t, s.FinishMessage("errand-1", "m1", v1alpha1.OutcomeDone, "x"))
	now, err = p.Read(t.Context(), "errand-1", "m1")
	require.NoError(t, err)
	assert.True(t, now.Ended)

	held, err := p.Settle(t.Context(), "errand-1", "m1")
	require.NoError(t, err)
	assert.False(t, held)
	stopped, err := client.Describe(t.Context(), "errand-1")
	require.NoError(t, err)
	assert.True(t, stopped.Stopped, "it runs only during a run")

	before := stopped.Revision
	require.NoError(t, p.Declare(t.Context(), "errand-1", "scout", persona, errand.Tools()))
	same, err := client.Describe(t.Context(), "errand-1")
	require.NoError(t, err)
	assert.Equal(t, before, same.Revision, "one that is as it was is not written again")
	persona.Instructions = "Answer in English."
	require.NoError(t, p.Declare(t.Context(), "errand-1", "scout", persona, errand.Tools()))
	assert.Contains(t, s.written["errand-1"].Spec.Persona.Instructions, "Answer in English.")

	require.NoError(t, p.Remove(t.Context(), "errand-1"))
	names, err = p.Names(t.Context())
	require.NoError(t, err)
	assert.Empty(t, names)
	require.NoError(t, p.Remove(t.Context(), "errand-1"), "one that is gone is removed")
	_, err = p.Settle(t.Context(), "errand-1", "m1")
	require.ErrorIs(t, err, errand.ErrGone)
	_, err = p.Persona(t.Context(), "nobody")
	require.ErrorIs(t, err, errand.ErrGone)
}

func TestDeclare_TakesNoNameOfTheOwnersBot(t *testing.T) {
	serve(t)
	client := place.New(nil)
	scout(t, client)
	require.Error(t, daemon.New(client).Declare(t.Context(), "scout", "scout", errand.Persona{}, nil))
	got, err := client.Describe(t.Context(), "scout")
	require.NoError(t, err)
	assert.False(t, got.Stopped)
}

func TestUnable_SaysWhyAndNeverVouchesForWhatItDoesNotKnow(t *testing.T) {
	bot := func(reason string) func(string, map[string]any) {
		return func(path string, answer map[string]any) {
			if path == v1alpha1.Prefix+"/objects/Bot/scout" && reason != "" {
				answer["confinedReason"] = reason
			}
		}
	}
	for name, c := range map[string]struct {
		tell func(string, map[string]any)
		want errand.Reason
	}{
		"able":         {bot(""), ""},
		"company plan": {bot(v1alpha1.ReasonPlanNotPersonal), v1alpha1.ReasonPlanNotPersonal},
		"other engine": {bot(v1alpha1.ReasonEngineNotConfined), v1alpha1.ReasonEngineNotConfined},
		"a later word": {bot("someLaterReason"), "someLaterReason"},
		"developer mode": {func(path string, answer map[string]any) {
			if path == v1alpha1.Prefix+"/place" {
				answer["developerMode"] = true
			}
		}, errand.ReasonDeveloperMode},
		"an older daemon": {func(path string, answer map[string]any) {
			if path == v1alpha1.VersionsPath {
				answer["versions"] = []any{map[string]any{"version": v1alpha1.Version, "specRelease": "0.35.0"}}
			}
		}, errand.ReasonDaemonOlder},
	} {
		t.Run(name, func(t *testing.T) {
			s := serve(t)
			client := place.New(nil)
			scout(t, client)
			s.tell = c.tell
			got, err := daemon.New(client).Unable(t.Context(), "scout")
			require.NoError(t, err)
			assert.Equal(t, c.want, got)
		})
	}
}
