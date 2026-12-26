package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/lib/errorx"
)

type onlineOrgs struct{ said []string }

func (o *onlineOrgs) Orgs(context.Context) ([]account.Org, error) {
	return []account.Org{{ID: "acme"}, {ID: "globex"}}, nil
}

func (o *onlineOrgs) ReportOnline(_ context.Context, org string) error {
	o.said = append(o.said, org)
	if org == "acme" {
		return errorx.New(errorx.KindPermissionDenied, "no")
	}
	return nil
}

func TestKeepOnline_SaysSoToEveryOrganizationAgainAndAgain(t *testing.T) {
	garam := &onlineOrgs{}
	var waited []time.Duration
	var failed []error
	app.KeepOnline(t.Context(), garam, func(_ context.Context, d time.Duration) error {
		waited = append(waited, d)
		if len(waited) == 2 {
			return context.Canceled
		}
		return nil
	}, func(err error) { failed = append(failed, err) })

	assert.Equal(t, []string{"acme", "globex", "acme", "globex"}, garam.said,
		"one that may not be told holds no other back")
	assert.Equal(t, []time.Duration{45 * time.Second, 45 * time.Second}, waited)
	assert.Empty(t, failed, "a report that is not allowed is not told as a failure")
}
