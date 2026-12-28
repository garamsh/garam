// Package daemon runs the errands' Bots at the PC's daemon.
package daemon

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/api/tasktool"

	"github.com/garamsh/garam/garam-desktop/internal/errand"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// Place is the errand.Place over the PC's own place.
type Place struct{ client *place.Client }

var _ errand.Place = (*Place)(nil)

// New returns the Place over client.
func New(client *place.Client) *Place { return &Place{client: client} }

// translate names a client's error as an errand's.
func translate(err error) error {
	if errors.Is(err, place.ErrNotFound) {
		return errors.Join(errand.ErrGone, err)
	}
	return err
}

// Unable implements errand.Place. A daemon that does not say whether it
// runs the bot with no sandbox is not vouched for. A bot that is to stop after
// its task counts as paused, which is what its owner asked for.
func (p *Place) Unable(ctx context.Context, bot string) (errand.Reason, error) {
	d, err := p.client.Describe(ctx, bot)
	if err != nil {
		return "", translate(err)
	}
	if d.Stopped || d.Stopping {
		return errand.ReasonPaused, nil
	}
	reason, err := p.client.ConfinedReason(ctx, bot)
	if errors.Is(err, place.ErrUnsupported) {
		return errand.ReasonDaemonOlder, nil
	}
	if err != nil {
		return "", translate(err)
	}
	status, err := p.client.Daemon(ctx)
	if err != nil {
		return "", err
	}
	if !status.DeveloperModeKnown || status.Unsandboxed(bot) {
		return errand.ReasonDeveloperMode, nil
	}
	if d.Settings.Environment.Kind != place.KindHostSandbox {
		return errand.ReasonWorkspace, nil
	}
	if reason == v1alpha1.ReasonPlanNotPersonal {
		keys, err := p.keysAlone(ctx, d)
		if err != nil {
			return "", err
		}
		if keys {
			return errand.ReasonKeyGiven, nil
		}
	}
	return errand.Reason(reason), nil
}

// keysAlone says whether every account the bot may use is a key its
// owner gave the engine, and none a sign-in.
func (p *Place) keysAlone(ctx context.Context, d place.Described) (bool, error) {
	all, err := p.client.EngineAccounts(ctx, d.Settings.Definition.Harness)
	if errors.Is(err, place.ErrNoAccounts) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	keys := false
	for _, a := range all {
		if len(d.Accounts) > 0 && !slices.Contains(d.Accounts, a.ID) {
			continue
		}
		if a.Kind != v1alpha1.AuthKindAPIKey {
			return false, nil
		}
		keys = true
	}
	return keys, nil
}

// Paused implements errand.Place.
func (p *Place) Paused(ctx context.Context, bot string) (bool, error) {
	d, err := p.client.Describe(ctx, bot)
	return d.Stopped, translate(err)
}

// Persona implements errand.Place. What the app wrote in the bot's
// instructions is no word of the owner's and nothing an errand has: it
// tells the bot of its memory.
func (p *Place) Persona(ctx context.Context, bot string) (errand.Persona, error) {
	d, err := p.client.Describe(ctx, bot)
	if err != nil {
		return errand.Persona{}, translate(err)
	}
	return persona(d), nil
}

func persona(d place.Described) errand.Persona {
	is := d.Settings.Definition.Apart(participant.MemoryNote)
	out := errand.Persona{
		Soul: is.Soul, Instructions: strings.TrimSpace(strings.TrimSuffix(is.Instructions, participant.MemoryNote)),
	}
	var files map[string]string
	files, out.Guide = d.Files()
	skills := map[string]map[string]string{}
	for path, content := range files {
		skill, file, ok := strings.Cut(path, "/")
		if !ok {
			continue
		}
		if skills[skill] == nil {
			skills[skill] = map[string]string{}
		}
		skills[skill][file] = content
	}
	for name, files := range skills {
		out.Skills = append(out.Skills, errand.Skill{Name: name, Files: files})
	}
	slices.SortFunc(out.Skills, func(a, b errand.Skill) int { return strings.Compare(a.Name, b.Name) })
	return out
}

// Declare implements errand.Place.
func (p *Place) Declare(ctx context.Context, name, bot string, persona errand.Persona, tools []tasktool.Tool) error {
	if err := p.client.DeclareErrand(ctx, name, bot, persona.Soul, persona.Declared(), ""); err != nil {
		return err
	}
	list := v1alpha1.ToolList{}
	for _, t := range tools {
		list.Tools = append(list.Tools, v1alpha1.Tool{Name: t.Name, Description: t.Description, InputSchema: t.Schema})
	}
	return p.client.PutTools(ctx, name, place.HubEntry, list)
}

// Give implements errand.Place. A message the Bot was given before and
// did not end is the same one, which it goes on with.
func (p *Place) Give(ctx context.Context, name, id, text string) error {
	if _, err := p.client.Start(ctx, name); err != nil {
		return err
	}
	if err := p.client.GiveMessage(ctx, name, id, v1alpha1.NewMessage{Content: text}); err != nil && !errors.Is(err, place.ErrMessageHeld) {
		return err
	}
	return nil
}

// Read implements errand.Place.
func (p *Place) Read(ctx context.Context, name, id string) (errand.Progress, error) {
	m, err := p.client.Message(ctx, name, id)
	if err != nil {
		return errand.Progress{}, translate(err)
	}
	return errand.Progress{
		Started: m.StartedAt != nil, Ended: m.State == v1alpha1.MessageDone, Waits: errand.Reason(m.Reason),
	}, nil
}

// Settle implements errand.Place.
func (p *Place) Settle(ctx context.Context, name, id string) (bool, error) {
	if _, err := p.client.StopErrand(ctx, name); err != nil {
		return true, translate(err)
	}
	if id == "" {
		return false, nil
	}
	err := p.client.TakeMessage(ctx, name, id)
	switch {
	case err == nil, errors.Is(err, place.ErrNotFound):
		return false, nil
	case errors.Is(err, place.ErrMessageNotDone):
		return true, nil
	}
	return true, err
}

// Remove implements errand.Place.
func (p *Place) Remove(ctx context.Context, name string) error {
	return p.client.DeleteErrandBot(ctx, name)
}

// Idle implements errand.Place.
func (p *Place) Idle(ctx context.Context, before time.Time) ([]string, error) {
	return p.client.IdleErrandBots(ctx, before)
}

// RemoveIdle implements errand.Place.
func (p *Place) RemoveIdle(ctx context.Context, name string, before time.Time) error {
	return p.client.DeleteIdleErrandBot(ctx, name, before)
}
