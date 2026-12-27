package daemon

import (
	"context"
	"errors"
	"fmt"
	"time"

	declaration "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/internal/agenthome"
)

// RunForgetter is a workspace provider that removes what it keeps of a workspace's tasks
// (hostworkspace.Provider is one).
type RunForgetter interface {
	// ForgetRuns removes it, with the harness's records of the conversations, each the name of its
	// folder in the workspace.
	ForgetRuns(ctx context.Context, name workspace.Name, runs, conversations []string) error
}

// RunRecords removes what a Bot's workspaces keep of its tasks (MSG-13).
type RunRecords interface {
	// Forget removes the records of what is forgotten and answers the harness that keeps records of it
	// this cannot remove, empty where none does. Where a task of it may run still it first stops the
	// workspaces, and removes nothing where it cannot see them stopped.
	Forget(ctx context.Context, bot string, forgotten Forgotten) (string, error)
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
func (r *runRecords) Forget(ctx context.Context, bot string, forgotten Forgotten) (string, error) {
	info, ok, err := r.svc.AccessBot(bot)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrNotKept, err)
	}
	if !ok {
		info, ok = r.svc.StoppedBot(bot)
	}
	if !ok {
		return "", fmt.Errorf("%w: %s is not assigned to this place, so its workspaces are not known", ErrNotKept, bot)
	}
	for _, attachment := range info.Attachments {
		if info.UID == "" || attachment.Template == nil || attachment.Template.Lifetime != declaration.LifetimeBot {
			continue
		}
		home, ok := r.svc.Home(bot, attachment.Name)
		if !ok {
			return "", fmt.Errorf("%w: %s", ErrNotKept, noClass(home.Class))
		}
		if err := r.forget(ctx, home.Provider, bot, info.UID, attachment.Name, forgotten); err != nil {
			return "", err
		}
	}
	// Every record Claude Code keeps of a task's words is a file the place removes. Another engine
	// keeps them in databases of its own, Codex beside the files the place removes.
	if info.Harness == "claude-code" {
		return "", nil
	}
	return info.Harness, nil
}

func (r *runRecords) forget(ctx context.Context, providerName, bot, uid, attachment string, forgotten Forgotten) error {
	for _, p := range r.providers {
		if p.Name != providerName {
			continue
		}
		place := r.svc.Place().ID
		held := map[workspace.Provider]workspace.Name{p.Provider: workspaceName(place, bot, uid, attachment, false)}
		if p.Isolated != nil {
			held[p.Isolated] = workspaceName(place, bot, uid, attachment, true)
		}
		if forgotten.MayRun {
			// Every one is stopped before any record goes: a run in one writes into the engine folders
			// the others share.
			for provider, name := range held {
				if err := halt(ctx, provider, name); err != nil {
					return fmt.Errorf("%w: the workspace could not be seen to stop: %v", ErrNotKept, err)
				}
			}
		}
		folders := make([]string, 0, len(forgotten.Conversations))
		for _, conversation := range forgotten.Conversations {
			folders = append(folders, agenthome.NewConversation("", conversation).Folder())
		}
		var failed []error
		for provider, name := range held {
			forgetter, ok := provider.(RunForgetter)
			if !ok {
				return fmt.Errorf("%w: the %q provider removes no task's records", ErrNotKept, p.Name)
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
	return fmt.Errorf("%w: the daemon runs no %q provider", ErrNotKept, providerName)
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
