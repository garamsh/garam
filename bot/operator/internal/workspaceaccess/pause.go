package workspaceaccess

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"time"

	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// haltGrace is how long a paused Bot's workspace may take to end, where its provider carries a grace.
const haltGrace = 30 * time.Second

// answerPaused answers an acquire of a Bot someone had stop: its workspace as it is, neither made nor started
// (interface 1 PAUSE-1, WS-1). The process may still end its task in one that runs.
func (s *service) answerPaused(w http.ResponseWriter, r *http.Request, c caller, t target) error {
	ws, err := t.place.Provider.Get(r.Context(), t.name)
	switch {
	case errors.Is(err, workspace.ErrNotFound):
		ws = workspace.Workspace{Name: t.name, Status: workspace.Status{Phase: workspace.PhaseStopped}}
	case err != nil:
		return providerError(err)
	}
	if ws.Status.Phase == workspace.PhaseStopped && ws.Status.Reason == "" {
		ws.Status.Reason = access.ReasonPaused
	}
	return s.writeWorkspace(w, r, c, t, ws)
}

// haltPaused stops the workspaces of each paused Bot of hosts, those of namespace, once nothing runs the Bot
// any more, and keeps their data (interface 1 PAUSE-1). What could not be read or stopped is left for the next
// pass, and a Bot whose workspaces were all seen stopped is not looked at again while it stays paused.
func (s *service) haltPaused(ctx context.Context, namespace string, hosts []Host) {
	due := map[Bot]string{}
	halted := map[Bot]string{}
	for _, host := range hosts {
		switch {
		case !host.Paused || host.Exists:
		case s.halted[host.Bot] == host.UID:
			halted[host.Bot] = host.UID
		default:
			due[host.Bot] = host.UID
		}
	}
	maps.DeleteFunc(s.halted, func(bot Bot, _ string) bool { return bot.Namespace == namespace && halted[bot] == "" })
	if len(due) == 0 {
		return
	}
	left := map[Bot]bool{}
	for _, provider := range s.providers() {
		place := s.cfg.Places[provider]
		all, err := place.Provider.List(ctx)
		if err != nil {
			s.cfg.Log.Warn("the workspaces of a stopped Bot cannot be listed", "provider", provider, "error", err)
			return
		}
		if s.cfg.Engines.isComputers(provider) {
			// The bodies' place stops the body with the workspace.
			place = s.cfg.Places[s.cfg.Engines.Bodies]
		}
		for _, ws := range all {
			o, ok := s.ownerOf(ws.Name, ws.Spec.Labels)
			if !ok || due[o.bot] != o.uid || ws.Status.Phase == workspace.PhaseStopped {
				continue
			}
			left[o.bot] = true
			if ws.Status.Phase != workspace.PhaseStopping {
				s.halt(ctx, place, o, ws.Name)
			}
		}
	}
	for bot, uid := range due {
		if !left[bot] {
			s.halted[bot] = uid
		}
	}
}

// halt stops the workspace name of o, unless its Bot is read started again by now.
func (s *service) halt(ctx context.Context, place Place, o owner, name workspace.Name) {
	log := s.cfg.Log.With("namespace", o.bot.Namespace, "bot", o.bot.Name, "attachment", o.attachment)
	declared, exists, err := s.cfg.Bots.Bot(ctx, o.bot)
	switch {
	case err != nil:
		log.Warn("a stopped Bot cannot be read", "error", err)
		return
	case !exists || declared.UID != o.uid || !declared.Paused:
		return
	}
	if _, err := place.Provider.Stop(ctx, name, haltGrace); err != nil {
		log.Warn("the workspace of a stopped Bot is not stopped yet", "error", err)
		return
	}
	log.Info("the workspace of a stopped Bot is stopped")
}
