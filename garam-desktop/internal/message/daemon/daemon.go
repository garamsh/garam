// Package daemon gives the hub's tasks to the PC's daemon.
package daemon

import (
	"context"
	"errors"
	"fmt"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// Bots is the message.Bots over the PC's own place.
type Bots struct {
	client *place.Client
}

var _ message.Bots = (*Bots)(nil)

// New returns the Bots over client. A message is given no environment:
// no secret reaches a bot as a variable (ADR-0324).
func New(client *place.Client) *Bots {
	return &Bots{client: client}
}

// Fits implements message.Bots.
func (b *Bots) Fits(content string) bool {
	return place.MessageFits(content)
}

// Carries implements message.Bots.
func (b *Bots) Carries(ctx context.Context) error {
	if err := b.client.CarriesFiles(ctx); errors.Is(err, place.ErrUnsupported) {
		return message.ErrFilesUnsupported
	}
	return nil
}

// Converses implements message.Bots.
func (b *Bots) Converses(ctx context.Context) (bool, error) {
	continues, err := b.client.Converses(ctx)
	return continues, translate(err)
}

// Give implements message.Bots.
func (b *Bots) Give(ctx context.Context, bot, id string, given message.Given) error {
	m := v1alpha1.NewMessage{
		Content: given.Content, Suggest: given.Suggest, Conversation: given.Conversation, Earlier: given.Earlier,
		SandboxOnly: given.SandboxOnly, ScreenConfirmed: given.ScreenConfirmed,
	}
	if len(given.Files) > 0 {
		// A refused message ends its task: the daemon would drop the
		// files, and waiting for one that takes them shows nothing.
		if err := b.Carries(ctx); err != nil {
			return fmt.Errorf("%w: %w", message.ErrRefused, err)
		}
	}
	for _, f := range given.Files {
		m.Files = append(m.Files, v1alpha1.MessageFile{Name: f.Name, Type: f.Type, Data: f.Data})
	}
	err := b.client.GiveMessage(ctx, bot, id, m)
	// A daemon that cannot be asked now is waited for, and one that would
	// run the task with no sandbox is not.
	if given.SandboxOnly && errors.Is(err, place.ErrUnsupported) {
		return message.ErrNoSandboxOnly
	}
	return translate(err)
}

// Read implements message.Bots.
func (b *Bots) Read(ctx context.Context, bot, id string) (message.Result, error) {
	m, err := b.client.Message(ctx, bot, id)
	if err != nil {
		return message.Result{}, translate(err)
	}
	// Both are open strings, so what is not known is neither ended nor
	// done.
	result := message.Result{
		Ended:     m.State == v1alpha1.MessageDone,
		Cancelled: m.Outcome == v1alpha1.OutcomeCancelled,
		Failed:    m.Outcome != v1alpha1.OutcomeDone,
		Text:      m.Result,
		Reason:    m.Reason,
		MovedTo:   m.MovedTo,
		Restarted: m.Restarted,
		Began:     m.ConversationStarted,

		StoppedForMemory: m.StoppedForMemory,
		GitHubReached:    m.GitHubReached,
	}
	// Another program answers the socket too, so what may not be shown is
	// dropped here as the daemon drops it (bot ADR 0118).
	if agent.ShowableSuggestion(m.Suggestion) {
		result.Suggestion = m.Suggestion
	}
	if m.StartedAt != nil {
		result.Started = m.StartedAt.UTC()
	}
	if m.NewsAt != nil {
		result.NewsAt = m.NewsAt.UTC()
	}
	return result, nil
}

// Take implements message.Bots.
func (b *Bots) Take(ctx context.Context, bot, id string) error {
	err := b.client.TakeMessage(ctx, bot, id)
	if errors.Is(err, place.ErrNotFound) {
		return nil
	}
	return translate(err)
}

// Forget implements message.Bots. The daemon ends a task of them that
// runs. A bot it does not hold is message.ErrGone: what its workspaces
// recorded cannot be removed through it.
func (b *Bots) Forget(ctx context.Context, bot string, ids []string) (message.Kept, error) {
	kept, err := b.client.ForgetMessages(ctx, bot, ids)
	return message.Kept{By: kept.KeptBy, Missing: kept.Missing, Retries: kept.Retries}, translate(err)
}

// Steps implements message.Bots. A daemon that has no steps answers
// none.
func (b *Bots) Steps(ctx context.Context, bot, id string, after int64) (message.StepChanges, error) {
	steps, err := b.client.MessageSteps(ctx, bot, id, after)
	if errors.Is(err, place.ErrUnsupported) {
		return message.StepChanges{Revision: after}, nil
	}
	if err != nil {
		return message.StepChanges{}, translate(err)
	}
	changes := message.StepChanges{Revision: steps.Revision, Total: steps.Total}
	for _, s := range steps.Steps {
		step := message.Step{
			ID: s.ID, Parent: s.Parent, Name: s.Name, Tool: s.Tool, Server: s.Server, Kind: string(s.Kind),
			Label: s.Label, Title: s.Title, Subject: s.Subject, Command: s.Command, State: s.State,
			Output: s.Output, ExitCode: s.ExitCode, StartedAt: s.StartedAt.UTC(),
		}
		if s.OutputCut != nil {
			step.OutputCut = &message.Cut{Bytes: s.OutputCut.Bytes, At: s.OutputCut.At}
		}
		if s.EndedAt != nil {
			ended := s.EndedAt.UTC()
			step.EndedAt = &ended
		}
		changes.Steps = append(changes.Steps, step)
	}
	return changes, nil
}

// Stop implements message.Bots.
func (b *Bots) Stop(ctx context.Context, bot, id string) error {
	err := b.client.StopMessage(ctx, bot, id)
	if errors.Is(err, place.ErrUnsupported) {
		return fmt.Errorf("%w: %w", message.ErrNoStop, err)
	}
	// A stop refused is never taken, unlike a daemon that cannot be
	// asked now.
	if errors.Is(err, place.ErrNotAdmitted) {
		return fmt.Errorf("%w: %w", message.ErrStopRefused, err)
	}
	return translate(err)
}

// translate names a client's error as the hub's.
func translate(err error) error {
	var name error
	switch {
	case err == nil:
		return nil
	case errors.Is(err, place.ErrUnreachable), errors.Is(err, place.ErrNotAdmitted),
		errors.Is(err, place.ErrUnsupported):
		name = message.ErrUnreachable
	case errors.Is(err, place.ErrMessageHeld):
		name = message.ErrGiven
	case errors.Is(err, place.ErrNotFound):
		name = message.ErrGone
	case errors.Is(err, place.ErrInvalid):
		name = message.ErrRefused
	default:
		return err
	}
	return fmt.Errorf("%w: %w", name, err)
}
