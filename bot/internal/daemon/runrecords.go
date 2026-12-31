package daemon

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	declaration "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/internal/agenthome"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// openCodeHarness is the harness whose sessions the place removes by the engine.
const openCodeHarness = "opencode"

// RunForgetter is a workspace provider that removes what it keeps of a workspace's tasks
// (hostworkspace.Provider is one).
type RunForgetter interface {
	// ForgetRuns removes it, with the harness's records of the conversations, each the name of its
	// folder in the workspace.
	ForgetRuns(ctx context.Context, name workspace.Name, runs, conversations []string) error
}

// SessionForgetter is a workspace provider that removes opencode's sessions of
// a workspace's tasks (hostworkspace.Provider is one). QueueSessions comes
// before ForgetRuns, which removes what says which sessions they were.
type SessionForgetter interface {
	// QueueSessions queues the sessions recorded for the tasks and the
	// conversations, and answers the tasks whose session was ever recorded.
	QueueSessions(ctx context.Context, name workspace.Name, bot string, runs, conversations []string) ([]string, error)
	// PrepareForget reports whether something queued can be tried, and why not
	// where something is queued and cannot.
	PrepareForget(ctx context.Context, name workspace.Name) (bool, error)
	// ForgetQueued removes what is queued, and answers nil where nothing is left.
	ForgetQueued(ctx context.Context, name workspace.Name) error
	// QueuedSessions are the workspaces due to be tried again, each with its Bot.
	QueuedSessions() (map[workspace.Name]string, error)
}

// Kept is what a forgetting leaves behind.
type Kept struct {
	// By is the harness that keeps a record, empty where none does.
	By string
	// Missing names the program the place lacks to remove it, empty where that
	// is not why.
	Missing string
	// Retries says that the daemon goes on trying to remove it.
	Retries bool
}

// RunRecords removes what a Bot's workspaces keep of its tasks (MSG-13).
type RunRecords interface {
	// Forget removes the records of what is forgotten and answers what keeps records of it
	// still. Where a task of it may run still it first stops the
	// workspaces, and removes nothing where it cannot see them stopped.
	Forget(ctx context.Context, bot string, forgotten Forgotten) (Kept, error)
	// Retry removes the sessions that are due, of each Bot that has no task in hand.
	Retry(ctx context.Context) error
}

// NewRunRecords is the records of the Bots svc runs, in their workspaces, which providers hold.
func NewRunRecords(svc Service, providers []WorkspaceProvider) RunRecords {
	return &runRecords{svc: svc, providers: providers}
}

type runRecords struct {
	svc       Service
	providers []WorkspaceProvider
}

// Forget removes the records from each workspace a template of the Bot names, at both the
// providers that may have held it, as one whose egress declaration changed did.
func (r *runRecords) Forget(ctx context.Context, bot string, forgotten Forgotten) (Kept, error) {
	info, ok, err := r.svc.AccessBot(bot)
	if err != nil {
		return Kept{}, fmt.Errorf("%w: %v", ErrNotKept, err)
	}
	if !ok {
		info, ok = r.svc.StoppedBot(bot)
	}
	if !ok {
		return Kept{}, fmt.Errorf("%w: %s is not assigned to this place, so its workspaces are not known", ErrNotKept, bot)
	}
	opencode := info.Harness == openCodeHarness
	recorded := map[string]bool{}
	var queued []queuedWorkspace
	for _, attachment := range info.Attachments {
		if info.UID == "" || attachment.Template == nil || attachment.Template.Lifetime != declaration.LifetimeBot {
			continue
		}
		home, ok := r.svc.Home(bot, attachment.Name)
		if !ok {
			return Kept{}, fmt.Errorf("%w: %s", ErrNotKept, noClass(home.Class))
		}
		held, err := r.held(ctx, home.Provider, bot, info.UID, attachment.Name, forgotten.MayRun)
		if err != nil {
			return Kept{}, err
		}
		for provider, name := range held {
			sessions, ok := provider.(SessionForgetter)
			if !opencode || !ok {
				continue
			}
			runs, err := sessions.QueueSessions(ctx, name, bot, union(forgotten.Runs, forgotten.Began), forgotten.Conversations)
			if err != nil {
				return Kept{}, fmt.Errorf("%w: %v", ErrNotKept, err)
			}
			for _, run := range runs {
				recorded[run] = true
			}
			queued = append(queued, queuedWorkspace{provider, sessions, name})
		}
		if err := forget(ctx, home.Provider, held, forgotten); err != nil {
			return Kept{}, err
		}
	}
	// Every record Claude Code keeps of a task's words is a file the place removes. Another engine
	// keeps them in databases of its own, Codex beside the files the place removes.
	if info.Harness == "claude-code" {
		return Kept{}, nil
	}
	if !opencode {
		return Kept{By: info.Harness}, nil
	}
	// opencode removes its own, and only for the tasks whose session is known. A message no task began
	// for has none.
	kept := Kept{}
	// What has no record of its session is never tried.
	beyond := slices.ContainsFunc(forgotten.Began, func(run string) bool { return !recorded[run] })
	if beyond {
		kept.By = info.Harness
	}
	for _, q := range queued {
		if err := r.removeSessions(ctx, bot, q); err != nil {
			slog.WarnContext(ctx, "opencode's sessions were not removed", "bot", bot, "error", err)
			kept.By = info.Harness
			beyond = beyond || errors.Is(err, hostworkspace.ErrBeyond)
			if errors.Is(err, hostworkspace.ErrNoSQLite) {
				kept.Missing = "sqlite3"
			}
		}
	}
	kept.Retries = kept.By != "" && !beyond
	return kept, nil
}

