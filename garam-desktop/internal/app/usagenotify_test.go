package app_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/organization"
)

// usageOrgs is an organization.Service that answers a role and a
// month's notices for each organization it holds, and a new set of
// notices for each read.
type usageOrgs struct {
	organization.Service
	joined []organization.Joined
	roles  map[string]string
	reads  []map[string][]organization.UsageNotice
	next   int
}

func (u *usageOrgs) Overview(context.Context) (organization.Overview, error) {
	return organization.Overview{Joined: u.joined}, nil
}

func (u *usageOrgs) Role(_ context.Context, id string) (string, error) { return u.roles[id], nil }

func (u *usageOrgs) BotUsage(_ context.Context, id string) (organization.BotUsage, error) {
	return organization.BotUsage{Notices: u.reads[u.next][id]}, nil
}

func usageNotified(t *testing.T, orgs *usageOrgs) []app.Notification {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var sent []app.Notification
	send := func(n app.Notification) error { sent = append(sent, n); return nil }
	sleep := func(context.Context, time.Duration) error {
		orgs.next++
		if orgs.next == len(orgs.reads) {
			cancel()
		}
		return ctx.Err()
	}
	app.NewUsageNotifier(orgs, send, sleep, nil).Run(ctx, func(err error) { t.Error(err) })
	return sent
}

func TestUsageNotifier_TellsAnAdministratorOfEachNewStopOnce(t *testing.T) {
	at := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	stopped := []organization.UsageNotice{{Kind: "warning", At: at.Add(-time.Hour)}, {Kind: "stopped", At: at}}
	old := []organization.UsageNotice{{Kind: "stopped", At: at.Add(-48 * time.Hour)}}
	orgs := &usageOrgs{
		joined: []organization.Joined{{ID: "acme", Name: "Acme"}, {ID: "beta", Name: "Beta"}, {ID: "gamma", Name: "Gamma"}},
		roles:  map[string]string{"acme": "admin", "beta": "member", "gamma": "owner"},
		reads: []map[string][]organization.UsageNotice{
			{"acme": nil, "beta": nil, "gamma": old},
			{"acme": stopped, "beta": stopped, "gamma": old},
			{"acme": stopped, "beta": stopped, "gamma": old},
		},
	}

	sent := usageNotified(t, orgs)

	assert.Equal(t, []app.Notification{{
		ID:    "usage-stopped-acme|2026-12-20T09:00:00Z",
		Title: "Acme bots stopped",
		Body:  "The month's run time on the default bot cluster is used up.",
	}}, sent)
}

func TestUsageNotifier_ReportsAFailedRead(t *testing.T) {
	orgs := &failingOrgs{}
	var failed []error
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	sleep := func(context.Context, time.Duration) error { cancel(); return ctx.Err() }
	app.NewUsageNotifier(orgs, func(app.Notification) error { return nil }, sleep, nil).
		Run(ctx, func(err error) { failed = append(failed, err) })
	assert.Len(t, failed, 1)
}

type failingOrgs struct{ organization.Service }

func (failingOrgs) Overview(context.Context) (organization.Overview, error) {
	return organization.Overview{}, errors.New("down")
}
