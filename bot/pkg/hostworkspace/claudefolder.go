package hostworkspace

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ClaudeHarness is the harness whose login is a Claude Code configuration folder the person signs
// in to with Claude Code's own login (bot ADR 0077). It is not in EnginePath, which names the logins
// the daemon copies into a workspace and renews: the daemon never reads, copies or renames a file
// of a Claude folder.
const ClaudeHarness = "claude-code"

// AccountPath is where a claude-code workspace sees the folder of the account the daemon chose for
// it, read-write, with CLAUDE_CONFIG_DIR pointing at it. It is the one Claude folder the workspace
// sees (bot ADR 0077 decision 3).
const AccountPath = "/claude-account"

// claudeFolders reports whether the place gives a claude-code workspace an account folder: the
// default account's folder, the folder of the further accounts, or both.
func (p *Provider) claudeFolders() bool {
	return p.cfg.LoginDir != "" || p.cfg.ClaudeAccounts != ""
}

// claudeAccountFolder is the host folder of the account id: LoginDir for DefaultAccount and a
// folder of ClaudeAccounts otherwise. It only resolves a path, and reads nothing in it. An id that
// is no base name, or that names no folder, is refused rather than bind another account's folder.
func (p *Provider) claudeAccountFolder(id string) (string, error) {
	if id == "" || id == DefaultAccount {
		if p.cfg.LoginDir == "" {
			return "", fmt.Errorf("the place keeps no default Claude account")
		}

		return p.cfg.LoginDir, nil
	}
	if p.cfg.ClaudeAccounts == "" || id != filepath.Base(id) || strings.Contains(id, ".") {
		return "", fmt.Errorf("the account %q is not one this place keeps", id)
	}
	dir := filepath.Join(p.cfg.ClaudeAccounts, id)
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
		return "", fmt.Errorf("the account %q has no folder in the place", id)
	}

	return dir, nil
}