func union(a, b []string) []string {
	all := slices.Concat(a, b)
	slices.Sort(all)
	return slices.Compact(all)
}

var errTaskInHand = errors.New("the bot has a task in hand")

// removeSessions removes what is queued of a workspace, where it can be and no task of the Bot is in hand.
// The caller holds the Bot's tasks.
func (r *runRecords) removeSessions(ctx context.Context, bot string, q queuedWorkspace) error {
	pending, err := q.sessions.PrepareForget(ctx, q.name)
	if err != nil || !pending {
		return err
	}
	// A task writes the database, so it waits for Retry. After a restart of the daemon one goes on that no
	// host has reported yet: its record says that it began, and the workspace that it works.
	replacing, ok := replacerOf(q.provider, q.name)
	if ok && inHand(ctx, replacing, r.svc, q.name, bot) || r.svc.TaskInHand(bot, r.svc.TasksBegun(bot)) {
		return errTaskInHand
	}
	return forgetSessions(ctx, q)
}

// forgetSessions removes what is queued of a workspace once nothing runs in
// it: opencode may go on with a session, and with its commands, after the task
// that started it ended.
func forgetSessions(ctx context.Context, q queuedWorkspace) error {
	if err := halt(ctx, q.provider, q.name); err != nil {
		return fmt.Errorf("the workspace could not be seen to stop: %w", err)
	}
	return q.sessions.ForgetQueued(ctx, q.name)
}

type queuedWorkspace struct {
	provider workspace.Provider
	sessions SessionForgetter
	name     workspace.Name
}

func (r *runRecords) Retry(ctx context.Context) error {
	var failed []error
	for _, p := range r.providers {
		for _, provider := range []workspace.Provider{p.Provider, p.Isolated} {
			sessions, ok := provider.(SessionForgetter)
			if !ok {
				continue
			}
			queued, err := sessions.QueuedSessions()
			if err != nil {
				failed = append(failed, err)
			}
			for name, bot := range queued {
				release := r.svc.HoldTasks(bot)
				err := r.removeSessions(ctx, bot, queuedWorkspace{provider, sessions, name})
				if err != nil && !errors.Is(err, errTaskInHand) {
					failed = append(failed, fmt.Errorf("%s: %w", bot, err))
				}
				release()
			}
		}
	}
	return errors.Join(failed...)
}

// held are the providers that may have held the workspace and its name at each.
// Where a task may run still, each is seen stopped.
func (r *runRecords) held(ctx context.Context, providerName, bot, uid, attachment string, mayRun bool) (map[workspace.Provider]workspace.Name, error) {
	for _, p := range r.providers {
		if p.Name != providerName {
			continue
		}
		place := r.svc.Place().ID
		held := map[workspace.Provider]workspace.Name{p.Provider: workspaceName(place, bot, uid, attachment, false)}
		if p.Isolated != nil {
			held[p.Isolated] = workspaceName(place, bot, uid, attachment, true)
		}
		if mayRun {
			// Every one is stopped before any record goes: a run in one writes into the engine folders
			// the others share.
			for provider, name := range held {
				if err := halt(ctx, provider, name); err != nil {
					return nil, fmt.Errorf("%w: the workspace could not be seen to stop: %v", ErrNotKept, err)
				}
			}
		}
		return held, nil
	}
	return nil, fmt.Errorf("%w: the daemon runs no %q provider", ErrNotKept, providerName)
}

func forget(ctx context.Context, providerName string, held map[workspace.Provider]workspace.Name, forgotten Forgotten) error {
	folders := make([]string, 0, len(forgotten.Conversations))
	for _, conversation := range forgotten.Conversations {
		folders = append(folders, agenthome.NewConversation("", conversation).Folder())
	}
	var failed []error
	for provider, name := range held {
		forgetter, ok := provider.(RunForgetter)
		if !ok {
			return fmt.Errorf("%w: the %q provider removes no task's records", ErrNotKept, providerName)
		}
		if err := forgetter.ForgetRuns(ctx, name, forgotten.Runs, folders); err != nil {
			failed = append(failed, err)
		}
	}
	if len(failed) > 0 {
		return fmt.Errorf("%w: %v", ErrNotKept, errors.Join(failed...))
	}
	return nil
}

// haltWait is how long a stopped workspace may take to be seen stopped, and haltPoll how often it is
// looked at.
const (
	haltWait = 30 * time.Second
	haltPoll = 100 * time.Millisecond
)

// halt stops the workspace name and returns once it is seen stopped, so that nothing runs in it. One
// started again meanwhile is stopped again. A name with no workspace runs nothing.
func halt(ctx context.Context, provider workspace.Provider, name workspace.Name) error {
	ctx, cancel := context.WithTimeout(ctx, haltWait)
	defer cancel()
	for {
		_, err := provider.Stop(ctx, name, 0)
		var held workspace.Workspace
		if err == nil {
			held, err = provider.Get(ctx, name)
		}
		switch {
		case errors.Is(err, workspace.ErrNotFound):
			return nil
		case err != nil:
			return err
		case held.Status.Phase == workspace.PhaseStopped:
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(haltPoll):
		}
	}
}
