package bodyworkspace_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	bodyv1 "github.com/garamsh/adam/pkg/sdk/contract/adam/body/v1alpha1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/internal/bodyadapter"
	"github.com/garamsh/garam/bot/pkg/bodyworkspace"
)

// TestAdamsCoreTakesTheSpecOfABodysPod gives Adam's real core, which ADAM_CORE names, what the adapter
// makes of the spec in the Pod's environment. The adapter's other tests run against Adam's fake core,
// which does not check a spec as the core does. No launcher runs, so no plugin joins: the core takes
// the spec, and the turn is not given to it without the computer.
func TestAdamsCoreTakesTheSpecOfABodysPod(t *testing.T) {
	core := os.Getenv("ADAM_CORE")
	if core == "" {
		if os.Getenv("GARAM_BOT_REQUIRE_ADAM") != "" {
			t.Fatal("GARAM_BOT_REQUIRE_ADAM is set and ADAM_CORE names no program")
		}
		t.Skip("ADAM_CORE names no adam-core program")
	}
	for name, tc := range map[string]struct {
		basePath string
		tools    bool
	}{
		"a route with a basePath, and tool servers": {basePath: "/api", tools: true},
		"a route with a basePath":                   {basePath: "/api"},
		"a route at the host's root, and tools":     {tools: true},
		"a route at the host's root":                {},
	} {
		t.Run(name, func(t *testing.T) {
			c := newCluster(t, bodyworkspace.Route{
				Secret: "anthropic-key-1", EgressPolicy: "model-anthropic", Host: "api.anthropic.com:443", BasePath: tc.basePath,
			})
			if !tc.tools {
				c.body.Tools = nil
			}
			_, _, err := c.Create(t.Context(), workspace, hostSpec)
			require.NoError(t, err)
			body := startCore(t, core)

			outcome, reason := turn(t, body, adapterSpec(t, c))

			assert.Equal(t, agent.OutcomeFailed, outcome)
			assert.Equal(t, "the body's connection to the computer was not there within 1s, so the turn was "+
				"not given to the model", reason)
			status, err := body.GetStatus(t.Context(), &bodyv1.GetStatusRequest{})
			require.NoError(t, err)
			assert.Equal(t, uint64(1), status.GetStatus().GetRevision())
		})
	}
}

// adapterSpec is the spec in the environment of the Pod's adapter.
func adapterSpec(t *testing.T, c *cluster) *bodyv1.Spec {
	t.Helper()
	for _, container := range c.pod(t, workspace).Spec.Containers {
		for _, env := range container.Env {
			if env.Name == "ADAM_SPEC" {
				// A Pod's variable writes "$$" for "$".
				spec, err := bodyadapter.ReadSpec(strings.ReplaceAll(env.Value, "$$", "$"))
				require.NoError(t, err)

				return spec
			}
		}
	}
	t.Fatal("the Pod's adapter has no spec")

	return nil
}

// startCore starts the core over a folder of its own, with no launcher, and returns a client of it.
func startCore(t *testing.T, core string) bodyv1.BodyServiceClient {
	t.Helper()
	dir, err := os.MkdirTemp("", "core") // A socket's path has no room for t.TempDir's.
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, os.RemoveAll(dir)) })
	run := exec.CommandContext(t.Context(), core, "--dir", dir)
	run.Stdout, run.Stderr = os.Stderr, os.Stderr
	require.NoError(t, run.Start())
	t.Cleanup(func() { _ = run.Wait() })
	conn, err := grpc.NewClient("unix://"+filepath.Join(dir, "body.sock"), grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })

	return bodyv1.NewBodyServiceClient(conn)
}

// turn has the adapter give the core one turn, which configures it first, and returns how it ended.
func turn(t *testing.T, body bodyv1.BodyServiceClient, spec *bodyv1.Spec) (agent.Outcome, string) {
	t.Helper()
	adapter := bodyadapter.New(bodyadapter.Config{
		Body: body, Spec: spec, StateFile: filepath.Join(t.TempDir(), "adapter.json"), ConnectWithin: time.Second,
	})
	session, err := adapter.Start(agent.SessionSpec{
		Bot:   agent.Bot{Name: "bot", GRN: "grn:garam:bot::acme:bot"},
		Model: agent.Model{Name: "model-1"},
		Home:  &agent.Home{Soul: "You are a careful bot.", Instructions: "Answer briefly."},
	})
	require.NoError(t, err)

	return session.Run(t.Context(), agent.TaskRequest{
		ID: "one", Conversation: "conversation-of-the-tester", Input: []agent.Input{{Text: "hello", From: "a person"}},
	}, func(agent.Event) {})
}
