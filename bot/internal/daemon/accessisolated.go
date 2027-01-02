package daemon

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net"
	"slices"
	"strings"
	"time"

	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// The prefixes of a workspace's name. A Bot that declares no permissions.egress has the isolated
// one where the daemon links a second provider, so its workspace is made where no network is on.
const (
	namePrefix         = "gb-"
	isolatedNamePrefix = "gi-"
)

// routed is the provider of a place whose network is on and the one beside it whose network is off,
// as one provider: a workspace is where its name's prefix says. The engine cannot take a network
// off one workspace of a provider that turned it on (interface 3's NET-1 names the place's setting
// alone), so each Bot's workspace is made by the provider that gives it what the Bot declared.
type routed struct{ public, isolated workspace.Provider }

func (r routed) of(name workspace.Name) workspace.Provider {
	if strings.HasPrefix(string(name), isolatedNamePrefix) {
		return r.isolated
	}
	return r.public
}

// Capabilities are the provider's of the place's network, which a Bot that declares egress reaches.
func (r routed) Capabilities(ctx context.Context) (workspace.Capabilities, error) {
	caps, err := r.public.Capabilities(ctx)
	if err != nil || !caps.BoundedRead {
		return caps, err
	}
	// A bounded read is offered where both providers offer it, since a name's prefix picks one.
	isolated, err := r.isolated.Capabilities(ctx)
	caps.BoundedRead = err == nil && isolated.BoundedRead
	return caps, err
}

// ReadFileBounded is the bounded read of the provider the name's prefix picks, ErrUnsupported where
// it has none.
func (r routed) ReadFileBounded(ctx context.Context, name workspace.Name, path string, limit int64) ([]byte, error) {
	reader, ok := r.of(name).(workspace.BoundedReader)
	if !ok {
		return nil, fmt.Errorf("%w: a bounded read", workspace.ErrUnsupported)
	}
	return reader.ReadFileBounded(ctx, name, path, limit)
}

func (r routed) Create(ctx context.Context, name workspace.Name, spec workspace.Spec) (workspace.Workspace, bool, error) {
	return r.of(name).Create(ctx, name, spec)
}

func (r routed) Get(ctx context.Context, name workspace.Name) (workspace.Workspace, error) {
	return r.of(name).Get(ctx, name)
}

func (r routed) List(ctx context.Context) ([]workspace.Workspace, error) {
	public, err := r.public.List(ctx)
	if err != nil {
		return nil, err
	}
	isolated, err := r.isolated.List(ctx)
	if err != nil {
		return nil, err
	}
	return append(public, isolated...), nil
}

func (r routed) Start(ctx context.Context, name workspace.Name) (workspace.Workspace, error) {
	return r.of(name).Start(ctx, name)
}

func (r routed) Stop(ctx context.Context, name workspace.Name, grace time.Duration) (workspace.Workspace, error) {
	return r.of(name).Stop(ctx, name, grace)
}

func (r routed) Delete(ctx context.Context, name workspace.Name) error {
	return r.of(name).Delete(ctx, name)
}

func (r routed) Exec(ctx context.Context, name workspace.Name, req workspace.ExecRequest) (workspace.ExecResult, error) {
	return r.of(name).Exec(ctx, name, req)
}

func (r routed) ReadFile(ctx context.Context, name workspace.Name, path string) ([]byte, error) {
	return r.of(name).ReadFile(ctx, name, path)
}

func (r routed) WriteFile(ctx context.Context, name workspace.Name, path string, content []byte) error {
	return r.of(name).WriteFile(ctx, name, path, content)
}

func (r routed) Dial(ctx context.Context, name workspace.Name, port uint16) (net.Conn, error) {
	return r.of(name).Dial(ctx, name, port)
}

func (r routed) Snapshot(ctx context.Context, name workspace.Name, of workspace.Name) (workspace.Snapshot, bool, error) {
	return r.of(name).Snapshot(ctx, name, of)
}

func (r routed) GetSnapshot(ctx context.Context, name workspace.Name) (workspace.Snapshot, error) {
	return r.of(name).GetSnapshot(ctx, name)
}

