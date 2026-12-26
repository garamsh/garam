package daemon

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"maps"
	"strings"
	"time"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/internal/botsession"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// replacer is a provider whose workspaces outlive the daemon with their Bots' tasks, so that one is replaced
// only once its task has ended (hostworkspace.Provider is one, garam ADR-0395).
type replacer interface {
	Replaces(ctx context.Context, name workspace.Name, spec workspace.Spec) (bool, error)
	Work(ctx context.Context, name workspace.Name) botsession.Work
	Version(name workspace.Name) string
	Narrow(ctx context.Context, name workspace.Name, rules []workspace.EgressRule) error
	TaskEnd(name workspace.Name) ([]agent.Event, error)
	DropTaskEnd(name workspace.Name) error
}

// keepTaskEnd keeps with the Bot's messages the end of a task that a workspace of before kept as it ended by
// itself, so that the Bot's host reads it and the task does not run again.
func (s *accessServer) keepTaskEnd(c caller, t target) error {
	provider, ok := replacerOf(t.provider.Provider, t.name)
	if !ok {
		return nil
	}
	events, err := provider.TaskEnd(t.name)
	if err != nil {
		// It runs again.
		s.log.Error("the end of a bot's task cannot be read", "bot", c.name, "workspace", t.name, "error", err)
	} else if len(events) == 0 {
		return nil
	} else if err := c.place.KeepTaskEnd(c.name, events); err != nil {
		return err
	}

	return provider.DropTaskEnd(t.name)
}

// replacerOf is the provider of the workspace name where it is a replacer.
func replacerOf(provider workspace.Provider, name workspace.Name) (replacer, bool) {
	if both, ok := provider.(routed); ok {
		provider = both.of(name)
	}
	r, ok := provider.(replacer)

	return r, ok
}

const (
	// movePoll is how often a workspace that is to be made anew is looked at.
	movePoll = time.Second
	// unreadWait is how long the end of a task may stay unread by the Bot's host before the workspace is
	// made anew all the same: longer than a host takes to come back.
	unreadWait = 2 * time.Minute
)

// move is a workspace that is to be made anew once its Bot's task has ended.
type move struct {
	bot, uid string
	place    Service
	provider *WorkspaceProvider
	// release lets the Bot's messages begin again.
	release func()
	// idle is since when its adapter runs nothing while the end of a task is unread, zero while it works.
	idle time.Time
	// begun are the messages whose task's end was unread at idle. No other begins meanwhile.
	begun []string
}

// keepWorking answers the workspace the Bot holds where it is to go on though it is not what the Bot now
// declares, whose spec is spec or, where refused, cannot be told yet: its Bot has a task in hand, whose
// workspace would end with it. It is made anew once the task has ended (moveIdle), and meanwhile no other
// begins and it reaches no host the Bot no longer declares. It answers nil where the workspace is to be
// replaced now, or need not be. One that must not go on, and that spec cannot replace yet, is stopped.
func (s *accessServer) keepWorking(ctx context.Context, c caller, t target, spec workspace.Spec, refused error) (*workspace.Workspace, error) {
	provider, ok := replacerOf(t.provider.Provider, t.name)
	if !ok {
		return nil, nil
	}
	held, err := t.provider.Provider.Get(ctx, t.name)
	if err != nil || held.Status.Phase != workspace.PhaseRunning {
		// Create answers for it.
		s.moved(t.name)
		return nil, nil
	}
	// The host of before may have ended with its task in hand, which runs on until the host says so again.
	works := provider.Work(ctx, t.name) == botsession.Working
	if refused == nil {
		replaces, err := provider.Replaces(ctx, t.name, spec)
		if err != nil {
			return nil, providerError(err)
		}
		if !replaces {
			c.place.WorkspaceGoesOn(c.name, held.Spec.Labels[hostworkspace.LabelAccount], works)
			s.moved(t.name)
			return nil, nil
		}
	}
	if mayGoOn(held.Spec, spec) && inHand(ctx, provider, c.place, t.name, c.name) {
		err := narrowed(ctx, provider, t.name, held.Spec, spec)
		if err == nil {
			c.place.WorkspaceGoesOn(c.name, held.Spec.Labels[hostworkspace.LabelAccount], works)
			s.moveLater(&move{bot: c.name, uid: c.bot.UID, place: c.place, provider: t.provider}, t.name, refused)
			return &held, nil
		}
		s.log.Error("a workspace cannot be kept from the hosts its bot no longer declares; it ends", "bot", c.name, "workspace", t.name, "error", err)
	} else if refused != nil && mayGoOn(held.Spec, spec) {
		return nil, nil
	}
	s.moved(t.name)
	if refused != nil {
		if _, err := t.provider.Provider.Stop(ctx, t.name, 0); err != nil {
			return nil, providerError(err)
		}
	}

	return nil, nil
}

// mayGoOn reports whether a workspace of held may run on for a while where spec is declared now: it is of the
// same engine, and is confined where the Bot is.
func mayGoOn(held, spec workspace.Spec) bool {
	return held.Labels[labelHarness] == spec.Labels[labelHarness] &&
		(spec.Labels[hostworkspace.LabelConfined] == "" || held.Labels[hostworkspace.LabelConfined] != "")
}

// inHand reports whether the workspace has work of its Bot: its adapter runs a task, or holds the end of one
// that no host has read.
func inHand(ctx context.Context, provider replacer, place Service, name workspace.Name, bot string) bool {
	switch provider.Work(ctx, name) {
	case botsession.None:
		return false
	case botsession.Idle:
		return place.TaskInHand(bot, place.TasksBegun(bot))
	default:
		return true
	}
}

