// Package daemon declares the hub's bots at the PC's daemon.
package daemon

import (
	"context"
	"errors"
	"fmt"

	declared "github.com/garamsh/garam/bot/api/declaration/v1alpha1"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// Bots is the participant.Bots over the PC's own place.
type Bots struct {
	client *place.Client
}

var _ participant.Bots = (*Bots)(nil)

// New returns the Bots over client.
func New(client *place.Client) *Bots {
	return &Bots{client: client}
}

// Holds implements participant.Bots.
func (b *Bots) Holds(ctx context.Context, d participant.Declaration) (bool, error) {
	held, err := b.client.Describe(ctx, d.Name)
	if err != nil {
		return false, err
	}
	if d.ID == "" {
		return held.Settings.Definition == definition(d), nil
	}
	return held.DeclaredAs() == d.ID, nil
}

func definition(d participant.Declaration) place.Definition {
	return place.Definition{Role: d.Role, Soul: d.Soul, Instructions: d.Instructions, Harness: d.Harness, Model: d.Model, WorkerModel: d.WorkerModel}
}

// SetHarness implements participant.Bots.
func (b *Bots) SetHarness(ctx context.Context, name, harness string, hosts []string) error {
	return b.client.SetHarness(ctx, name, harness, hosts)
}

// SetModel implements participant.Bots.
func (b *Bots) SetModel(ctx context.Context, name, model string) error {
	return b.client.SetModel(ctx, name, model)
}

// Remove implements participant.Bots.
func (b *Bots) Remove(ctx context.Context, name string) error {
	return b.client.DeleteNow(ctx, name)
}

// Declare implements participant.Bots.
func (b *Bots) Declare(ctx context.Context, d participant.Declaration) error {
	settings := place.Settings{
		Definition: definition(d),
		Environment: place.Environment{
			Internet: d.Internet,
			Files:    declared.LifetimeBot,
			Size:     d.Size,
		},
	}
	if d.SessionFiles {
		settings.Environment.Files = declared.LifetimeSession
	}
	if settings.Environment.Size == "" {
		kind := place.WorkspaceKind(d.Kind)
		if kind == "" {
			kind = place.KindHostSandbox
		}
		settings.Environment.Size = kind.Class()
	}
	opts := []place.CreateOption{place.DeclaredAs(d.ID)}
	if d.Sandboxed {
		opts = append(opts, place.RequiringSandbox())
	}
	_, err := b.client.CreateBot(ctx, d.Name, settings, opts...)
	if errors.Is(err, place.ErrExists) {
		return fmt.Errorf("%w: %w", participant.ErrTaken, err)
	}
	return err
}

// Kinds implements participant.Bots.
func (b *Bots) Kinds(ctx context.Context) ([]participant.KindStatus, error) {
	statuses, err := b.client.KindStatuses(ctx)
	if err != nil {
		return nil, err
	}
	all := make([]participant.KindStatus, 0, len(statuses))
	for _, s := range statuses {
		all = append(all, participant.KindStatus{
			Kind: participant.WorkspaceKind(s.Kind), Ready: s.Ready, Message: s.Message,
		})
	}
	return all, nil
}

// SetKind implements participant.Bots.
func (b *Bots) SetKind(ctx context.Context, name string, kind participant.WorkspaceKind) error {
	err := b.client.SetKind(ctx, name, place.WorkspaceKind(kind))
	switch {
	case errors.Is(err, place.ErrNoKind):
		return errors.Join(participant.ErrNoKind, err)
	case errors.Is(err, place.ErrKindNotReady):
		return errors.Join(participant.ErrKindNotReady, err)
	}
	return err
}
