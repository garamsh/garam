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
	{"--dev", "/dev"}, {"--proc", "/proc"},
}

// missingBounds answers what of bounds argv lacks, beside the outer stage's network namespace, the
// helper bound read-only, the host's system paths bound read-only, and Landlock left on.
func missingBounds(argv []string, box bubblewrap) []string {
	at := slices.Index(argv, "net")
	if at < 0 || at+2 >= len(argv) || argv[at+1] != "--" || argv[at+2] != box.path {
		return []string{"the helper's net stage running bubblewrap again"}
	}
	outer, inner := argv[:at], argv[at+3:]
	var missing []string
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
	if slices.Contains(inner, "--landlock=false") {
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

// TestBubblewrap_BoundsAWorkspaceAndACommandAlike holds both sandboxes the host sandbox builds, a
// workspace's and a Command's, to the same bounds through the command lines their callers build, so a
// bound dropped from either fails here.
func TestBubblewrap_BoundsAWorkspaceAndACommandAlike(t *testing.T) {
	t.Setenv("GARAM_BOT_HOST_ONLY", "the host's")
	box := bubblewrap{path: "/usr/bin/bwrap", helper: "/usr/lib/garam-bot/garam-bot", helperArgs: []string{"sandbox-guest"}}
	cfg := Config{Place: "test", StateDir: "/var/lib/garam-bot", RuntimeDir: "/run/garam-bot", Entrypoint: []string{"/adapter"}}
	p := &Provider{cfg: cfg, bubblewrap: box}
	s := &Sandbox{cfg: SandboxConfig{RuntimeDir: "/run/garam-bot"}, bubblewrap: box}
	spec := v1alpha1.Spec{Egress: []v1alpha1.EgressRule{{Protocol: v1alpha1.ProtocolTCP}}}
	sandboxes := map[string][]string{
		"a workspace's": p.bubblewrap.args(p.sandbox("ws", spec, p.layout("ws", p.sendsOut(spec)))),
		"a Command's":   s.bubblewrap.args(s.sandbox(Command{Argv: []string{"claude"}, Hosts: []string{"claude.ai"}}, "/run/garam-bot/cmd-1")),
	}
	for name, argv := range sandboxes {
		if missing := missingBounds(argv, box); len(missing) > 0 {
			t.Errorf("%s sandbox lacks %v: %q", name, missing, argv)
		}
		env := setenvs(argv)
		if _, ok := env["GARAM_BOT_HOST_ONLY"]; ok {
			t.Errorf("%s sandbox's environment carries the caller's own", name)
		}
		for _, k := range []string{"PATH", "HOME", "TMPDIR", "LANG", "HTTPS_PROXY", "NO_PROXY"} {
			if env[k] == "" {
				t.Errorf("%s sandbox's environment lacks %s: %v", name, k, env)
			}
		}
		if !containsRun(argv, []string{"--egress", egressMount + "/" + egressSocketName}) {
			t.Errorf("%s sandbox's helper is not given the egress proxy's socket: %q", name, argv)
		}
	}

	// The control: developer mode's workspace drops the bounds, and missingBounds says so, so the
	// sandboxes above pass for carrying them and not for a check that sees nothing.
	p.cfg.Unsandboxed = true
	dev := p.bubblewrap.args(p.sandbox("ws", v1alpha1.Spec{}, p.layout("ws", true)))
	if missing := missingBounds(dev, box); !slices.Contains(missing, "--cap-drop ALL") || !slices.Contains(missing, "Landlock") {
		t.Errorf("developer mode's sandbox lacks %v, want the capabilities and Landlock among them", missing)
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
