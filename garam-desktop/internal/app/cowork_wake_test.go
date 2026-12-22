package app_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/document/page/pagetest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/disk"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// chats records the chats sent.
type chats struct{ sent []message.Draft }

func (c *chats) Send(_ context.Context, d message.Draft) (message.Message, error) {
	c.sent = append(c.sent, d)
	return message.Message{State: message.StateSent}, nil
}

// mira is a hub of the owner and the bot mira.
type mira struct{}

func (mira) List(context.Context) ([]participant.Participant, error) {
	return []participant.Participant{
		{ID: participant.OwnerID, Kind: participant.KindPerson}, {ID: "mira", Kind: participant.KindBot},
	}, nil
}

// meetingsDrawer makes a drawer whose meetings start at When and name
// Who.
func meetingsDrawer(t *testing.T, s *app.CoworkService) {
	t.Helper()
	_, err := s.CreateCoworkNode(t.Context(), document.NodeDraft{Name: "Meetings", Type: document.NodeDrawer, Drawer: &document.Drawer{
		DefaultType: document.NodeSchedule, View: document.ViewList,
		Fields: []document.Field{{Name: "When", Kind: document.FieldDate}, {Name: "Who", Kind: document.FieldPerson}},
	}})
	require.NoError(t, err)
}

// apiKeys are the bots whose engine runs on an API key.
type apiKeys map[string]bool

func (k apiKeys) RunsUnattended(_ context.Context, bot string) (bool, error) { return k[bot], nil }

// TestMeetingWakes_WakesWhomAMeetingNamesOnceWhenItStarts holds that a
// sweep wakes the bots a meeting names when its start has come since
// the sweep before, and none for a meeting that started earlier.
func TestMeetingWakes_WakesWhomAMeetingNamesOnceWhenItStarts(t *testing.T) {
	store, err := disk.Open(t.Context(), filepath.Join(t.TempDir(), "cowork"), &pagetest.Keyring{}, time.Now)
	require.NoError(t, err)
	s := app.NewCoworkService(store, disk.OpenPins(filepath.Join(t.TempDir(), "pins.json")), func(string, any) {})
	meetingsDrawer(t, s)
	at := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	for name, when := range map[string]time.Time{"Standup": at.Add(time.Minute), "Earlier": at.Add(-time.Minute)} {
		_, err := s.CreateCoworkNode(t.Context(), document.NodeDraft{Parent: "Meetings", Name: name,
			Schedule: &document.Schedule{Start: when, Attendees: []string{"mira"}}})
		require.NoError(t, err)
	}

	sent := &chats{}
	now := at
	wakes := app.NewMeetingWakes(store, sent, mira{}, apiKeys{"mira": true}, func() time.Time { return now }, nil)
	require.NoError(t, wakes.Sweep(t.Context()))
	assert.Empty(t, sent.sent, "nothing started since the app opened")

	now = at.Add(2 * time.Minute)
	require.NoError(t, wakes.Sweep(t.Context()))
	require.Len(t, sent.sent, 1)
	assert.Equal(t, participant.OwnerID, sent.sent[0].Sender)
	assert.Equal(t, "mira", sent.sent[0].Recipient)
	assert.Contains(t, sent.sent[0].Body, `The meeting "Standup"`)
	assert.False(t, sent.sent[0].Own, "the hub sent it, and the owner did not write it")
	assert.False(t, sent.sent[0].ForOrganization, "a meeting of the owner's is no organization's work")

	now = at.Add(3 * time.Minute)
	require.NoError(t, wakes.Sweep(t.Context()))
	assert.Len(t, sent.sent, 1, "a meeting wakes once")
}

// TestMeetingWakes_JudgesABotsSignInWhenTheMeetingStarts holds that a
// meeting wakes no bot that does not run on an API key, and that one
// whose sign-in changed is judged by the new one at the next start.
func TestMeetingWakes_JudgesABotsSignInWhenTheMeetingStarts(t *testing.T) {
	store, err := disk.Open(t.Context(), filepath.Join(t.TempDir(), "cowork"), &pagetest.Keyring{}, time.Now)
	require.NoError(t, err)
	s := app.NewCoworkService(store, disk.OpenPins(filepath.Join(t.TempDir(), "pins.json")), func(string, any) {})
	meetingsDrawer(t, s)
	at := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	for name, when := range map[string]time.Time{"First": at.Add(time.Minute), "Second": at.Add(3 * time.Minute)} {
		_, err := s.CreateCoworkNode(t.Context(), document.NodeDraft{Parent: "Meetings", Name: name,
			Schedule: &document.Schedule{Start: when, Attendees: []string{"mira"}}})
		require.NoError(t, err)
	}
	keys := apiKeys{}
	sent := &chats{}
	now := at
	wakes := app.NewMeetingWakes(store, sent, mira{}, keys, func() time.Time { return now }, nil)

	now = at.Add(2 * time.Minute)
	require.NoError(t, wakes.Sweep(t.Context()))
	assert.Empty(t, sent.sent)

	keys["mira"] = true
	now = at.Add(4 * time.Minute)
	require.NoError(t, wakes.Sweep(t.Context()))
	require.Len(t, sent.sent, 1)
	assert.Contains(t, sent.sent[0].Body, `The meeting "Second"`)
}

// failingOnce is a hub whose bots cannot be read the first time.
type failingOnce struct {
	mira
	failed bool
}

func (f *failingOnce) List(ctx context.Context) ([]participant.Participant, error) {
	if !f.failed {
		f.failed = true
		return nil, errors.New("the hub is busy")
	}
	return f.mira.List(ctx)
}

// TestMeetingWakes_WakesTheBotsAloneAndLosesNoMeetingToAFailedRead holds
// that a meeting sends the owner and a name nobody has no chat, and that
// one that started while the bots could not be read wakes them at the
// next sweep.
func TestMeetingWakes_WakesTheBotsAloneAndLosesNoMeetingToAFailedRead(t *testing.T) {
	store, err := disk.Open(t.Context(), filepath.Join(t.TempDir(), "cowork"), &pagetest.Keyring{}, time.Now)
	require.NoError(t, err)
	s := app.NewCoworkService(store, disk.OpenPins(filepath.Join(t.TempDir(), "pins.json")), func(string, any) {})
	meetingsDrawer(t, s)
	at := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	_, err = s.CreateCoworkNode(t.Context(), document.NodeDraft{Parent: "Meetings", Name: "Standup",
		Schedule: &document.Schedule{Start: at.Add(time.Minute), Attendees: []string{participant.OwnerID, "mira", "gone"}}})
	require.NoError(t, err)
	sent := &chats{}
	now := at
	everyone := apiKeys{participant.OwnerID: true, "mira": true, "gone": true}
	wakes := app.NewMeetingWakes(store, sent, &failingOnce{}, everyone, func() time.Time { return now }, nil)

	now = at.Add(2 * time.Minute)
	require.Error(t, wakes.Sweep(t.Context()))
	assert.Empty(t, sent.sent)
	now = at.Add(3 * time.Minute)
	require.NoError(t, wakes.Sweep(t.Context()))
	require.Len(t, sent.sent, 1)
	assert.Equal(t, "mira", sent.sent[0].Recipient)
}
