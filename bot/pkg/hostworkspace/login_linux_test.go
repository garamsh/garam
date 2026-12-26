package hostworkspace

import (
	"os"
	"path/filepath"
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
// repository: its git configuration and hooks are not changed, and its files are.
func TestSandbox_TheWorkFoldersConfigurationIsReadOnly(t *testing.T) {
	requireSandbox(t)
	cfg := testConfig(t)
	p := newTestProvider(t, cfg)
	repo := filepath.Join(cfg.dir("work"), "data", workFolder)
	for _, dir := range []string{filepath.Join(repo, ".git", "hooks")} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(repo, ".git", "config"), []byte("[core]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	running(t, p, "work", v1alpha1.Spec{})
	work := v1alpha1.DataPath + "/" + workFolder
	if code, out := run(t, p, "work", "sh", "-c", "echo x > "+work+"/file"); code != 0 {
		t.Errorf("write a file of the repository: exit %d: %s", code, out)
	}
	for _, script := range []string{
		"echo x >> " + work + "/.git/config",
		"echo x > " + work + "/.git/hooks/pre-commit",
		"mv " + work + "/.git " + work + "/.old",
		"mv " + work + " " + work + ".old",
	} {
		if code, _ := run(t, p, "work", "sh", "-c", script); code == 0 {
			t.Errorf("%s: exit 0, want a refusal", script)
		}
	}
}
