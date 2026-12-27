package app_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/document/disk"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
	secretkeyring "github.com/garamsh/garam/garam-desktop/internal/secret/keyring"
	"github.com/garamsh/garam/garam-desktop/internal/secretservice"
	"github.com/garamsh/garam/garam-desktop/internal/secretservice/secretservicetest"
)

// lockedCowork is a Cowork with one page on the disk, opened over the
// real keyring while it is locked.
func lockedCowork(t *testing.T, fake *secretservicetest.Fake) (*app.CoworkPageService, *[]string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "cowork")
	before, err := disk.Open(t.Context(), dir, secretkeyring.Keyring{}, time.Now)
	require.NoError(t, err)
	_, err = before.CreatePage(t.Context(), "owner", "", "")
	require.NoError(t, err)
	fake.Lock()
	store, err := disk.Open(t.Context(), dir, secretkeyring.Keyring{}, time.Now)
	require.NoError(t, err)
	told := &[]string{}
	nodes := app.NewCoworkService(store, disk.OpenPins(disk.PinsPath(dir)), func(event string, data any) {
		*told = append(*told, event)
	})
	pages := app.WithKeyringAsk(app.NewCoworkPageService(store, nil, nodes, nil, &marks{}), secretkeyring.Keyring{}.Unlock)
	require.Equal(t, "cowork.locked", pages.Notices().Locked)
	return pages, told
}

// ticks runs each step before one reading of the watch, then ends it.
func ticks(steps ...func()) func(context.Context, time.Duration) error {
	return func(context.Context, time.Duration) error {
		if len(steps) == 0 {
			return context.Canceled
		}
		steps[0]()
		steps = steps[1:]
		return nil
	}
}

func TestWhenUnlocked_OpensTheCoworkUnlockedOutsideTheAppAndAsksNobody(t *testing.T) {
	fake := secretservicetest.Start(t)
	pages, told := lockedCowork(t, fake)

	app.WhenUnlocked(t.Context(), secretservice.Locked, ticks(func() {}, func() {}, fake.Open), time.Second,
		app.CoworkWaiter(pages))

	assert.Empty(t, pages.Notices().Locked)
	listed, err := pages.Pages(t.Context(), "", false)
	require.NoError(t, err)
	assert.NotEmpty(t, listed)
	assert.Equal(t, []string{app.CoworkChanged}, *told)
	assert.Zero(t, fake.Unlocks())
}

func TestCoworkPageService_UnlockAsksOnceMoreAfterADismissedPrompt(t *testing.T) {
	fake := secretservicetest.Start(t)
	pages, _ := lockedCowork(t, fake)

	fake.Answer(false)
	require.Error(t, pages.Unlock(t.Context()))
	app.WhenUnlocked(t.Context(), secretservice.Locked, ticks(func() {}, func() {}), time.Second,
		app.CoworkWaiter(pages))
	require.Equal(t, 1, fake.Unlocks(), "the watch asks nobody")
	require.Equal(t, "cowork.locked", pages.Notices().Locked)

	fake.Answer(true)
	require.NoError(t, pages.Unlock(t.Context()))

	assert.Equal(t, 2, fake.Unlocks())
	assert.Empty(t, pages.Notices().Locked)
}

func TestWhenUnlocked_ResumesWorkThatBeganToWaitAfterAnEarlierUnlock(t *testing.T) {
	waits, resumed, shut := true, 0, false
	waiter := app.Waiter{
		Waits:  func() bool { return waits },
		Resume: func(context.Context) error { resumed++; waits = false; return nil },
	}

	app.WhenUnlocked(t.Context(), func() (bool, error) { return shut, nil },
		ticks(func() {}, func() {}, func() { waits = true }), time.Second, waiter)

	assert.Equal(t, 2, resumed)
}

func TestWhenUnlocked_EndsWhereThereIsNoSecretService(t *testing.T) {
	secretservicetest.Bus(t)
	reads, sleeps := 0, 0

	app.WhenUnlocked(t.Context(), func() (bool, error) {
		reads++
		return secretservice.Locked()
	}, func(context.Context, time.Duration) error {
		sleeps++
		if sleeps > 3 {
			return context.Canceled
		}
		return nil
	}, time.Second, app.Waiter{Waits: func() bool { return true }, Resume: func(context.Context) error { return nil }})

	assert.Equal(t, 1, reads)
	assert.Equal(t, 1, sleeps)
}

// heldGateway is secrets whose gateway a locked keyring held back.
type heldGateway struct {
	secret.Service
	synced int
}

func (h *heldGateway) GatewayWaits() bool { return h.synced == 0 }

func (h *heldGateway) SyncGateway(context.Context) error {
	h.synced++
	return nil
}

func TestWhenUnlocked_BringsTheGatewayInStepOnceTheKeyringIsUnlocked(t *testing.T) {
	fake := secretservicetest.Start(t)
	fake.Lock()
	secrets := &heldGateway{}

	app.WhenUnlocked(t.Context(), secretservice.Locked, ticks(func() {}, fake.Open, func() {}), time.Second,
		app.GatewayWaiter(secrets))

	assert.Equal(t, 1, secrets.synced)
	assert.Zero(t, fake.Unlocks())
}
