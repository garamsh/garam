package hostworkspace

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// renewEvery is how often the daemon renews the stores' logins: well inside renewMargin, so a login
// is renewed before any workspace holds a token that ends within the margin.
const renewEvery = 10 * time.Minute

// liveCopy is the login copy of a running workspace.
type liveCopy struct {
	// login is the account the copy is seeded from, and root the engine's own login it is one account of.
	login, root *EngineLogin
	// bot is the Bot the workspace belongs to, from its label.
	bot  string
	data string
}

// labelBotName is the label that names the Bot a workspace is of.
const labelBotName = "bot.garam.sh/bot-name"

// LabelAccount is the label of a workspace's spec that names the engine account the daemon chose for
// it: a folder of EngineLogin.Accounts, or DefaultAccount for the engine's own store (bot ADR 0070).
// A spec without it is seeded from the engine's own store.
const LabelAccount = "bot.garam.sh/engine-account"

// DefaultAccount is the account that is the engine's own store.
const DefaultAccount = "default"

// account is the login of the account id: the engine's own store for DefaultAccount, and a folder of
// Accounts otherwise. It refuses an id that is no base name or has no folder, rather than seed a
// workspace with another account's login.
func (l *EngineLogin) account(id string) (*EngineLogin, error) {
	if id == "" || id == DefaultAccount {
		return l, nil
	}
	if l.Accounts == "" || id != filepath.Base(id) || id == "." || id == ".." || strings.Contains(id, ".") {
		return nil, fmt.Errorf("the account %q is not one this engine keeps", id)
	}
	use := *l
	use.Store = filepath.Join(l.Accounts, id)
	if _, err := os.Lstat(use.Store); err != nil {
		return nil, fmt.Errorf("the account %q has no login in the store", id)
	}

	return &use, nil
}

// storeOf is the login the workspace is seeded from: the account its labels name.
func (l *EngineLogin) storeOf(labels map[string]string) (*EngineLogin, error) {
	return l.account(labels[LabelAccount])
}

// seedWorkspace renews the workspace's engine login where it ends soon, then makes the workspace's
// copy of it, and keeps the copy in view so a later renewal reaches it. A failed renewal is logged
// without a token and leaves the store as it was: the copy then holds what the store does, and the
// engine reports a login it cannot use.
func (p *Provider) seedWorkspace(ctx context.Context, name v1alpha1.Name, labels map[string]string, l *EngineLogin, data string) error {
	use, err := l.storeOf(labels)
	if err != nil {
		return err
	}
	if _, err := renewStore(ctx, defaultRefresher, use); err != nil {
		p.logRenewal("the engine's login was not renewed before a workspace started", l.Harness, err, "workspace", name)
	}
	storeMu.Lock()
	defer storeMu.Unlock()
	if err := seedLogin(use, data, filepath.Join(".home", use.Path)); err != nil {
		return err
	}
	p.copies[name] = liveCopy{login: use, root: l, bot: labels[labelBotName], data: data}

	return nil
}

// SwitchAccount seeds the running workspaces of the Bot bot, whichever workspace of it the provider
// holds, from the engine account id instead, so its next task runs on that account (bot ADR 0070).
// It answers how many workspaces it switched. A workspace that is not running is seeded at its next
// start from the label the daemon gives it. A Claude workspace keeps the folder it started with: a
// bind and an environment variable are fixed at start (bot ADR 0077 decision 4).
func (p *Provider) SwitchAccount(ctx context.Context, bot, id string) (int, error) {
	storeMu.Lock()
	var names []v1alpha1.Name
	for name, c := range p.copies {
		if c.bot == bot {
			names = append(names, name)
		}
	}
	storeMu.Unlock()
	switched := 0
	for _, name := range names {
		storeMu.Lock()
		c, ok := p.copies[name]
		storeMu.Unlock()
		if !ok {
			continue
		}
		use, err := c.root.account(id)
		if err != nil {
			return switched, err
		}
		if _, err := renewStore(ctx, defaultRefresher, use); err != nil {
			p.logRenewal("the engine's login was not renewed before a workspace switched account", use.Harness, err, "workspace", name)
		}
		storeMu.Lock()
		if _, ok := p.copies[name]; ok {
			if err := seedLogin(use, c.data, filepath.Join(".home", use.Path)); err != nil {
				storeMu.Unlock()
				return switched, err
			}
			c.login = use
			p.copies[name] = c
			switched++
		}
		storeMu.Unlock()
	}
	moved, err := p.switchClaude(ctx, bot, id)

	return switched + moved, err
}

// claudeSwitchGrace is how long a Claude workspace gets to end its work before its sandbox is killed
// when the daemon moves it to another account's folder.
const claudeSwitchGrace = 10 * time.Second

