package hostworkspace

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// parentArgs prints the arguments of the command's parent, the helper, one a line.
var parentArgs = []string{"sh", "-c", `tr '\0' '\n' </proc/$PPID/cmdline`}

// restartedAs reports whether cmdline, one argument a line, is the helper's stage started again once
// confined: the flag saying so stands once, right after the stage's name.
func restartedAs(cmdline, stage string) bool {
	args := strings.Split(cmdline, "\n")
	at := slices.Index(args, stage)

	return at >= 0 && at+1 < len(args) && args[at+1] == "--confined" &&
		!slices.Contains(args[at+2:], "--confined")
}

// TestSandbox_TheHelperStartsItselfAgainOnceConfined holds, on every kernel, that both stages of the
// helper that start a command are the ones started again after confining themselves, so that all of
// the helper's threads are in one Landlock domain.
func TestSandbox_TheHelperStartsItselfAgainOnceConfined(t *testing.T) {
	t.Run("serve", func(t *testing.T) {
		requireSandbox(t)
		p := newTestProvider(t, testConfig(t))
		running(t, p, "one", v1alpha1.Spec{})
		if code, out := run(t, p, "one", parentArgs...); code != 0 || !restartedAs(out, "serve") {
			t.Errorf("exit %d, the helper's arguments are not of a stage started again: %q", code, out)
		}
	})
	t.Run("run", func(t *testing.T) {
		s := newTestSandbox(t)
		ctx, cancel := context.WithTimeout(t.Context(), checkTimeout)
		defer cancel()
		var out, stderr bytes.Buffer
		code, err := s.bubblewrap.once(ctx, s.sandbox(parentArgs), streams{out: &out, err: &stderr})
		if err != nil || code != 0 || !restartedAs(out.String(), "run") {
			t.Errorf("exit %d, %v, the helper's arguments are not of a stage started again: %q; %s", code, err, out.String(), stderr.String())
		}
	})
}

// TestSandbox_AStopTellsARunningCommandToEnd holds that a command still running when its workspace
// stops is sent SIGTERM and has the grace to act on it.
func TestSandbox_AStopTellsARunningCommandToEnd(t *testing.T) {
	requireSandbox(t)
	p := newTestProvider(t, testConfig(t))
	running(t, p, "one", v1alpha1.Spec{})
	data := filepath.Join(p.cfg.dir("one"), "data")

	script := "trap 'sleep 1; echo told > " + v1alpha1.DataPath + "/told; exit 0' TERM\n" +
		"echo > " + v1alpha1.DataPath + "/ready\n" +
		"while :; do sleep 0.1; done"
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		// The stop ends the command, so what Exec answers is not what this test holds.
		_, _ = p.Exec(t.Context(), "one", v1alpha1.ExecRequest{Command: []string{"sh", "-c", script}, Timeout: 30 * time.Second})
	}()
	deadline := time.Now().Add(30 * time.Second)
	for {
		if _, err := os.Stat(filepath.Join(data, "ready")); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the command did not start")
		}
		time.Sleep(20 * time.Millisecond)
	}

	if _, err := p.Stop(t.Context(), "one", 10*time.Second); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	<-ended
	if _, err := os.Stat(filepath.Join(data, "told")); err != nil {
		t.Errorf("the command was not told to end: %v", err)
	}
}
