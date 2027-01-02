package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/garamsh/adam/contract/kinds"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/internal/conversationfolder"
)

const (
	// inSystem marks the test run again in a user and mount namespace of its own, and builtIn the
	// folder of the programs built for it.
	inSystem = "GARAM_BOT_ADAPTER_IN_SYSTEM"
	builtIn  = "GARAM_BOT_ADAPTER_BUILT_IN"
	// podUser is the user of a body's adapter container.
	podUser = 65532

	interfaceToken = "interface-token"
)

// The program runs as its container runs it in a body's Pod: the command the provider gives it, the
// user 65532, a read-only root that has no /tmp, and beside it only the body's volume, 4 MiB of
// memory for the tokens and the gateway's socket. The body beside it has no box: Adam's core, computer and
// host with the fake brain.
func TestProgram_RunsATaskOnAReadOnlyRootWithoutTmp(t *testing.T) {
	found := map[string]string{}
	for _, variable := range []string{"ADAM_CONFORMANCE", "ADAM_CORE", "ADAM_HOST", "ADAM_SANDBOX"} {
		if found[variable] = os.Getenv(variable); found[variable] == "" {
			if os.Getenv("GARAM_BOT_REQUIRE_ADAM") != "" {
				t.Fatalf("GARAM_BOT_REQUIRE_ADAM is set and %s names no program", variable)
			}
			t.Skipf("%s names no program of Adam's", variable)
		}
	}
	if os.Getenv(inSystem) != "" {
		runTask(t, found, os.Getenv(builtIn))
		return
	}
	built := t.TempDir()
	build := exec.Command("go", "build", "-o", built+"/", ".", "../workspacefile")
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	out, err := build.CombinedOutput()
	require.NoError(t, err, string(out))

	child := exec.Command("/proc/self/exe", "-test.run=^"+t.Name()+"$", "-test.v")
	child.Env = append(os.Environ(), inSystem+"=1", builtIn+"="+built)
	child.SysProcAttr = &syscall.SysProcAttr{
		Cloneflags:  syscall.CLONE_NEWUSER | syscall.CLONE_NEWNS,
		UidMappings: []syscall.SysProcIDMap{{ContainerID: 0, HostID: os.Getuid(), Size: 1}},
		GidMappings: []syscall.SysProcIDMap{{ContainerID: 0, HostID: os.Getgid(), Size: 1}},
	}
	out, err = child.CombinedOutput()
	var exited *exec.ExitError
	if err != nil && !errors.As(err, &exited) {
		if os.Getenv("GARAM_BOT_REQUIRE_USERNS") != "" {
			t.Fatalf("GARAM_BOT_REQUIRE_USERNS is set but this host lets the test make no system: %v", err)
		}
		t.Skipf("this host lets the test make no system: %v", err)
	}
	require.NoError(t, err, string(out))
}

// inRoot is a command of the container: in root, as its user.
func inRoot(root, path string, args ...string) *exec.Cmd {
	cmd := exec.Command(path, args...)
	cmd.Dir = "/"
	cmd.Env = []string{}
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Chroot:      root,
		Cloneflags:  syscall.CLONE_NEWUSER,
		UidMappings: []syscall.SysProcIDMap{{ContainerID: podUser, HostID: 0, Size: 1}},
		GidMappings: []syscall.SysProcIDMap{{ContainerID: podUser, HostID: 0, Size: 1}},
	}

	return cmd
}