// switchClaude moves the Claude workspaces of the Bot bot, running or not, to the account id: it
// rewrites the account label of each one's record and stops one that runs, so its next start binds
// the folder of id. A folder is bound at start and the person's sign-in in it is Claude Code's, so
// the daemon neither copies nor reads anything in it (bot ADR 0077 decision 4). It answers how many
// workspaces it moved.
func (p *Provider) switchClaude(ctx context.Context, bot, id string) (int, error) {
	if !p.claudeFolders() {
		return 0, nil
	}
	if _, err := p.claudeAccountFolder(id); err != nil {
		return 0, err
	}
	p.mu.Lock()
	names, err := p.cfg.names()
	p.mu.Unlock()
	if err != nil {
		return 0, err
	}
	moved := 0
	for _, name := range names {
		changed, err := p.moveClaude(ctx, name, bot, id)
		if err != nil {
			return moved, err
		}
		if changed {
			moved++
		}
	}

	return moved, nil
}

// moveClaude rewrites the account label of one Claude workspace of the Bot bot to id and stops it
// when it runs. It answers whether the workspace was on another account.
func (p *Provider) moveClaude(ctx context.Context, name v1alpha1.Name, bot, id string) (bool, error) {
	p.mu.Lock()
	rec, err := p.cfg.load(name)
	if errors.Is(err, v1alpha1.ErrNotFound) {
		p.mu.Unlock()
		return false, nil
	}
	if err != nil {
		p.mu.Unlock()
		return false, err
	}
	have := rec.Spec.Labels[LabelAccount]
	if have == "" {
		have = DefaultAccount
	}
	if p.engine(rec.Spec) != nil || rec.Spec.Labels[labelBotName] != bot || have == id {
		p.mu.Unlock()
		return false, nil
	}
	labels := make(map[string]string, len(rec.Spec.Labels))
	for k, v := range rec.Spec.Labels {
		labels[k] = v
	}
	labels[LabelAccount] = id
	rec.Spec.Labels = labels
	err = p.cfg.save(name, rec)
	p.mu.Unlock()
	if err != nil {
		return false, err
	}
	if _, err := p.Stop(ctx, name, claudeSwitchGrace); err != nil {
		return false, err
	}

	return true, nil
}

// releaseWorkspace forgets the workspace's copy once its process has ended.
func (p *Provider) releaseWorkspace(name v1alpha1.Name) {
	storeMu.Lock()
	defer storeMu.Unlock()
	delete(p.copies, name)
}

// renewLoop renews the logins of the engines the provider copies, every renewEvery, until ctx
// ends, and closes done then. A renewal that changed a store is carried to the copies of the workspaces running on it, so
// a workspace that runs past its access token's end holds the renewed one.
func (p *Provider) renewLoop(ctx context.Context, done chan<- struct{}) {
	defer close(done)
	tick := time.NewTicker(renewEvery)
	defer tick.Stop()
	for {
		p.renewAll(ctx)
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (p *Provider) renewAll(ctx context.Context) {
	for harness, e := range p.cfg.Engines {
		if e.Login == nil {
			continue
		}
		p.renewHarness(ctx, harness, e.Login)
	}
}

func (p *Provider) renewHarness(ctx context.Context, harness string, l *EngineLogin) {
	stores := []*EngineLogin{l}
	if l.Accounts != "" {
		entries, err := os.ReadDir(l.Accounts)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			p.log.Warn("the engine's accounts could not be listed", "harness", harness, "error", err)
		}
		for _, e := range entries {
			if e.IsDir() && !strings.Contains(e.Name(), ".") {
				use := *l
				use.Store = filepath.Join(l.Accounts, e.Name())
				stores = append(stores, &use)
			}
		}
	}
	for _, use := range stores {
		changed, err := renewStore(ctx, defaultRefresher, use)
		if err != nil {
			p.logRenewal("the engine's login was not renewed", harness, err)
			continue
		}
		if !changed {
			continue
		}
		p.reseed(harness, use)
	}
}

// reseed writes the renewed login of a store over the copies of the workspaces running on it.
func (p *Provider) reseed(harness string, use *EngineLogin) {
	storeMu.Lock()
	defer storeMu.Unlock()
	for name, c := range p.copies {
		if c.login.Store != use.Store {
			continue
		}
		if err := seedLogin(use, c.data, filepath.Join(".home", use.Path)); err != nil {
			p.log.Warn("a workspace's engine login was not renewed", "workspace", name, "harness", harness, "error", err)
		}
	}
}

// logRenewal logs a failed renewal: at error level where the issuer may have retired the refresh
// token and the renewed login was not installed, so the owner must sign in again, else as a warning.
func (p *Provider) logRenewal(msg, harness string, err error, kv ...any) {
	args := append([]any{"harness", harness, "error", err}, kv...)
	if errors.Is(err, ErrRenewedNotKept) {
		p.log.Error(msg+"; the owner must sign in again if the next attempt fails too", args...)
		return
	}
	p.log.Warn(msg, args...)
}

// copiesLogin reports whether any engine of the provider has a login to copy and so to renew.
func (p *Provider) copiesLogin() bool {
	for _, e := range p.cfg.Engines {
		if e.Login != nil {
			return true
		}
	}

	return false
}
