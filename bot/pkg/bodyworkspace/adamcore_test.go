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

	bodyv1 "github.com/garamsh/adam/sdk/go/contract/adam/body/v1beta1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/internal/bodyadapter"
	"github.com/garamsh/garam/bot/pkg/bodyworkspace"
)

// TestAdamsCoreTakesTheSpecOfABodysPod gives Adam's real core, which ADAM_CORE names, what the adapter
// makes of the spec in the Pod's environment. It runs beside Adam's launcher, which ADAM_LAUNCHER names,
// as in a Pod that has no container for a part, so no part joins: the core takes the spec, and the turn is
// not given to it without the computer.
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
			spec := adapterSpec(t, c)
			body := startCore(t, core, spec)

			outcome, reason := turn(t, body, spec)

			assert.Equal(t, agent.OutcomeFailed, outcome)
			assert.Equal(t, "the body's connection to the computer was not there within 1s, so the turn was "+
				"not given to the model", reason)
			status, err := body.GetStatus(t.Context(), &bodyv1.GetStatusRequest{})
			require.NoError(t, err)
			assert.Equal(t, uint64(1), status.GetStatus().GetRevision())
		})
	}
}

// TestAdamsCoreTakesASayOfTheAdapterAndNoForget has the adapter configure Adam's real core and give it a
// turn, with the brain alone: no part joins. The core of this contract does not forget
// yet, and the adapter says so.
func TestAdamsCoreTakesASayOfTheAdapterAndNoForget(t *testing.T) {
	core := realCore(t)
	c := newCluster(t, bodyworkspace.Route{
		Secret: "anthropic-key-1", EgressPolicy: "model-anthropic", Host: "api.anthropic.com:443",
	})
	c.body.Tools = nil
	_, _, err := c.Create(t.Context(), workspace, hostSpec)
	require.NoError(t, err)
	spec := adapterSpec(t, c)
	spec.Plugins = slices.DeleteFunc(spec.Plugins, func(p *bodyv1.Plugin) bool { return !p.GetRemembers() })
	// The adapter would wait for the part for the host, which joins by a wrapper alone.
	spec.Host.From = ""
	body := startCore(t, core, spec)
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
		if err == nil && status.GetStatus().GetRevision() > 0 && slices.Contains(heard(t, body), "hello") {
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
	assert.ErrorContains(t, session.Forget(t.Context(), "conversation-of-the-tester"), "does not serve Forget")
}

// TestAdamsCoreRefusesTheVolumeOfAnOldBody starts the core on a volume that holds a body of the v0.1
// contract, which is not carried over: the core says why it does not start, and leaves what is there.
func TestAdamsCoreRefusesTheVolumeOfAnOldBody(t *testing.T) {
	core := realCore(t)
	folder := t.TempDir()
	old := filepath.Join(folder, "core", "journal.db")
	require.NoError(t, os.Mkdir(filepath.Dir(old), 0o700))
	require.NoError(t, os.WriteFile(old, []byte("of the old body"), 0o600))
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	said, err := exec.CommandContext(ctx, core, folder).CombinedOutput()

	var ended *exec.ExitError
	require.ErrorAs(t, err, &ended)
	assert.Contains(t, string(said), "holds the body of an earlier version of adam")
	content, err := os.ReadFile(old)
	require.NoError(t, err)
	assert.Equal(t, "of the old body", string(content))
	assert.NoFileExists(t, filepath.Join(folder, "core.db"))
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

	return adamProgramOf(t, "ADAM_CORE")
}

// adamProgramOf is the program of Adam that the variable names.
func adamProgramOf(t *testing.T, variable string) string {
	t.Helper()
	program := os.Getenv(variable)
	if program == "" {
		if os.Getenv("GARAM_BOT_REQUIRE_ADAM") != "" {
			t.Fatalf("GARAM_BOT_REQUIRE_ADAM is set and %s names no program", variable)
		}
		t.Skipf("%s names no program", variable)
	}

	return program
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

// startCore starts the launcher of a Pod and the core over a new folder, and returns a client of the
// core. The launcher has the folder of a container for each plugin of spec, and no wrapper comes
// to one.
func startCore(t *testing.T, core string, spec *bodyv1.Spec) bodyv1.BodyServiceClient {
	t.Helper()
	launcher := adamProgramOf(t, "ADAM_LAUNCHER")
	// A socket's path has no room for t.TempDir's.
	folder, err := os.MkdirTemp("", "core")
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, os.RemoveAll(folder)) })
	wrappers := filepath.Join(folder, "wrappers")
	require.NoError(t, os.Mkdir(wrappers, 0o700))
	for _, plugin := range spec.GetPlugins() {
		require.NoError(t, os.Mkdir(filepath.Join(wrappers, plugin.GetName()), 0o700))
	}
	start := func(program string, args ...string) {
		run := exec.CommandContext(t.Context(), program, args...)
		run.Stdout, run.Stderr = os.Stderr, os.Stderr
		require.NoError(t, run.Start())
		t.Cleanup(func() { _ = run.Wait() })
	}
	start(launcher, "--dir", folder, "--wrappers", wrappers)
	require.Eventually(t, func() bool {
		_, err := os.Stat(filepath.Join(folder, "launcher.sock"))

		return err == nil
	}, 10*time.Second, 10*time.Millisecond, "the launcher does not listen")
	start(core, folder)
	conn, err := grpc.NewClient("unix://"+filepath.Join(folder, "body.sock"), grpc.WithTransportCredentials(insecure.NewCredentials()))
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
