package hostworkspace

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// TokenPath is where a claude-code workspace of a place that keeps Claude accounts sees its own token
// folder, read-only: one file, the token of the account the daemon chose for it (bot ADR 0073). It is
// a folder of the workspace's and not LoginPath, which binds the place's whole login folder.
const TokenPath = "/claude-token"

// claudeTokenFile is the token's file, in the place's login folder, in each account's folder and in a
// workspace's token folder.
const claudeTokenFile = "oauth-token"

// errWorkspaceGone is a token folder whose workspace folder no longer exists: Delete removed it.
var errWorkspaceGone = errors.New("the workspace is gone")

// claudeCopy is the token folder of a running claude-code workspace.
type claudeCopy struct {
	// bot is the Bot the workspace belongs to, from its label.
	bot string
	// dir is the workspace's token folder on the host.
	dir string
}

// claudeAccounts reports whether the place keeps Claude accounts: a login folder and a folder of
// accounts, so each claude-code workspace has a token folder of its own.
func (p *Provider) claudeAccounts() bool {
	return p.cfg.LoginDir != "" && p.cfg.ClaudeAccounts != ""
}

// claudeTokenDir is the host folder bound at TokenPath for the workspace. It is outside the
// workspace's data folder, so nothing the workspace runs writes it.
func (p *Provider) claudeTokenDir(name v1alpha1.Name) string {
	return filepath.Join(p.cfg.dir(name), "token")
}

// claudeAccountFolder is the folder that holds the token of the account id: the place's login folder
// for DefaultAccount, and a folder of ClaudeAccounts otherwise. It refuses an id that is no base name
// or that names no folder, rather than seed a workspace with another account's token.
func (p *Provider) claudeAccountFolder(id string) (string, error) {
	if id == "" || id == DefaultAccount {
		return p.cfg.LoginDir, nil
	}
	if id != filepath.Base(id) || strings.Contains(id, ".") {
		return "", fmt.Errorf("the account %q is not one this place keeps", id)
	}
	dir := filepath.Join(p.cfg.ClaudeAccounts, id)
	if _, err := os.Lstat(dir); err != nil {
		return "", fmt.Errorf("the account %q has no token in the place", id)
	}

	return dir, nil
}

// placeClaudeToken makes the token folder dir hold the token of the account id and nothing else. The
// token is read as a login file is (no link followed, a regular file of bounded size) and written to a
// file beside the final name that is renamed over it, so a workspace reading it sees the old token or
// the new, never part of one. The caller holds storeMu.
func (p *Provider) placeClaudeToken(dir, id string) error {
	from, err := p.claudeAccountFolder(id)
	if err != nil {
		return err
	}
	files, err := loginFiles(from, []string{claudeTokenFile})
	if err != nil {
		return fmt.Errorf("the Claude token of the account: %w", err)
	}
	if err := ensureTokenFolder(dir); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return errWorkspaceGone
		}
		return err
	}
	staged := filepath.Join(dir, claudeTokenFile+".new")
	if err := os.WriteFile(staged, files[claudeTokenFile], 0o600); err != nil {
		return errors.New("the Claude token could not be written to the workspace")
	}
	if err := os.Rename(staged, filepath.Join(dir, claudeTokenFile)); err != nil {
		_ = os.Remove(staged)
		return errors.New("the Claude token could not be placed in the workspace")
	}

	return nil
}

// ensureTokenFolder makes dir a folder of mode 0700 that is no link. It makes one level only, so a
// workspace folder that Delete removed is not made again by a switch that raced it, and it tightens
// a folder already there rather than assume its mode.
func ensureTokenFolder(dir string) error {
	if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("the workspace's token folder is not a folder")
	}

	return os.Chmod(dir, 0o700)
}

// seedClaudeToken gives the workspace its token folder from the account its labels name and keeps
// the folder in view so SwitchAccount reaches it.
func (p *Provider) seedClaudeToken(name v1alpha1.Name, labels map[string]string) error {
	dir := p.claudeTokenDir(name)
	storeMu.Lock()
	defer storeMu.Unlock()
	if err := p.placeClaudeToken(dir, labels[LabelAccount]); err != nil {
		return err
	}
	p.tokens[name] = claudeCopy{bot: labels[labelBotName], dir: dir}

	return nil
}

// switchClaudeTokens places the token of the account id in the token folders of the running
// workspaces of the Bot, and answers how many it changed.
func (p *Provider) switchClaudeTokens(bot, id string) (int, error) {
	storeMu.Lock()
	defer storeMu.Unlock()
	switched := 0
	for _, c := range p.tokens {
		if c.bot != bot {
			continue
		}
		if err := p.placeClaudeToken(c.dir, id); err != nil {
			if errors.Is(err, errWorkspaceGone) {
				// The workspace was deleted under the switch; there is no folder to change.
				continue
			}
			return switched, err
		}
		switched++
	}

	return switched, nil
}

// dropClaudeToken forgets the workspace's token folder and removes the token from it, once its
// process has ended or the workspace is deleted. storeMu is held.
func (p *Provider) dropClaudeToken(name v1alpha1.Name) {
	c, ok := p.tokens[name]
	if !ok {
		return
	}
	delete(p.tokens, name)
	_ = os.Remove(filepath.Join(c.dir, claudeTokenFile))
	_ = os.Remove(filepath.Join(c.dir, claudeTokenFile+".new"))
}
