package containerworkspace

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/client"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

const (
	// TokenPath is where a claude-code workspace of a place that keeps Claude accounts sees its own
	// token folder, read-only: one file, the token of the account the daemon chose for it (bot ADR
	// 0076). It is a folder of the workspace's and not LoginPath, which binds the whole login folder.
	TokenPath = "/claude-token"
	// LabelAccount is the label of a workspace's spec that names the engine account the daemon chose
	// for it. It is the key hostworkspace.LabelAccount names (bot ADR 0070).
	LabelAccount = labelPrefix + "engine-account"
	// labelBotName is the label that names the Bot a workspace is of.
	labelBotName = labelPrefix + "bot-name"
	// defaultAccount is the account that is the place's login folder's own token.
	defaultAccount = "default"
	// maxTokenBytes bounds the token file read from an account's folder.
	maxTokenBytes = 1 << 20
	// stagedSuffix ends the name a token is written under before it is renamed into place.
	stagedSuffix = ".new"
)

// claudeAccounts reports whether the place keeps Claude accounts: a login folder and a folder of
// accounts, so each claude-code workspace has a token folder of its own.
func (p *Provider) claudeAccounts() bool {
	return p.cfg.LoginDir != "" && p.cfg.ClaudeAccounts != ""
}

// tokenFolder is the host folder bound at TokenPath for the workspace. The place's name keeps the
// folders of two places that share TokenDir apart.
func (p *Provider) tokenFolder(name v1alpha1.Name) string {
	return filepath.Join(p.cfg.TokenDir, p.cfg.Place, string(name))
}

// accountFolder is the folder that holds the token of the account id: the place's login folder for
// the default account, and a folder of ClaudeAccounts otherwise. It refuses an id that is no base
// name or that names no folder, rather than seed a workspace with another account's token.
func (p *Provider) accountFolder(id string) (string, error) {
	if id == "" || id == defaultAccount {
		return p.cfg.LoginDir, nil
	}
	if id != filepath.Base(id) || strings.Contains(id, ".") {
		return "", fmt.Errorf("%w: the account %q is not one this place keeps", v1alpha1.ErrInvalid, id)
	}
	dir := filepath.Join(p.cfg.ClaudeAccounts, id)
	if _, err := os.Lstat(dir); err != nil {
		return "", fmt.Errorf("%w: the account %q has no token in the place", v1alpha1.ErrInvalid, id)
	}

	return dir, nil
}

// readToken reads the token of the account id from its folder without following a link, as a
// regular file of bounded size.
func (p *Provider) readToken(id string) ([]byte, error) {
	dir, err := p.accountFolder(id)
	if err != nil {
		return nil, err
	}
	fd, err := syscall.Open(filepath.Join(dir, LoginTokenFile), syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("open the Claude token of the account: %w", err)
	}
	f := os.NewFile(uintptr(fd), LoginTokenFile)
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("the Claude token of the account is not a regular file")
	}
	raw, err := io.ReadAll(io.LimitReader(f, maxTokenBytes+1))
	if err != nil || len(raw) > maxTokenBytes {
		return nil, errors.New("the Claude token of the account cannot be read or is too large")
	}

	return raw, nil
}

// errWorkspaceGone is a token folder whose workspace no longer exists: Delete removed it. It is the
// one reason a switch skips a workspace; a token that cannot be read is an error the caller sees.
var errWorkspaceGone = errors.New("the workspace is gone")

// ensureTokenParents makes TokenDir and the place's folder under it, each a folder of the daemon's
// account and mode 0700, and refuses one that is a link, is another account's or cannot be tightened:
// every path to a token passes them, and they are what keeps another host account from it.
func (p *Provider) ensureTokenParents() error {
	for _, dir := range []string{p.cfg.TokenDir, filepath.Join(p.cfg.TokenDir, p.cfg.Place)} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return errors.New("the Claude token folder could not be made")
		}
		info, err := os.Lstat(dir)
		if err != nil || !info.IsDir() {
			return fmt.Errorf("the Claude token folder %s is not a folder", dir)
		}
		if st, ok := info.Sys().(*syscall.Stat_t); !ok || int(st.Uid) != os.Getuid() {
			return fmt.Errorf("the Claude token folder %s is not the daemon's account's", dir)
		}
		if err := os.Chmod(dir, 0o700); err != nil {
			return fmt.Errorf("the Claude token folder %s could not be made private", dir)
		}
	}

	return nil
}

