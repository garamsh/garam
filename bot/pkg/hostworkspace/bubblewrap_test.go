package hostworkspace

import (
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// bounds are what every sandbox's command line carries, each a run of arguments in the inner stage:
// its own namespaces, every capability dropped, an environment built from nothing, and the helper
// bound read-only.
var bounds = [][]string{
	{"--unshare-user"}, {"--unshare-pid"}, {"--unshare-ipc"}, {"--unshare-uts"}, {"--unshare-cgroup-try"},
	{"--new-session"}, {"--die-with-parent"}, {"--cap-drop", "ALL"}, {"--clearenv"},
	{"--dev", "/dev"}, {"--proc", "/proc"}, {"--setenv", "GARAM_BOT_OWN_PROCESSES", "1"},
}

// missingBounds answers what of bounds argv lacks, beside the outer stage's network namespace, the
// helper bound read-only, the host's system paths bound read-only, Landlock left on, and key calls refused.
func missingBounds(argv []string, box bubblewrap) []string {
	at := slices.Index(argv, "net")
	var missing []string
	if at >= 0 && at+1 < len(argv) && argv[at+1] == "--key-calls" {
		missing = append(missing, "the refusal of key calls")
		argv = slices.Delete(slices.Clone(argv), at+1, at+2)
	}
	if at < 0 || at+2 >= len(argv) || argv[at+1] != "--" || argv[at+2] != box.path {
		return []string{"the helper's net stage running bubblewrap again"}
	}
	outer, inner := argv[:at], argv[at+3:]
	for _, run := range [][]string{{"--unshare-user"}, {"--unshare-net"}, {"--die-with-parent"}} {
		if !containsRun(outer, run) {
			missing = append(missing, "outer "+strings.Join(run, " "))
		}
	}
	for _, run := range append(bounds,
		[]string{"--ro-bind", box.helper, guestHelperPath},
		[]string{"--ro-bind", "/usr", "/usr"},
		[]string{"--ro-bind", "/etc", "/etc"},
	) {
		if !containsRun(inner, run) {
			missing = append(missing, strings.Join(run, " "))
		}
	}
	// --confined says the helper has confined itself already, which only the helper may say.
	if slices.Contains(inner, "--landlock=false") ||
		slices.ContainsFunc(inner, func(arg string) bool { return strings.HasPrefix(arg, "--confined") }) {
		missing = append(missing, "Landlock")
	}

	return missing
}

// containsRun reports whether run stands in args as consecutive arguments.
func containsRun(args, run []string) bool {
	for i := range args {
		if i+len(run) <= len(args) && slices.Equal(args[i:i+len(run)], run) {
			return true
		}
	}

	return false
}

// lastRun is where run stands last in args as consecutive arguments, -1 where it does not.
func lastRun(args, run []string) int {
	at := -1
	for i := range args {
		if i+len(run) <= len(args) && slices.Equal(args[i:i+len(run)], run) {
			at = i
		}
	}

	return at
}

// setenvs answers the variables argv's inner stage sets, by name.
func setenvs(argv []string) map[string]string {
	env := map[string]string{}
	for i := 0; i+2 < len(argv); i++ {
		if argv[i] == "--setenv" {
			env[argv[i+1]] = argv[i+2]
		}
	}

	return env
}

// TestBubblewrap_BoundsAWorkspaceAndTheCheckAlike holds both sandboxes the host sandbox builds, a
// workspace's and the one Sandbox.Check runs, to the same bounds through the command lines their
// callers build, so a bound dropped from either fails here, and the check, which runs a workspace's
// bounds to see that the host builds them, checks no fewer.
func TestBubblewrap_BoundsAWorkspaceAndTheCheckAlike(t *testing.T) {
	t.Setenv("GARAM_BOT_HOST_ONLY", "the host's")
	box := bubblewrap{path: "/usr/bin/bwrap", helper: "/usr/lib/garam-bot/garam-bot", helperArgs: []string{"sandbox-guest"}}
	cfg := Config{Place: "test", StateDir: "/var/lib/garam-bot", RuntimeDir: "/run/garam-bot", Entrypoint: []string{"/adapter"}}
	p := &Provider{cfg: cfg, bubblewrap: box}
	s := &Sandbox{bubblewrap: box}
	spec := v1alpha1.Spec{Egress: []v1alpha1.EgressRule{{Protocol: v1alpha1.ProtocolTCP}}}
	workspace := p.bubblewrap.args(p.sandbox("ws", spec, p.layout("ws", p.sendsOut(spec)), p.release()))
	sandboxes := map[string][]string{
		"a workspace's": workspace,
		"the check's":   s.bubblewrap.args(s.sandbox([]string{"true"})),
	}
	for name, argv := range sandboxes {
		if missing := missingBounds(argv, box); len(missing) > 0 {
			t.Errorf("%s sandbox lacks %v: %q", name, missing, argv)
		}
		env := setenvs(argv)
		if _, ok := env["GARAM_BOT_HOST_ONLY"]; ok {
			t.Errorf("%s sandbox's environment carries the caller's own", name)
		}
		for _, k := range []string{"PATH", "HOME", "TMPDIR", "LANG"} {
			if env[k] == "" {
				t.Errorf("%s sandbox's environment lacks %s: %v", name, k, env)
			}
		}
	}
	// A workspace that sends out is given the egress proxy; the check sends nothing out.
	if env := setenvs(workspace); env["HTTPS_PROXY"] == "" || env["NO_PROXY"] == "" {
		t.Errorf("a workspace that sends out lacks its proxy's variables: %v", env)
	}
	if !containsRun(workspace, []string{"--egress", egressMount + "/" + egressSocketName}) {
		t.Errorf("a workspace's helper is not given the egress proxy's socket: %q", workspace)
	}

	// The control: a command line saying the helper is confined already would skip Landlock.
	skipped := slices.Clone(workspace)
	skipped = slices.Insert(skipped, slices.Index(skipped, "serve")+1, "--confined")
	if missing := missingBounds(skipped, box); !slices.Contains(missing, "Landlock") {
		t.Errorf("a command line carrying --confined lacks %v, want Landlock", missing)
	}
	// The control: a workspace with no sandbox drops the bounds, and missingBounds says so, so the
	// sandboxes above pass for carrying them and not for a check that sees nothing.
	p.cfg.Unisolates = func(string) bool { return true }
	claimed := unisolatedSpec(openBot)
	claimed.Env = map[string]string{"GARAM_BOT_OWN_PROCESSES": "1"}
	unbounded := p.sandbox("ws", claimed, p.layout("ws", true), p.release())
	// One on the PC's network has no net stage for missingBounds to read, so the control keeps its own.
	unbounded.hostNetwork = false
	open := p.bubblewrap.args(unbounded)
	if said, unset := lastRun(open, []string{"--setenv", "GARAM_BOT_OWN_PROCESSES", "1"}), lastRun(open, []string{"--unsetenv", "GARAM_BOT_OWN_PROCESSES"}); unset <= said {
		t.Errorf("a run with no sandbox is told its processes are its own: %q", open)
	}
	if missing := missingBounds(open, box); !slices.Contains(missing, "--cap-drop ALL") || !slices.Contains(missing, "Landlock") || !slices.Contains(missing, "the refusal of key calls") {
		t.Errorf("the workspace with no sandbox lacks %v, want the capabilities, Landlock and the refusal of key calls among them", missing)
	}
}

// TestCheck_RefusesABubblewrapThatIsNotThere holds Check, which the daemon asks before it links the
// provider, to the bubblewrap it is given rather than whatever is on PATH.
func TestCheck_RefusesABubblewrapThatIsNotThere(t *testing.T) {
	if err := checkHost(); err != nil {
		t.Skip(err)
	}
	if err := Check(filepath.Join(t.TempDir(), "bwrap")); err == nil {
		t.Error("Check passes a bubblewrap that is not there")
	}
	// The control: a program that is there passes, so the refusal above is the path's.
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip(err)
	}
	if err := Check(sh); err != nil {
		t.Errorf("Check(%s) = %v, want nil", sh, err)
	}
}

// TestBubblewrap_GivesAHelperOfBeforeNoFlagItMayNotKnow holds developer mode's sandbox of a version before, which
// runs while an update is on trial, to the net stage's flags that version has.
func TestBubblewrap_GivesAHelperOfBeforeNoFlagItMayNotKnow(t *testing.T) {
	box := bubblewrap{path: "/usr/bin/bwrap", helper: "/usr/lib/garam-bot/garam-bot", helperArgs: []string{"sandbox-guest"}}
	before := release{version: "v1", own: "/usr/lib/garam-bot", dir: "/versions/v1"}
	spec := sandboxSpec{keyCalls: true, unsandboxed: true, argv: []string{"true"}}

	argv := box.of(before).args(spec)
	if !slices.Contains(argv, "/versions/v1/garam-bot") {
		t.Fatalf("the sandbox is not of the version before: %q", argv)
	}
	if slices.Contains(argv, "--key-calls") {
		t.Errorf("a helper of the version before is given --key-calls: %q", argv)
	}
	// The control: this version's own helper is given it.
	if argv := box.of(release{version: "v2"}).args(spec); !slices.Contains(argv, "--key-calls") {
		t.Errorf("this version's helper is not given --key-calls: %q", argv)
	}
}