// hostLabelPrefix begins the labels of a workspace's spec that name the hosts its Bot declares, whose addresses
// the spec's egress holds: they tell a host that is declared no more from one that has other addresses by now.
const hostLabelPrefix = "bot.garam.sh/egress-host-"

// hostLabel is the label of host, which may be longer than a label is.
func hostLabel(host string) string {
	sum := sha256.Sum256([]byte(host))

	return hostLabelPrefix + hex.EncodeToString(sum[:16])
}

// narrowed holds a workspace of held to the addresses of spec where the Bot declared a host for it that it
// declares no more. With none known yet, it reaches none.
func narrowed(ctx context.Context, provider replacer, name workspace.Name, held, spec workspace.Spec) error {
	for label := range held.Labels {
		if strings.HasPrefix(label, hostLabelPrefix) && spec.Labels[label] == "" {
			return provider.Narrow(ctx, name, spec.Egress)
		}
	}

	return nil
}

// moveLater has the workspace name made anew once the task of m's Bot has ended.
func (s *accessServer) moveLater(m *move, name workspace.Name, refused error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.moves[name] != nil {
		return
	}
	m.release = m.place.HoldNewTasks(m.bot)
	s.moves[name] = m
	s.log.Info("a workspace is made anew once its bot's task has ended", "bot", m.bot, "workspace", name, "waits", refused)
}

// moved forgets that the workspace is to be made anew.
func (s *accessServer) moved(name workspace.Name) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if m := s.moves[name]; m != nil {
		delete(s.moves, name)
		m.release()
	}
}

// strayCheck is how often the workspaces of Bots the place holds no more, and those of another version of the
// program, are looked for.
const strayCheck = time.Minute

// stopStrays stops each workspace that outlives the daemon and whose Bot is stopped, or is one the place holds
// no more or holds another of the name of: the Bot was stopped or its declaration went while no daemon ran, or
// as one ended. The workspace's folder stays. With outdated, each other that its provider would replace as it
// stands, such as one of the version before of a program that has passed its trial by now (garam ADR-0395), is
// made anew once its Bot's task has ended, asked for or not.
func (s *accessServer) stopStrays(ctx context.Context, outdated bool) {
	if s.keeps == nil {
		return
	}
	for providerName, linked := range s.providers {
		call, cancel := context.WithTimeout(ctx, s.providerTimeout)
		held, err := linked.Provider.List(call)
		cancel()
		if err != nil {
			s.log.Error("a provider does not say which workspaces it has; one whose bot is gone or stopped may run on", "provider", providerName, "error", err)
			continue
		}
		for _, w := range held {
			provider, ok := replacerOf(linked.Provider, w.Name)
			if !ok || w.Status.Phase == workspace.PhaseStopped || w.Status.Phase == workspace.PhaseStopping {
				continue
			}
			if bot, uid := w.Spec.Labels[labelBot], w.Spec.Labels[labelBotUID]; s.keeps(bot, uid) {
				if !outdated || w.Status.Phase != workspace.PhaseRunning {
					continue
				}
				if replaces, err := provider.Replaces(ctx, w.Name, w.Spec); err == nil && replaces {
					s.moveLater(&move{bot: bot, uid: uid, place: s.own, provider: linked}, w.Name, nil)
				}
				continue
			}
			s.log.Warn("a workspace whose bot is gone or stopped is stopped", "bot", w.Spec.Labels[labelBot], "workspace", w.Name)
			call, cancel := context.WithTimeout(ctx, s.providerTimeout)
			_, err := linked.Provider.Stop(call, w.Name, 0)
			cancel()
			if err != nil && !errors.Is(err, workspace.ErrNotFound) {
				s.log.Error("a workspace whose bot is gone or stopped does not stop", "workspace", w.Name, "error", err)
			}
		}
	}
}

// moveIdle stops each workspace that is to be made anew once its Bot's task has ended, until ctx ends. What
// the Bot does next acquires it, which makes it what the Bot then declares.
func (s *accessServer) moveIdle(ctx context.Context) {
	tick := time.NewTicker(movePoll)
	defer tick.Stop()
	var looked time.Time
	began := s.now()
	for {
		if s.now().Sub(looked) >= strayCheck {
			looked = s.now()
			// The Bots' host comes back first: it asks for the workspaces it needs, and reads what ended.
			s.stopStrays(ctx, looked.Sub(began) >= unreadWait)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		s.mu.Lock()
		due := maps.Clone(s.moves)
		s.mu.Unlock()
		for name, m := range due {
			s.moveOnceIdle(ctx, name, m)
		}
	}
}

func (s *accessServer) moveOnceIdle(ctx context.Context, name workspace.Name, m *move) {
	held, err := m.provider.Provider.Get(ctx, name)
	bot, ok, botErr := m.place.AccessBot(m.bot)
	switch {
	case err != nil && !errors.Is(err, workspace.ErrNotFound), botErr != nil:
		return
	case err != nil, held.Status.Phase != workspace.PhaseRunning, !ok, bot.UID != m.uid:
		s.moved(name)
		return
	}
	provider, _ := replacerOf(m.provider.Provider, name)
	work := provider.Work(ctx, name)
	if work == botsession.Working {
		m.idle = time.Time{}
		return
	}
	if work == botsession.Idle {
		if m.idle.IsZero() {
			m.idle, m.begun = s.now(), m.place.TasksBegun(m.bot)
		}
		if m.place.TaskInHand(m.bot, m.begun) && s.now().Sub(m.idle) < unreadWait {
			return
		}
	}
	s.mu.Lock()
	still := s.moves[name] == m
	s.mu.Unlock()
	if !still {
		return
	}
	if err := halt(ctx, m.provider.Provider, name); err != nil {
		s.log.Warn("a workspace that is to be made anew does not stop", "bot", m.bot, "workspace", name, "error", err)
		return
	}
	s.moved(name)
}