// placeToken makes the workspace's token folder hold the token of the account id and nothing else.
// The token goes to a file beside the final name that is renamed over it, so a workspace reading
// the bound folder sees the old token or the new, never part of one. The folder is mode 0755 and
// the file 0644: the image's uid is not the daemon's, and the folder's parent, TokenDir, is the
// daemon's account's alone (bot ADR 0076 decision 2). create makes the folder where it is not
// there, which a switch does not: a workspace deleted under it stays deleted.
func (p *Provider) placeToken(name v1alpha1.Name, id string, create bool) error {
	token, err := p.readToken(id)
	if err != nil {
		return err
	}
	dir := p.tokenFolder(name)
	if create {
		if err := p.ensureTokenParents(); err != nil {
			return err
		}
		if err := os.Mkdir(dir, 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
			return errors.New("the Claude token folder could not be made")
		}
	}
	info, err := os.Lstat(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return errWorkspaceGone
	case err != nil:
		return err
	}
	if !info.IsDir() {
		return errors.New("the workspace's token folder is not a folder")
	}
	if err := os.Chmod(dir, 0o755); err != nil {
		return errors.New("the Claude token folder could not be opened to the workspace")
	}
	staged := filepath.Join(dir, LoginTokenFile+stagedSuffix)
	// A staged file a failed switch left is not written into: it is removed first and on any failure.
	_ = os.Remove(staged)
	if err := os.WriteFile(staged, token, 0o600); err != nil {
		_ = os.Remove(staged)
		return errors.New("the Claude token could not be written to the workspace")
	}
	if err := os.Chmod(staged, 0o644); err != nil {
		_ = os.Remove(staged)
		return errors.New("the Claude token could not be opened to the workspace")
	}
	if err := os.Rename(staged, filepath.Join(dir, LoginTokenFile)); err != nil {
		_ = os.Remove(staged)
		return errors.New("the Claude token could not be placed in the workspace")
	}

	return nil
}

// tokenMount binds the workspace's token folder read-only: only the daemon writes it.
func (p *Provider) tokenMount(name v1alpha1.Name) mount.Mount {
	return mount.Mount{Type: mount.TypeBind, Source: p.tokenFolder(name), Target: TokenPath, ReadOnly: true}
}

// dropToken removes the workspace's token folder with the token in it.
func (p *Provider) dropToken(name v1alpha1.Name) error {
	if !p.claudeAccounts() {
		return nil
	}
	if err := os.RemoveAll(p.tokenFolder(name)); err != nil {
		return fmt.Errorf("remove the Claude token folder of %s: %w", name, err)
	}

	return nil
}

// SwitchAccount places the token of the account id in the token folder of each workspace of the Bot
// bot, so its next task runs on that account (bot ADR 0070, ADR 0076 decision 4). It answers how
// many running workspaces it changed. A stopped workspace's folder is changed too, so its next
// start holds the account chosen last. The labels of the engine's containers are the record of
// which workspaces there are.
func (p *Provider) SwitchAccount(ctx context.Context, bot, id string) (int, error) {
	if !p.claudeAccounts() {
		return 0, nil
	}
	listed, err := p.engine.ContainerList(ctx, client.ContainerListOptions{All: true, Filters: make(client.Filters).
		Add("label", labelPlace+"="+p.cfg.Place).
		Add("label", labelBotName+"="+bot)})
	if err != nil {
		return 0, fmt.Errorf("list containers: %w", err)
	}
	switched := 0
	for _, item := range listed.Items {
		// The engine's filter is not trusted with what becomes a path: only a container this place
		// made for this Bot with a token folder, under a valid workspace name, is changed.
		if item.Labels[labelPlace] != p.cfg.Place || item.Labels[labelBotName] != bot || item.Labels[labelToken] != "true" {
			continue
		}
		name, err := v1alpha1.ParseName(item.Labels[labelWorkspace])
		if err != nil {
			continue
		}
		if err := p.placeToken(name, id, false); err != nil {
			if errors.Is(err, errWorkspaceGone) {
				// The workspace was deleted under the switch; there is no folder to change.
				continue
			}

			return switched, err
		}
		if item.State == "running" {
			switched++
		}
	}

	return switched, nil
}
