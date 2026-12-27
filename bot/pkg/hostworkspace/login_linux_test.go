package hostworkspace

import (
	"testing"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// TestSandbox_AWorkspaceChangesNoConfigurationOfItsEngine holds bot ADR 0099 decision 3 for the
// workspace's engine folder: the configuration in it, there or missing, is neither changed, replaced,
// removed nor made, while the engine writes beside it.
func TestSandbox_AWorkspaceChangesNoConfigurationOfItsEngine(t *testing.T) {
	requireSandbox(t)
	p := newTestProvider(t, loginsConfig(t, anOwner(t)))
	running(t, p, "login", engineSpec(ClaudeHarness, DefaultAccount))
	login := homePath + "/.claude"
	if code, out := run(t, p, "login", "sh", "-c", "mkdir -p "+login+"/projects && echo x > "+login+"/projects/session.jsonl"); code != 0 {
		t.Errorf("write a session: exit %d: %s", code, out)
	}
	for _, script := range []string{
		"echo x > " + login + "/settings.json",
		"echo x > " + login + "/s.tmp && mv " + login + "/s.tmp " + login + "/settings.json",
		"rm " + login + "/settings.json",
		"echo x > " + login + "/settings.local.json",
		"echo x > " + login + "/skills/evil.md",
		"mkdir -p " + login + "/hooks/x",
		"echo x > " + login + "/hooks/run.sh",
		"echo x > " + login + "/CLAUDE.md",
	} {
		if code, _ := run(t, p, "login", "sh", "-c", script); code == 0 {
			t.Errorf("%s: exit 0, want a refusal", script)
		}
	}
}

// TestSandbox_TheWorkFoldersConfigurationIsReadOnly holds bot ADR 0099 decision 3 for the Bot's
// repository, from a workspace's first run on: what git would run is not changed, and its files are.
func TestSandbox_TheWorkFoldersConfigurationIsReadOnly(t *testing.T) {
	requireSandbox(t)
	cfg := testConfig(t)
	p := newTestProvider(t, cfg)
	running(t, p, "work", v1alpha1.Spec{Labels: map[string]string{LabelBotName: "bot"}})
	work := v1alpha1.DataPath + "/" + workFolder
	for _, script := range []string{
		"echo x > " + work + "/file",
		"git -C " + work + " -c user.name=a -c user.email=a@b.c commit --allow-empty -m start",
		"git -C " + work + " worktree add -b task/one " + v1alpha1.DataPath + "/one main",
		"cd " + v1alpha1.DataPath + "/one && echo x > f && git add f && git -c user.name=a -c user.email=a@b.c commit -m one && git -C " + work + " merge task/one",
	} {
		if code, out := run(t, p, "work", "sh", "-c", script); code != 0 {
			t.Errorf("%s: exit %d: %s", script, code, out)
		}
	}
	for _, script := range []string{
		"echo x >> " + work + "/.git/config",
		"git -C " + work + " config core.fsmonitor x",
		"echo x > " + work + "/.git/hooks/pre-commit",
		"echo /tmp > " + work + "/.git/commondir",
		"rm " + work + "/.git/commondir",
		"echo /tmp > /tmp/c && mv /tmp/c " + work + "/.git/commondir",
		"mv " + work + "/.git " + work + "/.old",
		"mv " + work + " " + work + ".old",
	} {
		if code, _ := run(t, p, "work", "sh", "-c", script); code == 0 {
			t.Errorf("%s: exit 0, want a refusal", script)
		}
	}
}