func runTask(t *testing.T, adam map[string]string, built string) {
	// A socket's path is at most 107 bytes.
	dir, err := os.MkdirTemp("", "ba-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	// The body's is at its place in the Pod, as it is there for a socket's path to be short enough.
	root, body, work, door := filepath.Join(dir, "r"), "/tmp/"+rand.Text()[:4], filepath.Join(dir, "w"), filepath.Join(dir, "g")
	t.Cleanup(func() { _ = os.RemoveAll(body) })
	for _, d := range []string{root, body, work, door} {
		require.NoError(t, os.Mkdir(d, 0o700))
	}

	// The container's root.
	require.NoError(t, syscall.Mount("", "/", "", syscall.MS_REC|syscall.MS_PRIVATE, ""))
	require.NoError(t, syscall.Mount("tmpfs", root, "tmpfs", 0, "mode=0755"))
	t.Cleanup(func() { assert.NoError(t, syscall.Unmount(root, syscall.MNT_DETACH)) })
	for _, d := range []string{"body", "run/garam-bot", "run/sandbox/gateway", ".garam-bot/bin"} {
		require.NoError(t, os.MkdirAll(filepath.Join(root, d), 0o755))
	}
	for from, to := range map[string]string{"body-adapter": "body-adapter", "workspacefile": ".garam-bot/bin/workspacefile"} {
		program, err := os.ReadFile(filepath.Join(built, from))
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(filepath.Join(root, to), program, 0o755))
	}
	require.NoError(t, syscall.Mount(body, filepath.Join(root, "body"), "", syscall.MS_BIND, ""))
	require.NoError(t, syscall.Mount("tmpfs", filepath.Join(root, "run/garam-bot"), "tmpfs", 0, "size=4m,mode=0700"))
	require.NoError(t, syscall.Mount(door, filepath.Join(root, "run/sandbox/gateway"), "", syscall.MS_BIND, ""))
	require.NoError(t, syscall.Mount("", root, "", syscall.MS_REMOUNT|syscall.MS_BIND|syscall.MS_RDONLY, ""))
	require.ErrorIs(t, os.WriteFile(filepath.Join(root, "probe"), nil, 0o600), syscall.EROFS)

	// The node API behind the gateway.
	var mu sync.Mutex
	var execs []string
	listener, err := net.Listen("unix", filepath.Join(door, "gateway.sock"))
	require.NoError(t, err)
	gateway := &httptest.Server{Listener: listener, Config: &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		execs = append(execs, r.RequestURI+" "+r.Header.Get("Authorization"))
		mu.Unlock()
		_, _ = io.WriteString(w, `{"exit":{"code":0}}`+"\n")
	})}}
	gateway.Start()
	t.Cleanup(gateway.Close)

	// The body starts on the folder that the adapter opens.
	var coreSaid bytes.Buffer
	started := make(chan *exec.Cmd, 1)
	following, unfollow := context.WithCancel(context.Background())
	go func() {
		defer close(started)
		for ; following.Err() == nil; time.Sleep(10 * time.Millisecond) {
			open, err := conversationfolder.Current(body)
			if err != nil || open == "" {
				continue
			}
			core := exec.Command(adam["ADAM_CONFORMANCE"], "body", "--core", adam["ADAM_CORE"], "--dir", filepath.Join(body, open))
			core.Stderr = &coreSaid
			core.WaitDelay = time.Second
			if err := core.Start(); err != nil {
				t.Errorf("start the body: %v", err)
				return
			}
			started <- core

			return
		}
	}()
	t.Cleanup(func() {
		unfollow()
		if core := <-started; core != nil {
			_ = core.Process.Kill()
			_ = core.Wait()
		}
		if t.Failed() {
			t.Logf("the body said: %s", &coreSaid)
		}
	})

	// The token of interface 2, written as the provider writes it.
	write := inRoot(root, "/.garam-bot/bin/workspacefile", "write", v1alpha1.TokenPath)
	write.Stdin = strings.NewReader(interfaceToken)
	out, err := write.CombinedOutput()
	require.NoError(t, err, string(out))

	adapter := inRoot(root, "/body-adapter", "--body=/body", "--gateway=/run/sandbox/gateway/gateway.sock")
	adapter.Env = []string{specVariable + "=" + placedSpec(t, adam, work), v1alpha1.SocketVariable + "=/run/garam-bot/agent.sock"}
	var said bytes.Buffer
	adapter.Stdout, adapter.Stderr = &said, &said
	require.NoError(t, adapter.Start())
	var once sync.Once
	stop := func() {
		once.Do(func() {
			_ = adapter.Process.Signal(syscall.SIGTERM)
			assert.NoError(t, adapter.Wait())
		})
	}
	t.Cleanup(func() {
		stop()
		if t.Failed() {
			t.Logf("body-adapter said: %s", &said)
		}
	})

	socket := filepath.Join(root, "run/garam-bot/agent.sock")
	client := &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", socket)
	}}}
	defer client.CloseIdleConnections()
	require.Eventually(t, func() bool {
		conn, err := net.Dial("unix", socket)
		if err == nil {
			_ = conn.Close()
		}
		return err == nil
	}, 10*time.Second, 10*time.Millisecond, "the adapter does not listen")
	call := func(method, path string, in, out any) int {
		raw, err := json.Marshal(in)
		require.NoError(t, err)
		request, err := http.NewRequestWithContext(t.Context(), method, "http://adapter"+v1alpha1.PathPrefix+path, bytes.NewReader(raw))
		require.NoError(t, err)
		request.Header.Set("Authorization", "Bearer "+interfaceToken)
		response, err := client.Do(request)
		require.NoError(t, err)
		defer func() { _ = response.Body.Close() }()
		answer, err := io.ReadAll(response.Body)
		require.NoError(t, err)
		if out != nil && len(answer) > 0 {
			require.NoError(t, json.Unmarshal(answer, out), string(answer))
		}
		return response.StatusCode
	}

	require.Equal(t, http.StatusCreated, call(http.MethodPut, "sessions/s", v1alpha1.SessionSpec{
		Bot:   v1alpha1.Bot{Name: "adam-bot", GRN: "grn:garam:bot::acme:adam-bot"},
		Model: v1alpha1.Model{BaseURL: "http://127.0.0.1:1", KeyFile: "/run/garam-bot/model-key", Name: "a-model"},
		Home:  &v1alpha1.Home{Soul: "You are a careful bot."},
	}, nil))
	require.Equal(t, http.StatusAccepted, call(http.MethodPost, "sessions/s/tasks", v1alpha1.TaskRequest{
		ID: "one", Conversation: "conversation-chat-1", Input: []v1alpha1.Input{{Text: "say hello", From: "a person", Origin: v1alpha1.OriginPerson}},
	}, nil))

	require.Eventually(t, func() bool {
		var session v1alpha1.Session
		call(http.MethodGet, "sessions/s", nil, &session)
		var page v1alpha1.EventPage
		call(http.MethodGet, "sessions/s/events?wait=1&after=0", nil, &page)
		for _, event := range page.Events {
			if event.Type == v1alpha1.EventTaskDone {
				require.Equal(t, v1alpha1.OutcomeCompleted, event.Outcome, event.Reason)
				return session.State == v1alpha1.SessionIdle
			}
		}
		return false
	}, 30*time.Second, 50*time.Millisecond)
	stop()

	mu.Lock()
	defer mu.Unlock()
	assert.Equal(t, []string{"http://node.example:443/v1/namespaces/computers/sandboxes/bot-1/exec Bearer {sandbox-route:node-api}"}, execs)
	assert.FileExists(t, filepath.Join(body, conversationfolder.Of("conversation-chat-1"), "adapter.json"))
}

