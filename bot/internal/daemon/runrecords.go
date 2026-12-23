package daemon

import (
	"context"
	"errors"
	"fmt"

	declaration "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// RunForgetter is a workspace provider that removes what it keeps of a workspace's tasks
// (hostworkspace.Provider is one).
type RunForgetter interface {
	ForgetRuns(ctx context.Context, name workspace.Name, runs []string) error
}

// RunRecords removes what a Bot's workspaces keep of its tasks (MSG-13).
type RunRecords interface {
	// Forget removes the runs' records and answers the harness that keeps records of them this
	// cannot remove, empty where none does.
	Forget(ctx context.Context, bot string, runs []string) (string, error)
}

// NewRunRecords is the records of the Bots svc runs, in their workspaces, which providers hold.
func NewRunRecords(svc Service, providers []WorkspaceProvider) RunRecords {
	return &runRecords{svc: svc, providers: providers}
}

type runRecords struct {
	svc       Service
	providers []WorkspaceProvider
}

// Forget removes the runs' records from each workspace a template of the Bot names, at both the
// providers that may have held it, as one whose egress declaration changed did.
func (r *runRecords) Forget(ctx context.Context, bot string, runs []string) (string, error) {
	info, ok, err := r.svc.AccessBot(bot)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrNotKept, err)
	}
	if !ok {
		return "", fmt.Errorf("%w: %s is not assigned to this place, so its workspaces are not known", ErrNotKept, bot)
	}
	for _, attachment := range info.Attachments {
		if attachment.Template == nil || attachment.Template.Lifetime != declaration.LifetimeBot {
			continue
		}
		class, ok := r.svc.WorkspaceClass(attachment.Template.Class)
		if !ok {
			return "", fmt.Errorf("%w: the place declares no WorkspaceClass %q", ErrNotKept, attachment.Template.Class)
		}
		if err := r.forget(ctx, class.Provider, bot, info.UID, attachment.Name, runs); err != nil {
			return "", err
		}
	}
	// The place removes the records of these two alone; another keeps its own in a database.
	if info.Harness == "claude-code" || info.Harness == "codex" {
		return "", nil
	}
	return info.Harness, nil
}

func (r *runRecords) forget(ctx context.Context, providerName, bot, uid, attachment string, runs []string) error {
	for _, p := range r.providers {
		if p.Name != providerName {
			continue
		}
		place := r.svc.Place().ID
		held := map[workspace.Provider]workspace.Name{p.Provider: workspaceName(place, bot, uid, attachment, false)}
		if p.Isolated != nil {
			held[p.Isolated] = workspaceName(place, bot, uid, attachment, true)
		}
		var failed []error
		for provider, name := range held {
			forgetter, ok := provider.(RunForgetter)
			if !ok {
				return fmt.Errorf("%w: the %q provider removes no task's records", ErrNotKept, p.Name)
			}
			if err := forgetter.ForgetRuns(ctx, name, runs); err != nil {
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
