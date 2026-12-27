package app_test

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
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
type chats struct {
	sent []message.Draft
	held message.StopSwitch
	// marked are the meetings' pages that are marked.
	marked []string
}

func (c *chats) ItemsMarked(_ context.Context, items []string) (message.Marks, error) {
	if slices.ContainsFunc(items, func(i string) bool { return slices.Contains(c.marked, i) }) {
		return message.MarkOutside, nil
	}
	return 0, nil
}

func (c *chats) StopSwitch(context.Context) (message.StopSwitch, error) { return c.held, nil }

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

// free is a barrier no bot is behind.
func free(context.Context, string) (string, error) { return "", nil }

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
	wakes := app.NewMeetingWakes(store, sent, mira{}, free, func() time.Time { return now }, nil)
	require.NoError(t, wakes.Sweep(t.Context()))
	assert.Empty(t, sent.sent, "nothing started since the app opened")

	now = at.Add(2 * time.Minute)
	require.NoError(t, wakes.Sweep(t.Context()))
	require.Len(t, sent.sent, 1)
	assert.Equal(t, participant.OwnerID, sent.sent[0].Sender)
	assert.Equal(t, "mira", sent.sent[0].Recipient)
	assert.Contains(t, sent.sent[0].Body, `The meeting "Standup"`)
	assert.NotContains(t, sent.sent[0].Body, "Meetings", "no drawer is named, which may be marked")
	assert.False(t, sent.sent[0].Own, "the hub sent it, and the owner did not write it")
	assert.False(t, sent.sent[0].ForOrganization, "a meeting of the owner's is no organization's work")
	assert.True(t, sent.sent[0].Wake, "it starts a woken turn")
	assert.Equal(t, "Standup", sent.sent[0].Woke.Meeting)
	assert.NotEmpty(t, sent.sent[0].Woke.Page, "what is judged again as the wake is given")
	assert.True(t, strings.HasPrefix(sent.sent[0].Body, "[From garam, not the owner] "))

	now = at.Add(3 * time.Minute)
	require.NoError(t, wakes.Sweep(t.Context()))
	assert.Len(t, sent.sent, 1, "a meeting wakes once")
}

// TestMeetingWakes_AMarkedMeetingWakesNobody holds ADR-0450 decision
// 25: a meeting whose page is marked is outside content, which wakes
// nobody.
func TestMeetingWakes_AMarkedMeetingWakesNobody(t *testing.T) {
	store, err := disk.Open(t.Context(), filepath.Join(t.TempDir(), "cowork"), &pagetest.Keyring{}, time.Now)
	require.NoError(t, err)
	s := app.NewCoworkService(store, disk.OpenPins(filepath.Join(t.TempDir(), "pins.json")), func(string, any) {})
	meetingsDrawer(t, s)
	at := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	made, err := s.CreateCoworkNode(t.Context(), document.NodeDraft{Parent: "Meetings", Name: "Heard",
		Schedule: &document.Schedule{Start: at.Add(time.Minute), Attendees: []string{"mira"}}})
	require.NoError(t, err)

	sent := &chats{marked: []string{made.ID}}
	now := at
	wakes := app.NewMeetingWakes(store, sent, mira{}, free, func() time.Time { return now }, nil)
	now = at.Add(2 * time.Minute)
	require.NoError(t, wakes.Sweep(t.Context()))

	assert.Empty(t, sent.sent)
}

// TestMeetingWakes_WakesNoRegisteredBot holds that a meeting does not
// wake a bot registered with an organization, and wakes one that runs
// without isolation.
func TestMeetingWakes_WakesNoRegisteredBot(t *testing.T) {
	at := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	for barrier, woken := range map[string]int{app.WakeRegistered: 0, app.WakeNotIsolated: 1} {
		store, err := disk.Open(t.Context(), filepath.Join(t.TempDir(), "cowork"), &pagetest.Keyring{}, time.Now)
		require.NoError(t, err)
		_, err = store.CreateNode(t.Context(), participant.OwnerID, document.NodeDraft{Name: "Standup", Type: document.NodeSchedule,
			Schedule: &document.Schedule{Start: at.Add(time.Minute), Attendees: []string{"mira"}}})
		require.NoError(t, err)
		sent := &chats{}
		now := at
		wakes := app.NewMeetingWakes(store, sent, mira{},
			func(context.Context, string) (string, error) { return barrier, nil },
			func() time.Time { return now }, nil)
		now = at.Add(2 * time.Minute)
		require.NoError(t, wakes.Sweep(t.Context()))

		assert.Len(t, sent.sent, woken, barrier)
	}
}