func (r routed) DeleteSnapshot(ctx context.Context, name workspace.Name) error {
	return r.of(name).DeleteSnapshot(ctx, name)
}

// otherRoute is the name the same workspace has at the other provider.
func otherRoute(name workspace.Name) workspace.Name {
	if rest, isolated := strings.CutPrefix(string(name), isolatedNamePrefix); isolated {
		return workspace.Name(namePrefix + rest)
	}
	return workspace.Name(isolatedNamePrefix + strings.TrimPrefix(string(name), namePrefix))
}

// folderTaker is a provider that moves a workspace's folder from another provider of its place to
// itself, deleting nothing (hostworkspace.Provider.Take).
type folderTaker interface {
	Take(ctx context.Context, from workspace.Provider, was, name workspace.Name) (bool, error)
}

// takeOtherRoute gives t's workspace the folder the Bot had under the other provider's name, which it has
// after its egress declaration changed, or after a daemon that linked one provider alone. It deletes
// nothing (ADR-0451 decision 24). Where the folder cannot be moved the Bot is refused, with why, rather
// than started on an empty one. It asks once per Bot and name while the daemon runs.
func (s *accessServer) takeOtherRoute(ctx context.Context, c caller, t target) error {
	r, ok := t.provider.Provider.(routed)
	if !ok {
		return nil
	}
	bot := c.bot.UID + "/" + c.attachment
	if settled, ok := s.settled.Load(bot); ok && settled == t.name {
		return nil
	}
	other := otherRoute(t.name)
	if _, err := r.of(other).Get(ctx, other); errors.Is(err, workspace.ErrNotFound) {
		// A move a daemon did not live to finish left those that share the
		// folder naming the old one: Take of a folder that is gone tells them
		// the new name.
		if taker, ok := r.of(t.name).(folderTaker); ok {
			if _, err := taker.Take(ctx, r.of(other), other, t.name); err != nil {
				return providerError(err)
			}
		}
		s.settled.Store(bot, t.name)
		return nil
	} else if err != nil {
		return providerError(err)
	}
	taker, ok := r.of(t.name).(folderTaker)
	if !ok {
		return unsupported(fmt.Sprintf("the bot's work folder %s cannot be moved to where it now runs, and is kept as it is", other))
	}
	// Those that share the folder are stopped before it moves, and name it by its new name after.
	if err := haltSharers(ctx, r.of(other), other); err != nil {
		return unsupported(fmt.Sprintf("the bot's work folder %s is shared by a run that could not be seen to stop: %v", other, err))
	}
	kept, err := taker.Take(ctx, r.of(other), other, t.name)
	if err != nil {
		return unsupported(fmt.Sprintf("the bot's work folder %s cannot be moved to where it now runs, and is kept as it is: %v", other, err))
	}
	s.settled.Store(bot, t.name)
	t.provider.forget(other)
	c.place.RemoveWorkspace(string(other))
	if kept {
		s.log.Warn("the bot has two work folders; it has the one it worked in last, and the other is kept", "bot", c.name, "workspace", t.name, "kept", other)
	}
	return nil
}

// dropAtOtherProviders deletes the workspace a Bot had at another provider before its class named
// t's, so that none is left running, or holding the data of a Bot that no longer reaches it. Its data
// does not follow the Bot. A provider that does not answer is logged and left: it holds back no Bot
// whose class names another provider, and the next acquire asks it again.
func (s *accessServer) dropAtOtherProviders(ctx context.Context, c caller, t target) {
	for _, name := range slices.Sorted(maps.Keys(s.providers)) {
		p := s.providers[name]
		if p == t.provider {
			continue
		}
		for _, held := range []workspace.Name{t.name, otherRoute(t.name)} {
			call, cancel := context.WithTimeout(ctx, s.providerTimeout)
			err := p.Provider.Delete(call, held)
			cancel()
			switch {
			case err == nil:
				p.forget(held)
				c.place.RemoveWorkspace(string(held))
			case !errors.Is(err, workspace.ErrNotFound):
				s.log.Warn("a workspace the bot had at another provider is not deleted", "provider", name, "workspace", held, "error", err)
			}
		}
	}
}
