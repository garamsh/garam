package hostworkspace

import (
	"bytes"
	"context"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// newTestSandbox is a Sandbox whose helper is the test binary, as garam-bot is in a place.
func newTestSandbox(t *testing.T) *Sandbox {
	t.Helper()
	requireSandbox(t)
	helper, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewSandbox(SandboxConfig{RuntimeDir: t.TempDir(), Helper: helper, HelperArgs: []string{"sandbox-guest"}})
	if err != nil {
		t.Fatal(err)
	}

	return s
}

// runCommand runs c in s and answers its exit code and what it printed.
func runCommand(t *testing.T, s *Sandbox, c Command) (int, string) {
	t.Helper()
	var out bytes.Buffer
	c.Stdout, c.Stderr = &out, &out
	proc, err := s.Start(c)
	if err != nil {
		t.Fatalf("Start %q: %v", c.Argv, err)
	}
	code, err := proc.Wait()
	if err != nil {
		t.Fatalf("Wait %q: %v", c.Argv, err)
	}

	return code, out.String()
}

// TestSandbox_ACommandWritesOnlyUnderTmpAndItsWritableBinds holds that a command sees its binds and
// nothing else of the host's own folders, and writes under /tmp and a writable bind alone: the same
// write that a read-only bind and the system paths refuse goes through to the writable one.
func TestSandbox_ACommandWritesOnlyUnderTmpAndItsWritableBinds(t *testing.T) {
	s := newTestSandbox(t)
	readOnly, writable, hidden := t.TempDir(), t.TempDir(), t.TempDir()
	for _, dir := range []string{readOnly, hidden} {
		if err := os.WriteFile(filepath.Join(dir, "f"), []byte("seen\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	binds := []Bind{{Source: readOnly, Target: "/ro"}, {Source: writable, Target: "/rw", Writable: true}}

	if code, out := runCommand(t, s, Command{Argv: []string{"cat", "/ro/f"}, Binds: binds}); code != 0 || out != "seen\n" {
		t.Errorf("read a read-only bind: exit %d: %q", code, out)
	}
	for _, path := range []string{"/rw/w", "/tmp/w"} {
		if code, out := runCommand(t, s, Command{Argv: []string{"sh", "-c", "echo x > " + path}, Binds: binds}); code != 0 {
			t.Errorf("write %s: exit %d: %s", path, code, out)
		}
	}
	if got, err := os.ReadFile(filepath.Join(writable, "w")); err != nil || string(got) != "x\n" {
		t.Errorf("the writable bind holds %q, %v; want the command's write", got, err)
	}
	for _, path := range []string{"/ro/w", "/etc/w", "/w"} {
		if code, _ := runCommand(t, s, Command{Argv: []string{"sh", "-c", "echo x > " + path}, Binds: binds}); code == 0 {
			t.Errorf("write %s: exit 0, want a refusal", path)
		}
	}
	if code, out := runCommand(t, s, Command{Argv: []string{"cat", filepath.Join(hidden, "f")}, Binds: binds}); code == 0 {
		t.Errorf("read a host folder that is not bound: exit 0: %q", out)
	}
}

// TestSandbox_ACommandGetsItsEnvironmentLinksAndStreams holds that a command's environment is built
// from nothing, its links are made, and its standard streams are the caller's.
func TestSandbox_ACommandGetsItsEnvironmentLinksAndStreams(t *testing.T) {
	s := newTestSandbox(t)
	t.Setenv("GARAM_TEST_LEAK", "leaked")
	var out bytes.Buffer
	proc, err := s.Start(Command{
		Argv:   []string{"sh", "-c", `echo "$HOME $GREETING ${GARAM_TEST_LEAK:-none} $(readlink /.links/env)"; cat; exit 7`},
		Env:    map[string]string{"GREETING": "hello"},
		Links:  map[string]string{"/.links/env": "/usr/bin/env"},
		Stdin:  strings.NewReader("from stdin\n"),
		Stdout: &out,
	})
	if err != nil {
		t.Fatal(err)
	}
	code, err := proc.Wait()
	if err != nil {
		t.Fatal(err)
	}
	if code != 7 {
		t.Errorf("exit %d, want the command's 7", code)
	}
	if want := "/tmp hello none /usr/bin/env\nfrom stdin\n"; out.String() != want {
		t.Errorf("the command printed %q, want %q", out.String(), want)
	}
}

// TestSandbox_ACommandReachesTheProxyOnlyWithHosts holds that a command with hosts reaches the
// egress proxy, which refuses a name it does not list (exit 3), and that one with none has no proxy
// to reach (exit 1).
func TestSandbox_ACommandReachesTheProxyOnlyWithHosts(t *testing.T) {
	s := newTestSandbox(t)
	connect := []string{guestHelperPath, "egress-connect", "elsewhere.example:443"}
	if code, out := runCommand(t, s, Command{Argv: connect, Hosts: []string{"*.anthropic.com"}}); code != exitRefused {
		t.Errorf("with hosts, a name it does not list: exit %d, want %d (the proxy's refusal): %s", code, exitRefused, out)
	}
	if code, out := runCommand(t, s, Command{Argv: connect}); code != exitFailed {
		t.Errorf("with no hosts: exit %d, want %d (no proxy): %s", code, exitFailed, out)
	}
}

// TestSandbox_AKilledCommandEnds holds that Kill ends a command that would not end by itself.
func TestSandbox_AKilledCommandEnds(t *testing.T) {
	s := newTestSandbox(t)
	proc, err := s.Start(Command{Argv: []string{"sleep", "600"}})
	if err != nil {
		t.Fatal(err)
	}
	ended := make(chan int, 1)
	go func() {
		code, _ := proc.Wait()
		ended <- code
	}()
	proc.Kill()
	select {
	case code := <-ended:
		if code == 0 {
			t.Error("a killed command answered exit 0")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the command did not end within 10s of its kill")
	}
}

// TestSandbox_CheckPassesWhereBubblewrapBuildsASandbox holds that Check answers nothing on a host
// that builds a Command's sandbox, the helper's Landlock stage included.
func TestSandbox_CheckPassesWhereBubblewrapBuildsASandbox(t *testing.T) {
	if err := newTestSandbox(t).Check(); err != nil {
		t.Fatalf("Check on a host that builds the sandbox: %v", err)
	}
}

// TestSandbox_CheckAnswersTheLineThatStoppedTheSandbox holds that Check builds a sandbox with a new
// proc in both stages, as a workspace's, and answers the line bubblewrap printed where the kernel
// refused it, as under a unit whose mounts cover part of /proc; the control is a bubblewrap that
// builds it.
func TestSandbox_CheckAnswersTheLineThatStoppedTheSandbox(t *testing.T) {
	const refused = "bwrap: Can't mount proc on /newroot/proc: Operation not permitted"
	dir := t.TempDir()
	argsFile := filepath.Join(dir, "args")
	fake := func(name, body string) *Sandbox {
		path := filepath.Join(dir, name)
		script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > " + argsFile + "\n" + body + "\n"
		if err := os.WriteFile(path, []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
		return &Sandbox{
			cfg:        SandboxConfig{RuntimeDir: dir},
			bubblewrap: bubblewrap{path: path, helper: "/helper", helperArgs: []string{"sandbox-guest"}},
			log:        slog.Default(),
		}
	}

	if err := fake("bwrap-builds", "exit 0").Check(); err != nil {
		t.Fatalf("the control: Check where bubblewrap builds the sandbox: %v", err)
	}

	err := fake("bwrap-refused", "echo 'bwrap: a line before the last' >&2\necho \""+refused+"\" >&2\nexit 1").Check()
	if err == nil || !strings.HasSuffix(err.Error(), refused) {
		t.Fatalf("Check where the kernel refuses a new proc answered %v, want it to end with %q", err, refused)
	}
	args, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatal(err)
	}
	stages := strings.Split(string(args), "\nnet\n")
	if len(stages) != 2 {
		t.Fatalf("bubblewrap was not given an outer and an inner stage: %q", args)
	}
	for i, want := range [][]string{
		{"--unshare-user", "--unshare-net", "--proc\n/proc"},
		{"--unshare-user", "--unshare-pid", "--unshare-ipc", "--unshare-uts", "--hostname", "--proc\n/proc", "run"},
	} {
		for _, flag := range want {
			if !strings.Contains("\n"+stages[i], "\n"+flag+"\n") {
				t.Errorf("stage %d of the checked sandbox lacks %q: %q", i, flag, stages[i])
			}
		}
	}
}

// TestEgressProxy_RefusesANameItsHostsDoNotList holds that the proxy refuses a name outside its
// hosts before it resolves or connects, while a name they list, with the same rules, is connected.
func TestEgressProxy_RefusesANameItsHostsDoNotList(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			conn.Close()
		}
	}()
	_, port, _ := net.SplitHostPort(listener.Addr().String())
	// any lets every address through, so the name alone decides.
	rules := egressRules{hosts: []string{"localhost"}, any: true}
	e := &egressProxy{rules: rules}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, err := e.dial(ctx, "tcp", net.JoinHostPort("localhost", port))
	if err != nil {
		t.Fatalf("a listed name: %v", err)
	}
	conn.Close()
	if _, err := e.dial(ctx, "tcp", net.JoinHostPort("127.0.0.1", port)); !errorsIs(err, errRefused) {
		t.Errorf("an address, which is no listed name: %v, want a refusal", err)
	}
}
