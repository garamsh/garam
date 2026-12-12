package app_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/lib/errorx"
)

var (
	chat    = app.Notification{ID: "m1", Chat: "tester", Title: "tester wrote to you"}
	handOff = app.Notification{ID: "m2", Item: "i1", Title: "tester handed you a task"}
	fault   = app.Notification{Bot: "tester", Title: "tester stopped responding"}
)

// kept is an account's store of the settings.
type kept struct {
	value account.Notifications
	err   error
}

func (k *kept) read(context.Context) (account.Notifications, error) { return k.value, k.err }

func (k *kept) save(_ context.Context, kind account.NotificationKind, on bool) (account.Notifications, error) {
	if k.err != nil {
		return account.Notifications{}, k.err
	}
	switch kind {
	case account.KindChats:
		k.value.Chats = on
	case account.KindHandOffs:
		k.value.HandOffs = on
	case account.KindFaults:
		k.value.Faults = on
	}
	return k.value, nil
}

func gateOver(k *kept) *app.NotifyGate { return app.NewNotifyGate(k.read, k.save) }

func TestNotifyGate_RaisesEveryKindUntilTheAccountAnswers(t *testing.T) {
	g := gateOver(&kept{err: errorx.New(errorx.KindUnauthenticated, "not signed in")})

	assert.Error(t, g.Refresh(t.Context()))

	assert.True(t, g.Allows(chat))
	assert.True(t, g.Allows(handOff))
	assert.True(t, g.Allows(fault))
}

func TestNotifyGate_RaisesOnlyWhatTheAccountSays(t *testing.T) {
	g := gateOver(&kept{value: account.Notifications{Chats: false, HandOffs: true, Faults: false}})

	require.NoError(t, g.Refresh(t.Context()))

	assert.False(t, g.Allows(chat))
	assert.True(t, g.Allows(handOff))
	assert.False(t, g.Allows(fault))
}

func TestNotifyGate_HonoursASettingFromTheMomentItIsKept(t *testing.T) {
	k := &kept{value: account.Notifications{HandOffs: true}}
	g := gateOver(k)

	got, err := g.Set(t.Context(), account.KindChats, false)

	require.NoError(t, err)
	assert.Equal(t, account.Notifications{HandOffs: true}, got)
	assert.Equal(t, got, k.value, "kept with the account")
	assert.False(t, g.Allows(chat))
	assert.True(t, g.Allows(handOff))
}

func TestNotifyGate_KeepsWhatItHeldWhenTheAccountRefuses(t *testing.T) {
	k := &kept{value: account.Notifications{Chats: true}}
	g := gateOver(k)
	require.NoError(t, g.Refresh(t.Context()))
	k.err = errors.New("down")

	_, err := g.Set(t.Context(), account.KindChats, false)

	require.Error(t, err)
	assert.True(t, g.Allows(chat), "a setting that was not kept is not honoured")
}

func TestNotifyGate_FollowsAChangeMadeOnAnotherComputer(t *testing.T) {
	k := &kept{value: account.Notifications{Chats: true, HandOffs: true, Faults: true}}
	g := gateOver(k)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var passes int
	sleep := func(ctx context.Context, d time.Duration) error {
		passes++
		if passes == 1 {
			k.value = account.Notifications{}
		}
		if passes == 3 {
			cancel()
		}
		return ctx.Err()
	}

	g.Run(ctx, sleep, func(err error) { t.Error(err) })

	assert.False(t, g.Allows(chat))
}

func TestNotifyGate_DoesNotReportAPersonWhoIsNotSignedIn(t *testing.T) {
	g := gateOver(&kept{err: errorx.New(errorx.KindUnauthenticated, "not signed in")})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	passes := 0
	sleep := func(ctx context.Context, _ time.Duration) error {
		if passes++; passes == 2 {
			cancel()
		}
		return ctx.Err()
	}

	g.Run(ctx, sleep, func(err error) { t.Error(err) })
}

func TestNotifyGate_ForgetsAPersonWhoSignedOut(t *testing.T) {
	k := &kept{value: account.Notifications{}}
	g := gateOver(k)
	require.NoError(t, g.Refresh(t.Context()))
	require.False(t, g.Allows(chat))

	g.Reset()

	assert.True(t, g.Allows(chat), "the next person starts with every kind raised")
}

func TestNotifyGate_ForgetsWhatTheSessionNoLongerReaches(t *testing.T) {
	k := &kept{value: account.Notifications{}}
	g := gateOver(k)
	require.NoError(t, g.Refresh(t.Context()))
	k.err = errorx.New(errorx.KindUnauthenticated, "session ended")

	assert.Error(t, g.Refresh(t.Context()))

	assert.True(t, g.Allows(chat))
}

func TestNotifyGate_RaisesAStopOfAnOrganizationsBotsAsAFault(t *testing.T) {
	stopped := app.Notification{ID: "usage-stopped-acme", Title: "Acme bots stopped"}
	on := gateOver(&kept{value: account.Notifications{Faults: true}})
	off := gateOver(&kept{value: account.Notifications{Chats: true, HandOffs: true}})
	require.NoError(t, on.Refresh(t.Context()))
	require.NoError(t, off.Refresh(t.Context()))

	assert.True(t, on.Allows(stopped))
	assert.False(t, off.Allows(stopped))
}
