package app_test

import (
	"context"
	"encoding/hex"
	"fmt"
	"os"
	"testing"
	"time"

	format "github.com/garamsh/garam/lib/remote"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/remote"
	"github.com/garamsh/garam/lib/errorx"
)

// screened is the part of remote use the Devices screen calls.
type screened struct {
	remote.Service
	status  remote.Status
	way     format.Way
	removed format.Hash
	seen    format.Hash
	// approval is what Approval answers, and asked and typed what the
	// last answer to one named.
	approval *remote.Approval
	asked    format.RandomID
	typed    string
	err      error
	offered  bool
}

func (s *screened) Offered(context.Context) bool { return s.offered }

func (s *screened) Status(context.Context) (remote.Status, error) { return s.status, s.err }

func (s *screened) Approve(_ context.Context, _ format.Kind, way format.Way) (remote.Approval, error) {
	s.way = way
	return remote.Approval{Side: remote.SideListed, Way: way, Step: remote.StepOther, Code: "a code"}, s.err
}

func (s *screened) Remove(_ context.Context, id format.Hash) error {
	s.removed = id
	return s.err
}

func (s *screened) Told(_ context.Context, device format.Hash) error {
	s.seen = device
	return s.err
}

func TestRemoteScreen_OffersWhatTheServiceDoes(t *testing.T) {
	for _, offered := range []bool{true, false} {
		screen := app.NewRemoteScreenService(&screened{offered: offered})

		assert.Equal(t, offered, screen.Offered(t.Context()))
	}
}

// The page hears an event by a name that it writes out itself.
func TestRemoteEvents_AreHeardByTheirNames(t *testing.T) {
	raw, err := os.ReadFile("../../frontend/src/core/remote.ts")
	require.NoError(t, err)
	for _, event := range []string{app.RemoteAccountChanged, app.RemoteFarChanged} {
		assert.Contains(t, string(raw), `Events.On("`+event+`"`)
	}
}

func TestRemoteScreen_SaysWhoAllowedEachDevice(t *testing.T) {
	first, second := format.Hash{1}, format.Hash{2}
	added := time.UnixMilli(1000)
	screen := app.NewRemoteScreenService(&screened{status: remote.Status{
		Use: remote.Use{On: true},
		Devices: []remote.Listed{
			{ID: first, Name: "Studio", Kind: format.KindPC, Self: true, By: first, Added: added},
			{ID: second, Name: "Pocket", Kind: format.KindPhone, By: first, Added: added},
		},
	}})

	status, err := screen.Status(t.Context())

	require.NoError(t, err)
	assert.True(t, status.Listed)
	assert.Equal(t, "Studio", status.Name)
	require.Len(t, status.Devices, 2)
	assert.Empty(t, status.Devices[0].By, "the one that began the list allowed itself")
	assert.Equal(t, "Studio", status.Devices[1].By)
	assert.Equal(t, hex.EncodeToString(second[:]), status.Devices[1].ID)
}

func TestRemoteScreen_AddsAPhoneByACodeAndAPCByNumbers(t *testing.T) {
	service := &screened{}
	screen := app.NewRemoteScreenService(service)

	shown, err := screen.Add(t.Context(), "phone")
	require.NoError(t, err)
	assert.Equal(t, format.WayQR, service.way)
	require.NotEmpty(t, shown.QR)
	assert.Len(t, shown.QR[0], len(shown.QR))

	_, err = screen.Add(t.Context(), "pc")
	require.NoError(t, err)
	assert.Equal(t, format.WayNumbers, service.way)
}

func TestRemoteScreen_RemovesTheDeviceOfTheRow(t *testing.T) {
	service := &screened{}
	screen := app.NewRemoteScreenService(service)
	id := format.Hash{7, 7}

	require.NoError(t, screen.Remove(t.Context(), hex.EncodeToString(id[:])))
	assert.Equal(t, id, service.removed)
	assert.Error(t, screen.Remove(t.Context(), "07"))
}

func TestRemoteScreen_WordsTheErrorsItHasWordsFor(t *testing.T) {
	service := &screened{err: fmt.Errorf("asked: %w", remote.ErrNotConfirmed)}
	screen := app.NewRemoteScreenService(service)

	_, err := screen.Status(t.Context())
	code, _, _ := errorx.CodeOf(err)
	assert.Equal(t, "remote_not_confirmed", code)

	service.err = remote.ErrOff
	device := format.Hash{7}
	assert.NoError(t, screen.Seen(t.Context(), hex.EncodeToString(device[:])), "looking at the list of no device")
	assert.Equal(t, device, service.seen)
	assert.Error(t, screen.Seen(t.Context(), "07"), "no device's ID")
}

func (s *screened) TypeNumber(_ context.Context, id format.RandomID, number string) (remote.Approval, error) {
	s.asked, s.typed = id, number
	return remote.Approval{ID: id, Step: remote.StepConfirm}, s.err
}

func (s *screened) ConfirmApproval(_ context.Context, id format.RandomID) (remote.Approval, error) {
	s.asked = id
	return remote.Approval{ID: id, Step: remote.StepDone}, s.err
}

func (s *screened) Approval() *remote.Approval { return s.approval }

func TestRemoteScreen_AnswersTheApprovalItShowed(t *testing.T) {
	id := format.RandomID{3, 1}
	service := &screened{approval: &remote.Approval{
		ID: id, Side: remote.SideListed, Way: format.WayNumbers, Step: remote.StepNumber,
		Other: &format.Device{Name: "Laptop", Kind: format.KindPC, Role: format.RoleViewer},
	}}
	screen := app.NewRemoteScreenService(service)

	shown, err := screen.Approval(t.Context())
	require.NoError(t, err)
	assert.Equal(t, &app.RemoteOther{Name: "Laptop", Kind: "pc", Role: "viewer"}, shown.Other)

	typed, err := screen.TypeNumber(t.Context(), shown.ID, "482913")
	require.NoError(t, err)
	assert.Equal(t, id, service.asked)
	assert.Equal(t, "482913", service.typed)
	assert.Equal(t, "confirm", typed.Step)

	service.asked = format.RandomID{}
	done, err := screen.Confirm(t.Context(), shown.ID)
	require.NoError(t, err)
	assert.Equal(t, id, service.asked)
	assert.Equal(t, "done", done.Step)

	_, err = screen.Confirm(t.Context(), "3")
	assert.Error(t, err)
}

func TestRemoteScreen_SaysWhyAnApprovalEnded(t *testing.T) {
	for reason, ended := range map[string]remote.Approval{
		"number": {Err: format.ErrNumber},
		"tries":  {Err: format.ErrTries},
		"late":   {Err: format.ErrEnded, Ends: time.Now().Add(-time.Second)},
		"other":  {Err: format.ErrEnded, Ends: time.Now().Add(time.Minute)},
	} {
		ended.Step = remote.StepEnded
		screen := app.NewRemoteScreenService(&screened{approval: &ended})

		shown, err := screen.Approval(t.Context())

		require.NoError(t, err)
		assert.Equal(t, reason, shown.Reason)
	}
}

func TestRemoteScreen_WordsARefusedPasswordAndTooManyNumbers(t *testing.T) {
	for want, refused := range map[string]error{
		"remote_not_confirmed": remote.ErrNotConfirmed,
		"remote_tries":         format.ErrTries,
		"remote_signing":       remote.ErrSigning,
	} {
		service := &screened{err: refused}

		_, err := app.NewRemoteScreenService(service).Confirm(t.Context(), hex.EncodeToString(make([]byte, 16)))

		code, _, _ := errorx.CodeOf(err)
		assert.Equal(t, want, code)
	}
}
