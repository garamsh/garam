package app

import (
	"context"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/lib/errorx"
)

// beatEvery is how often the person is said to be here: half of what a
// report holds.
const beatEvery = 45 * time.Second

// onlineReports tells an organization that the signed-in person is
// here. account.Client is it.
type onlineReports interface {
	Orgs(ctx context.Context) ([]account.Org, error)
	ReportOnline(ctx context.Context, org string) error
}

// KeepOnline says the signed-in person is online to each of their
// organizations while the app runs, until ctx ends. Nothing says offline
// at the end: a report ages out by itself. failed takes what went wrong,
// but not that nobody is signed in or that a report is not allowed.
func KeepOnline(ctx context.Context, garam onlineReports, sleep place.Sleep, failed func(error)) {
	said := func(err error) {
		switch errorx.KindOf(err) {
		case errorx.KindUnauthenticated, errorx.KindPermissionDenied, errorx.KindNotFound, errorx.KindCanceled:
		default:
			failed(err)
		}
	}
	for {
		orgs, err := garam.Orgs(ctx)
		if err != nil {
			said(err)
		}
		for _, org := range orgs {
			if err := garam.ReportOnline(ctx, org.ID); err != nil {
				said(err)
			}
		}
		if sleep(ctx, beatEvery) != nil {
			return
		}
	}
}
