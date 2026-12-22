package app_test

import (
	"context"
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

func ptr[T any](v T) *T { return &v }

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

// TestCoworkService_AnOwnersWriteWakesTheBotsItNewlyNames holds that a
// node the owner writes wakes, by a chat from the owner, each bot it
// newly mentions or names, once.
func TestCoworkService_AnOwnersWriteWakesTheBotsItNewlyNames(t *testing.T) {
	store, err := disk.Open(t.Context(), filepath.Join(t.TempDir(), "cowork"), &pagetest.Keyring{}, time.Now)
	require.NoError(t, err)
	sent := &chats{}
	s := app.WakingBots(app.NewCoworkService(store, disk.OpenPins(filepath.Join(t.TempDir(), "pins.json")), func(string, any) {}),
		sent, mira{})

	n, err := s.CreateCoworkNode(t.Context(), document.NodeDraft{Name: "Plan", Body: ptr("for [@Mira](person:mira)")})
	require.NoError(t, err)
	require.Len(t, sent.sent, 1)
	assert.Equal(t, message.Draft{
		Kind: message.KindChat, Sender: participant.OwnerID, Recipient: "mira",
		Body: `You are mentioned in "Plan" (Plan), Cowork node ` + n.ID + ".",
	}, sent.sent[0])
	_, err = s.ChangeCoworkNode(t.Context(), n.ID, document.NodeChange{Body: ptr("still [@Mira](person:mira)"), Version: 1})
	require.NoError(t, err)
	assert.Len(t, sent.sent, 1, "a bot already mentioned is not woken again")
}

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
	wakes := app.NewMeetingWakes(store, sent, mira{}, func() time.Time { return now }, nil)
	require.NoError(t, wakes.Sweep(t.Context()))
	assert.Empty(t, sent.sent, "nothing started since the app opened")

	now = at.Add(2 * time.Minute)
	require.NoError(t, wakes.Sweep(t.Context()))
	require.Len(t, sent.sent, 1)
	assert.Equal(t, participant.OwnerID, sent.sent[0].Sender)
	assert.Equal(t, "mira", sent.sent[0].Recipient)
	assert.Contains(t, sent.sent[0].Body, `The meeting "Standup"`)

	now = at.Add(3 * time.Minute)
	require.NoError(t, wakes.Sweep(t.Context()))
	assert.Len(t, sent.sent, 1, "a meeting wakes once")
}
