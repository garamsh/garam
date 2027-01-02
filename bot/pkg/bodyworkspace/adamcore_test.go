package bodyworkspace_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	bodyv1 "github.com/garamsh/adam/pkg/sdk/contract/adam/body/v1beta1"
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
	core := realCore(t)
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

// TestAdamsCoreTakesASayAndAForgetOfTheAdapter has the adapter configure Adam's real core and give it a
// turn, without the connections, which only a launcher would join: a core of another release of the
// contract takes neither.
func TestAdamsCoreTakesASayAndAForgetOfTheAdapter(t *testing.T) {
	core := realCore(t)
	c := newCluster(t, bodyworkspace.Route{
		Secret: "anthropic-key-1", EgressPolicy: "model-anthropic", Host: "api.anthropic.com:443",
	})
	c.body.Tools = nil
	_, _, err := c.Create(t.Context(), workspace, hostSpec)
	require.NoError(t, err)
	spec := adapterSpec(t, c)
	spec.Plugins = slices.DeleteFunc(spec.Plugins, func(p *bodyv1.Plugin) bool { return p.GetConnection() != nil })
	spec.Routes = slices.DeleteFunc(spec.Routes, func(r *bodyv1.Route) bool { return r.GetConnection() != "host" })
	body := startCore(t, core)
	adapter := bodyadapter.New(bodyadapter.Config{
		Body: body, Spec: spec, StateFile: filepath.Join(t.TempDir(), "adapter.json"),
	})
	session, err := adapter.Start(agent.SessionSpec{Model: agent.Model{Name: "model-1"}, Home: &agent.Home{}})
	require.NoError(t, err)
	running, stop := context.WithCancel(t.Context())
	ended := make(chan string, 1)
	go func() {
		_, reason := session.Run(running, agent.TaskRequest{
			ID: "one", Conversation: "conversation-of-the-tester", Input: []agent.Input{{Text: "hello"}},
		}, func(agent.Event) {})
		ended <- reason
	}()

	// No brain runs, so the turn goes on until it is stopped, once the core has the input.
	// A turn that ends by itself says why, as where the core is of another release of the contract.
	for deadline := time.After(20 * time.Second); ; {
		select {
		case reason := <-ended:
			t.Fatalf("the core did not take the turn: %s", reason)
		case <-deadline:
			t.Fatal("the core has heard nothing")
		case <-time.After(50 * time.Millisecond):
		}
		status, err := body.GetStatus(t.Context(), &bodyv1.GetStatusRequest{})
		// The first event may come before the input is on the record.
		if err == nil && status.GetStatus().GetLastEvent() > 0 && slices.Contains(heard(t, body), "hello") {
			break
		}
	}
	stop()
	select {
	case reason := <-ended:
		assert.Equal(t, "stopped by the caller", reason)
	case <-time.After(20 * time.Second):
		t.Fatal("the turn did not end")
	}
	assert.Equal(t, []string{"hello"}, heard(t, body))
	require.NoError(t, session.Forget(t.Context(), "conversation-of-the-tester"))
	assert.Empty(t, heard(t, body))
}

// heard are the texts the core's record holds as said to it.
func heard(t *testing.T, body bodyv1.BodyServiceClient) []string {
	t.Helper()
	status, err := body.GetStatus(t.Context(), &bodyv1.GetStatusRequest{})
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	stream, err := body.ReadEvents(ctx, &bodyv1.ReadEventsRequest{})
	require.NoError(t, err)
	var texts []string
	for last := status.GetStatus().GetLastEvent(); last > 0; {
		next, err := stream.Recv()
		require.NoError(t, err)
		if said := next.GetEvent().GetInput().GetInput().GetSaid(); said != nil {
			texts = append(texts, said.GetHeard().GetText())
		}
		if next.GetEvent().GetId() >= last {
			break
		}
	}

	return texts
}

// realCore is the program ADAM_CORE names.
func realCore(t *testing.T) string {
	t.Helper()
	core := os.Getenv("ADAM_CORE")
	if core == "" {
		if os.Getenv("GARAM_BOT_REQUIRE_ADAM") != "" {
			t.Fatal("GARAM_BOT_REQUIRE_ADAM is set and ADAM_CORE names no program")
		}
		t.Skip("ADAM_CORE names no adam-core program")
	}

	return core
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