// TestMeetingWakes_WakesNobodyLate holds that a meeting that started
// over 10 minutes before a sweep wakes nobody, and that a title is cut
// to the length a sender's name is.
func TestMeetingWakes_WakesNobodyLate(t *testing.T) {
	at := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	store, err := disk.Open(t.Context(), filepath.Join(t.TempDir(), "cowork"), &pagetest.Keyring{}, time.Now)
	require.NoError(t, err)
	long := strings.Repeat("a", 80)
	for name, after := range map[string]time.Duration{"Slept through": time.Minute, long: 20 * time.Minute} {
		_, err = store.CreateNode(t.Context(), participant.OwnerID, document.NodeDraft{
			Name: name, Type: document.NodeSchedule,
			Schedule: &document.Schedule{Start: at.Add(after), Attendees: []string{"mira"}}})
		require.NoError(t, err)
	}
	sent := &chats{}
	now := at
	wakes := app.NewMeetingWakes(store, sent, mira{}, free, func() time.Time { return now }, nil)

	now = at.Add(25 * time.Minute)
	require.NoError(t, wakes.Sweep(t.Context()))

	require.Len(t, sent.sent, 1)
	assert.Equal(t, message.OneLine(long), sent.sent[0].Woke.Meeting)
	assert.NotContains(t, sent.sent[0].Body, long)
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
	wakes := app.NewMeetingWakes(store, sent, &failingOnce{}, free, func() time.Time { return now }, nil)

	now = at.Add(2 * time.Minute)
	require.Error(t, wakes.Sweep(t.Context()))
	assert.Empty(t, sent.sent)
	now = at.Add(3 * time.Minute)
	require.NoError(t, wakes.Sweep(t.Context()))
	require.Len(t, sent.sent, 1)
	assert.Equal(t, "mira", sent.sent[0].Recipient)
}

// TestMeetingWakes_WakesForTheOwnersMeetingsAlone holds that a meeting
// a bot made, or whose title or attendees a bot changed last, wakes
// nobody, and so does one whose writer is not known.
func TestMeetingWakes_WakesForTheOwnersMeetingsAlone(t *testing.T) {
	at := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	called := &document.Schedule{Start: at.Add(time.Minute), Attendees: []string{"mira", "bo"}}
	changed := &document.Schedule{Start: called.Start, Attendees: []string{"mira"}}
	title := "Renamed"
	for name, tt := range map[string]struct {
		author  string
		editor  string
		edit    document.NodeChange
		renames bool
		wakes   bool
	}{
		"the owner's":                          {author: participant.OwnerID, wakes: true},
		"the owner's, changed by the owner":    {author: participant.OwnerID, editor: participant.OwnerID, edit: document.NodeChange{Schedule: changed}, wakes: true},
		"a bot's":                              {author: "mira"},
		"a bot's, changed by the owner":        {author: "mira", editor: participant.OwnerID, edit: document.NodeChange{Schedule: changed}},
		"the owner's, attendees set by a bot":  {author: participant.OwnerID, editor: "bo", edit: document.NodeChange{Schedule: changed}},
		"the owner's, its title set by a bot":  {author: participant.OwnerID, editor: "bo", renames: true},
		"one whose writer nobody can tell now": {author: "garam"},
	} {
		t.Run(name, func(t *testing.T) {
			store, err := disk.Open(t.Context(), filepath.Join(t.TempDir(), "cowork"), &pagetest.Keyring{}, time.Now)
			require.NoError(t, err)
			n, err := store.CreateNode(t.Context(), tt.author, document.NodeDraft{Name: "Standup", Type: document.NodeSchedule, Schedule: called})
			require.NoError(t, err)
			switch {
			case tt.renames:
				_, err = store.ChangePage(t.Context(), tt.editor, n.ID, document.CoworkPageEdit{Title: &title, Version: n.Version})
			case tt.editor != "":
				tt.edit.Version = n.Version
				_, err = store.ChangeNode(t.Context(), tt.editor, n.ID, tt.edit)
			}
			require.NoError(t, err)

			sent := &chats{}
			now := at
			wakes := app.NewMeetingWakes(store, sent, mira{}, free, func() time.Time { return now }, nil)
			now = at.Add(2 * time.Minute)
			require.NoError(t, wakes.Sweep(t.Context()))

			assert.Equal(t, tt.wakes, len(sent.sent) == 1)
		})
	}
}

// TestMeetingWakes_WakesNobodyForAMeetingTheStopSwitchHeld holds that a
// meeting that started while the owner's switch was on wakes nobody
// once it is off, and one that starts after it does.
func TestMeetingWakes_WakesNobodyForAMeetingTheStopSwitchHeld(t *testing.T) {
	store, err := disk.Open(t.Context(), filepath.Join(t.TempDir(), "cowork"), &pagetest.Keyring{}, time.Now)
	require.NoError(t, err)
	s := app.NewCoworkService(store, disk.OpenPins(filepath.Join(t.TempDir(), "pins.json")), func(string, any) {})
	meetingsDrawer(t, s)
	at := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	for name, when := range map[string]time.Time{"Held": at.Add(time.Minute), "Later": at.Add(5 * time.Minute)} {
		_, err := s.CreateCoworkNode(t.Context(), document.NodeDraft{Parent: "Meetings", Name: name,
			Schedule: &document.Schedule{Start: when, Attendees: []string{"mira"}}})
		require.NoError(t, err)
	}
	sent := &chats{held: message.StopSwitch{On: true}}
	now := at
	wakes := app.NewMeetingWakes(store, sent, mira{}, free, func() time.Time { return now }, nil)

	now = at.Add(2 * time.Minute)
	require.NoError(t, wakes.Sweep(t.Context()))
	sent.held = message.StopSwitch{ReleasedAt: at.Add(3 * time.Minute)}
	now = at.Add(4 * time.Minute)
	require.NoError(t, wakes.Sweep(t.Context()))
	assert.Empty(t, sent.sent)

	now = at.Add(6 * time.Minute)
	require.NoError(t, wakes.Sweep(t.Context()))
	require.Len(t, sent.sent, 1)
	assert.Contains(t, sent.sent[0].Body, `The meeting "Later"`)
	assert.True(t, sent.sent[0].ByItself, "the switch reaches it")
}
