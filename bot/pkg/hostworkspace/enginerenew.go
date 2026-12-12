package hostworkspace

import (
	"context"
	"errors"
	"path/filepath"
	"time"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// renewEvery is how often the daemon renews the stores' logins: well inside renewMargin, so a login
// is renewed before any workspace holds a token that ends within the margin.
const renewEvery = 10 * time.Minute

// liveCopy is the login copy of a running workspace.
type liveCopy struct {
	login *EngineLogin
	data  string
}

// seedWorkspace renews the workspace's engine login where it ends soon, then makes the workspace's
// copy of it, and keeps the copy in view so a later renewal reaches it. A failed renewal is logged
// without a token and leaves the store as it was: the copy then holds what the store does, and the
// engine reports a login it cannot use.
func (p *Provider) seedWorkspace(ctx context.Context, name v1alpha1.Name, l *EngineLogin, data string) error {
	if _, err := renewStore(ctx, defaultRefresher, l); err != nil {
		p.logRenewal("the engine's login was not renewed before a workspace started", l.Harness, err, "workspace", name)
	}
	storeMu.Lock()
	defer storeMu.Unlock()
	if err := seedLogin(l, data, filepath.Join(".home", l.Path)); err != nil {
		return err
	}
	p.copies[name] = liveCopy{login: l, data: data}

	return nil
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
	changed, err := renewStore(ctx, defaultRefresher, l)
	if err != nil {
		p.logRenewal("the engine's login was not renewed", harness, err)
		return
	}
	if !changed {
		return
	}
	storeMu.Lock()
	defer storeMu.Unlock()
	for name, c := range p.copies {
		if c.login != l {
			continue
		}
		if err := seedLogin(l, c.data, filepath.Join(".home", l.Path)); err != nil {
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
