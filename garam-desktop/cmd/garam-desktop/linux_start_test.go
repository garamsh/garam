package main

import (
	"context"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/egress"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
	"github.com/garamsh/garam/garam-desktop/internal/siteaddress"
)

// noSites are no names to look up.
type noSites struct{ siteaddress.Service }

func (noSites) Look(context.Context) error                { return nil }
func (noSites) LookAgain(context.Context, []string) error { return nil }

// neverThere is the gateway of a Linux that no one set up.
type neverThere struct{ gatewayKeeper }

func (neverThere) Keep(ctx context.Context, _ func(context.Context, bool)) { <-ctx.Done() }
func (neverThere) Await(ctx context.Context) error                         { <-ctx.Done(); return ctx.Err() }
func (neverThere) Synced(bool) error                                       { return nil }
func (neverThere) End() error                                              { return nil }

type countedRecords struct{ asked atomic.Int32 }

func (r *countedRecords) Sources() []string { r.asked.Add(1); return nil }
func (r *countedRecords) Usage(context.Context, string, string, int64) (egress.UsagePage, error) {
	return egress.UsagePage{}, nil
}
func (r *countedRecords) Forget(context.Context, string, string, int64) error { return nil }

type syncedSecrets struct {
	secret.Service
	synced atomic.Int32
}

func (s *syncedSecrets) GatewayBehind() bool               { return false }
func (s *syncedSecrets) SyncGateway(context.Context) error { s.synced.Add(1); return nil }

// A Mac that set up no Linux holds nothing of the app's start up, is not
// warned of as a gateway that does not answer, and has no records read.
func TestGatewayStart_WaitsForNoGatewayThatMayNeverRun(t *testing.T) {
	var said strings.Builder
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&said, nil)))
	t.Cleanup(func() { slog.SetDefault(before) })

	synctest.Test(t, func(t *testing.T) {
		secrets, records := &syncedSecrets{}, &countedRecords{}
		start := &gatewayStart{
			secrets:   secrets,
			addresses: &app.SiteAddresses{Service: noSites{}},
			gateway:   neverThere{},
			usage: app.NewLLMUsage(records, &secret.Ledger{}, func(context.Context) error { return nil },
				func(context.Context, []string) {}, slog.Default()),
		}
		ctx, cancel := context.WithCancel(t.Context())
		require.NoError(t, start.ServiceStartup(ctx, application.ServiceOptions{}))

		synctest.Wait()
		assert.Equal(t, int32(1), secrets.synced.Load(), "the set-up went on at once")
		time.Sleep(2 * gatewayWait)
		assert.Zero(t, records.asked.Load())

		cancel()
		require.NoError(t, start.ServiceShutdown())
	})
	assert.Empty(t, said.String())
}

func TestOnlyWhile(t *testing.T) {
	ran, held := 0, false
	run := func(context.Context) error { ran++; return nil }

	require.NoError(t, onlyWhile(func() bool { return held }, run)(t.Context()))
	assert.Zero(t, ran)
	held = true
	require.NoError(t, onlyWhile(func() bool { return held }, run)(t.Context()))
	require.NoError(t, onlyWhile(nil, run)(t.Context()))
	assert.Equal(t, 2, ran)
}