// placedSpec is a spec in the form pkg/bodyworkspace writes, with the programs of a body with no box and
// no key of a model, which that body has none to give.
func placedSpec(t *testing.T, adam map[string]string, work string) string {
	t.Helper()
	kind := func(name string) string {
		data, ok := kinds.Package(name)
		require.True(t, ok, name)
		return fmt.Sprintf(`{"package": %q}`, base64.StdEncoding.EncodeToString(data))
	}

	return fmt.Sprintf(`{
  "name": "bot-1",
  "kinds": [%s, %s, %s],
  "host": {"to": "brain", "from": "answers", "trustedSources": ["person"]},
  "plugins": [
    {"name": "brain", "program": {"path": %q, "arguments": ["fake", "brain"]}, "remembers": true,
     "settings": {"models": [{"provider": "anthropic", "name": "a-model", "window_tokens": 1000, "max_answer_tokens": 100}]}},
    {"name": "computer", "program": {"path": %q},
     "commandBox": {"folders": [{"source": %q, "target": %q, "writable": true}]},
     "box": {"hosts": ["node.example:443"], "privateHosts": ["node.example:443"], "secrets": [
       {"name": "node-api", "hosts": ["node.example:443"], "placeholder": "{sandbox-route:node-api}"}]},
     "settings": {"url": "https://node.example", "namespace": "computers", "sandbox": "bot-1",
       "secret": "node-api", "folder": %q}},
    {"name": "answers", "program": {"path": %q}}
  ]
}`, kind("text.v1beta2"), kind("command.v1beta2"), kind("files.v1beta2"), adam["ADAM_CONFORMANCE"],
		adam["ADAM_SANDBOX"], work, work, work, adam["ADAM_HOST"])
}
