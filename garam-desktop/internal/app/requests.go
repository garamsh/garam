package app

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/automation"
	"github.com/garamsh/garam/garam-desktop/internal/errand"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
)

// records finds or makes a personal bot's record at garam.
// PersonalRecords is it.
type records interface {
	Record(ctx context.Context, name string) (string, error)
}

// ConnectRequests has hub's automations started by requests from
// outside, taken from garam. A hub with no account takes none.
func ConnectRequests(hub Hub, pc string, garam automation.Webhooks, bots records) {
	if hub.Errands == nil {
		return
	}
	hub.Automations.Connect(automation.Outside{
		PC: pc, Webhooks: garam, Owners: webhookOwners{records: bots, errands: hub.Errands.Unable}, Tasks: hub.requested,
	})
}

// webhookOwners is the automation.Owners over the errands, which say
// what a bot can do confined, and the personal bots' records.
type webhookOwners struct {
	records
	errands func(ctx context.Context, bot string) (errand.Reason, error)
}

// Unable implements automation.Owners.
func (o webhookOwners) Unable(ctx context.Context, bot string) (string, error) {
	reason, err := o.errands(ctx, bot)
	return string(reason), err
}

// requestedTasks is the automation.Tasks over the hub's messages.
type requestedTasks struct{ messages message.Repository }

// Requested implements automation.Tasks.
func (t requestedTasks) Requested(ctx context.Context, bot string) (bool, error) {
	running, ok, err := t.messages.Running(ctx, bot)
	if err != nil || ok && running.Message.Outside != "" {
		return err == nil, err
	}
	waiting, err := t.messages.Waiting(ctx, bot)
	if err != nil {
		return false, err
	}
	for _, task := range waiting {
		if task.Message.Outside != "" {
			return true, nil
		}
	}
	return false, nil
}

// noticedRegistrations calls noticed after a registration is kept, so
// that a bot which came into an organization loses its webhooks at
// once.
type noticedRegistrations struct {
	registeredbot.Repository
	noticed func()
}

// Add implements registeredbot.Repository.
func (r noticedRegistrations) Add(ctx context.Context, registration registeredbot.Registration) error {
	err := r.Repository.Add(ctx, registration)
	if err == nil {
		r.noticed()
	}
	return err
}

// Save implements registeredbot.Repository.
func (r noticedRegistrations) Save(ctx context.Context, registration registeredbot.Registration) error {
	err := r.Repository.Save(ctx, registration)
	if err == nil {
		r.noticed()
	}
	return err
}
