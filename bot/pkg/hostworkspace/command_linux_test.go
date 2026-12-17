package hostworkspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// newTestSandbox is a Sandbox whose helper is the test binary, as garam-bot is in a place.
func newTestSandbox(t *testing.T) *Sandbox {
	t.Helper()
	requireSandbox(t)
	helper, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewSandbox(SandboxConfig{Helper: helper, HelperArgs: []string{"sandbox-guest"}})
	if err != nil {
		t.Fatal(err)
	}

	return s
}

// TestSandbox_CheckPassesWhereBubblewrapBuildsASandbox holds that Check answers nothing on a host
// that builds the sandbox, the helper's Landlock stage included.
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
	dir := shortDir(t)
	argsFile := filepath.Join(dir, "args")
	fake := func(name, body string) *Sandbox {
		path := filepath.Join(dir, name)
		script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > " + argsFile + "\n" + body + "\n"
		if err := os.WriteFile(path, []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
		return &Sandbox{bubblewrap: bubblewrap{path: path, helper: "/helper", helperArgs: []string{"sandbox-guest"}}}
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
