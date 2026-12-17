package hostworkspace

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// TestSandbox_TheEngineRenewsItsLoginAndChangesNoConfiguration holds bot ADR 0099 decision 3 for
// the login folder: the engine changes its credential file in place and by a renamed temporary file,
// as an engine renewing its login does, and the configuration in the folder, there or missing, is
// neither changed, replaced, removed nor made. Nothing is left on the host once the workspace ends.
func TestSandbox_TheEngineRenewsItsLoginAndChangesNoConfiguration(t *testing.T) {
	requireSandbox(t)
	cfg := testConfig(t)
	cfg.LoginDir = filepath.Join(shortDir(t), ".claude")
	for _, dir := range []string{cfg.LoginDir, filepath.Join(cfg.LoginDir, "skills")} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for name, body := range map[string]string{".credentials.json": "old", "settings.json": "{}"} {
		if err := os.WriteFile(filepath.Join(cfg.LoginDir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	p := newTestProvider(t, cfg)
	running(t, p, "login", v1alpha1.Spec{})
	login := homePath + "/.claude"

	for _, script := range []string{
		"echo new > " + login + "/.credentials.json",
		"echo renewed > " + login + "/.credentials.json.tmp && mv " + login + "/.credentials.json.tmp " + login + "/.credentials.json",
		"mkdir -p " + login + "/projects && echo x > " + login + "/projects/session.jsonl",
	} {
		if code, out := run(t, p, "login", "sh", "-c", script); code != 0 {
			t.Errorf("%s: exit %d: %s", script, code, out)
		}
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
	if raw, err := os.ReadFile(filepath.Join(cfg.LoginDir, ".credentials.json")); err != nil || string(raw) != "renewed\n" {
		t.Errorf("the credential on the host is %q, %v: want the engine's renewal", raw, err)
	}
	if raw, err := os.ReadFile(filepath.Join(cfg.LoginDir, "settings.json")); err != nil || string(raw) != "{}" {
		t.Errorf("settings.json on the host is %q, %v", raw, err)
	}

	if err := p.Delete(t.Context(), "login"); err != nil {
		t.Fatal(err)
	}
	left := func() []string {
		var out []string
		for _, name := range []string{"settings.local.json", "hooks", "CLAUDE.md", "agents", "commands", "plugins"} {
			if _, err := os.Lstat(filepath.Join(cfg.LoginDir, name)); err == nil {
				out = append(out, name)
			}
		}
		return out
	}
	for deadline := time.Now().Add(10 * time.Second); len(left()) > 0 && time.Now().Before(deadline); {
		time.Sleep(50 * time.Millisecond)
	}
	if names := left(); len(names) > 0 {
		t.Errorf("left on the host: %v", names)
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
	} {
		if code, _ := run(t, p, "work", "sh", "-c", script); code == 0 {
			t.Errorf("%s: exit 0, want a refusal", script)
		}
	}
}

// TestSandbox_AnEngineSeesItsOwnLoginFolderAlone holds that a workspace of another engine sees that
// engine's login folder at its path below HOME, and no Claude folder of the place.
func TestSandbox_AnEngineSeesItsOwnLoginFolderAlone(t *testing.T) {
	requireSandbox(t)
	cfg := testConfig(t)
	home := shortDir(t)
	cfg.LoginDir = filepath.Join(home, ".claude")
	codex := filepath.Join(home, ".codex")
	for _, dir := range []string{cfg.LoginDir, codex} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	cfg.Engines = map[string]Engine{"codex": {Entrypoint: cfg.Entrypoint, LoginDir: codex}}
	p := newTestProvider(t, cfg)
	running(t, p, "codex", v1alpha1.Spec{Labels: map[string]string{HarnessLabel: "codex"}})
	if code, out := run(t, p, "codex", "sh", "-c", "echo x > "+homePath+"/.codex/auth.json"); code != 0 {
		t.Errorf("write the login: exit %d: %s", code, out)
	}
	if code, _ := run(t, p, "codex", "sh", "-c", "echo x > "+homePath+"/.codex/config.toml"); code == 0 {
		t.Error("the workspace made config.toml")
	}
	for _, path := range []string{homePath + "/.claude/settings.json", cfg.LoginDir, home} {
		if code, _ := run(t, p, "codex", "test", "-e", path); code == 0 {
			t.Errorf("the codex workspace sees %s", path)
		}
	}
}
