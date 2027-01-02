package bodyworkspace_test

import (
	"context"
	"crypto/rand"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	bodyv1 "github.com/garamsh/adam/sdk/go/contract/adam/body/v1beta1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/internal/bodyadapter"
	"github.com/garamsh/garam/bot/internal/conversationfolder"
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
			folder := startBody(t, core, spec)

			outcome, reason := turn(t, folder, spec)

			assert.Equal(t, agent.OutcomeFailed, outcome)
			assert.Equal(t, "the body's connection to the computer was not there within 1s, so the turn was "+
				"not given to the model", reason)
			status, err := openCore(t, folder).GetStatus(t.Context(), &bodyv1.GetStatusRequest{})
			require.NoError(t, err)
			assert.Equal(t, uint64(1), status.GetStatus().GetRevision())
		})
	}
}

// TestAdamsCoreTakesASayAndAForgetOfTheAdapter has the adapter configure Adam's real core, give it a
// turn and have it forget the conversation, with the brain alone: no part joins.
func TestAdamsCoreTakesASayAndAForgetOfTheAdapter(t *testing.T) {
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
	folder := startBody(t, core, spec)
	adapter, err := bodyadapter.New(bodyadapter.Config{Folder: folder, Connect: connect, Computer: noComputer{}, Spec: spec})
	require.NoError(t, err)
	session, err := adapter.Start(agent.SessionSpec{Model: agent.Model{Name: "model-1"}, Home: &agent.Home{}})
	require.NoError(t, err)
	running, stop := context.WithCancel(t.Context())
	ended := make(chan string, 1)
	go func() {
		_, reason := session.Run(running, agent.TaskRequest{
			ID: "one", Conversation: "conversation-of-the-tester", Input: []agent.Input{{Text: "hello", Origin: agent.OriginPerson}},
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
		if open, err := conversationfolder.Current(folder); err != nil || open == "" {
			continue
		}
		body := openCore(t, folder)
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
	assert.Equal(t, []string{"hello"}, heard(t, openCore(t, folder)))
	open, err := conversationfolder.Current(folder)
	require.NoError(t, err)
	require.NoError(t, session.Forget(t.Context(), "conversation-of-the-tester"))
	assert.NoDirExists(t, filepath.Join(folder, open))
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

// startBody makes a body's folder and runs the launcher of a Pod and the core on the conversation that is
// open in it, one conversation at a time. The launcher has the folder of a container for each plugin of
// spec, and no wrapper comes to one.
func startBody(t *testing.T, core string, spec *bodyv1.Spec) string {
	t.Helper()
	launcher := adamProgramOf(t, "ADAM_LAUNCHER")
	// A socket's path has no room for t.TempDir's.
	folder := "/tmp/" + rand.Text()[:4]
	require.NoError(t, os.Mkdir(folder, 0o700))
	t.Cleanup(func() { assert.NoError(t, os.RemoveAll(folder)) })
	wrappers := folder + "w"
	require.NoError(t, os.Mkdir(wrappers, 0o700))
	t.Cleanup(func() { assert.NoError(t, os.RemoveAll(wrappers)) })
	for _, plugin := range spec.GetPlugins() {
		require.NoError(t, os.Mkdir(filepath.Join(wrappers, plugin.GetName()), 0o700))
	}
	ctx, stop := context.WithCancel(context.Background())
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		for ; ctx.Err() == nil; time.Sleep(10 * time.Millisecond) {
			open, err := conversationfolder.Current(folder)
			if err != nil || open == "" {
				continue
			}
			runBody(t, launcher, core, filepath.Join(folder, open), wrappers, func() bool {
				now, err := conversationfolder.Current(folder)

				return ctx.Err() == nil && err == nil && now == open
			})
		}
	}()
	t.Cleanup(func() {
		stop()
		<-ended
	})

	return folder
}

// runBody runs the launcher and the core on folder for as long as it is open.
func runBody(t *testing.T, launcher, core, folder, wrappers string, open func() bool) {
	start := func(program string, args ...string) (end func(), ok bool) {
		run := exec.Command(program, args...)
		run.Stdout, run.Stderr = os.Stderr, os.Stderr
		if err := run.Start(); err != nil {
			t.Errorf("start %s: %v", program, err)

			return nil, false
		}

		return func() {
			_ = run.Process.Signal(syscall.SIGTERM)
			_ = run.Wait()
		}, true
	}
	endLauncher, ok := start(launcher, "--dir", folder, "--wrappers", wrappers)
	if !ok {
		return
	}
	defer endLauncher()
	for ; open(); time.Sleep(10 * time.Millisecond) {
		if _, err := os.Stat(filepath.Join(folder, "launcher.sock")); err == nil {
			break
		}
	}
	endCore, ok := start(core, "--dir", folder)
	if !ok {
		return
	}
	defer endCore()
	for open() {
		time.Sleep(10 * time.Millisecond)
	}
}

// openCore is a client of the core of the conversation that is open in folder.
func openCore(t *testing.T, folder string) bodyv1.BodyServiceClient {
	t.Helper()
	open, err := conversationfolder.Current(folder)
	require.NoError(t, err)
	require.NotEmpty(t, open)
	body, end, err := connect(filepath.Join(folder, open, "body.sock"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = end() })

	return body
}

func connect(socket string) (bodyv1.BodyServiceClient, func() error, error) {
	conn, err := grpc.NewClient("unix://"+socket, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, nil, err
	}

	return bodyv1.NewBodyServiceClient(conn), conn.Close, nil
}

// noComputer has no process to end.
type noComputer struct{}

func (noComputer) EndProcesses(context.Context) error { return nil }

// turn has the adapter give the core one turn, which configures it first, and returns how it ended.
func turn(t *testing.T, folder string, spec *bodyv1.Spec) (agent.Outcome, string) {
	t.Helper()
	adapter, err := bodyadapter.New(bodyadapter.Config{
		Folder: folder, Connect: connect, Computer: noComputer{}, Spec: spec, ConnectWithin: time.Second,
	})
	require.NoError(t, err)
	session, err := adapter.Start(agent.SessionSpec{
		Bot:   agent.Bot{Name: "bot", GRN: "grn:garam:bot::acme:bot"},
		Model: agent.Model{Name: "model-1"},
		Home:  &agent.Home{Soul: "You are a careful bot.", Instructions: "Answer briefly."},
	})
	require.NoError(t, err)

	return session.Run(t.Context(), agent.TaskRequest{
		ID: "one", Conversation: "conversation-of-the-tester", Input: []agent.Input{{Text: "hello", From: "a person", Origin: agent.OriginPerson}},
	}, func(agent.Event) {})
}
