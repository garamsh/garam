package app

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// heldSides is a daemon's side Bots and what was asked of it.
type heldSides struct {
	sides []place.Side
	did   []string
	// running are those not stopped, and files what each folder holds.
	running map[string]bool
	files   map[string]place.WorkerFiles
}

func (h *heldSides) Sides(context.Context) ([]place.Side, error) {
	return append([]place.Side(nil), h.sides...), nil
}

func (h *heldSides) Describe(_ context.Context, name string) (place.Described, error) {
	if name != "scout" && !slices.ContainsFunc(h.sides, func(s place.Side) bool { return s.Name == name }) {
		return place.Described{}, place.ErrNotFound
	}
	return place.Described{Stopped: !h.running[name]}, nil
}

func (h *heldSides) Unsaved(_ context.Context, name string) (place.WorkerFiles, error) {
	files, looked := h.files[name]
	if !looked {
		return place.WorkerFiles{}, errors.New("the folder cannot be looked at")
	}
	return files, nil
}

func (h *heldSides) StopSide(_ context.Context, name string) (place.Described, error) {
	h.did = append(h.did, "stop "+name)
	return place.Described{}, nil
}

func (h *heldSides) DeleteSideWith(_ context.Context, name string, r place.FolderRemoval) error {
	if !r.Permanent {
		return place.ErrTrashUnavailable
	}
	h.did = append(h.did, "delete "+name)
	return nil
}

// A side Bot that no record has is the owner's to see, stop and delete,
// and one that a record has, of a worker or of a chat, is neither shown
// nor touched.
func TestUnknownSides_AreThoseNoRecordHas(t *testing.T) {
	daemon := &heldSides{sides: []place.Side{
		{Name: "chat", Of: "scout", Kind: place.SideChat},
		{Name: "errand", Of: "scout", Kind: place.SideErrand},
		{Name: "lost", Of: "scout", Kind: place.SideWorker},
		{Name: "worker", Of: "scout", Kind: place.SideWorker},
	}, running: map[string]bool{"lost": true}}
	s := NewUnknownSideService(daemon,
		func(context.Context) ([]string, error) { return []string{"worker"}, nil },
		func(context.Context) ([]string, error) { return []string{"chat"}, nil })

	unknown, err := s.UnknownSides(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []UnknownSide{{
		Name: "lost", Bot: "scout", Running: true, Kind: "worker", Files: SideFilesUnknown,
	}}, unknown)

	for _, name := range []string{"worker", "chat", "errand", "scout"} {
		assert.ErrorIs(t, s.StopUnknownSide(t.Context(), name), ErrSideKnown, name)
		_, err := s.DeleteUnknownSide(t.Context(), name, true)
		assert.ErrorIs(t, err, ErrSideKnown, name)
	}
	assert.Empty(t, daemon.did)

	require.NoError(t, s.StopUnknownSide(t.Context(), "lost"))
	answer, err := s.DeleteUnknownSide(t.Context(), "lost", false)
	require.NoError(t, err)
	assert.True(t, answer.TrashUnavailable)
	_, err = s.DeleteUnknownSide(t.Context(), "lost", true)
	require.NoError(t, err)
	assert.Equal(t, []string{"stop lost", "delete lost"}, daemon.did)
}

func TestUnknownSides_SayWhatTheFolderOfAStoppedOneHolds(t *testing.T) {
	daemon := &heldSides{
		sides: []place.Side{
			{Name: "empty", Of: "scout", Kind: place.SideChat},
			{Name: "files", Of: "scout", Kind: place.SideWorker},
			{Name: "unpushed", Of: "scout", Kind: place.SideWorker},
			{Name: "unproved", Of: "scout", Kind: place.SideWorker},
			{Name: "unread", Of: "scout", Kind: place.SideWorker},
		},
		files: map[string]place.WorkerFiles{
			"empty": {Proved: true},
			"files": {Proved: true, Files: []string{"notes"}},
			"unpushed": {Proved: true, Repositories: []v1alpha1.UnsavedRepository{
				{Path: "r", Reasons: []string{"a commit on no remote"}},
			}},
			"unproved": {},
		},
	}

	unknown, err := NewUnknownSideService(daemon).UnknownSides(t.Context())

	require.NoError(t, err)
	files := map[string]SideFiles{}
	for _, side := range unknown {
		files[side.Name] = side.Files
	}
	assert.Equal(t, map[string]SideFiles{
		"empty": SideFilesSaved, "files": SideFilesUnsaved, "unpushed": SideFilesUnsaved,
		"unproved": SideFilesUnsaved, "unread": SideFilesUnknown,
	}, files)
}

// One deleted meanwhile, as from another window, is not one the app knows.
func TestUnknownSides_OneTheDaemonNoLongerHoldsIsGone(t *testing.T) {
	daemon := &heldSides{}
	s := NewUnknownSideService(daemon)

	assert.ErrorIs(t, s.StopUnknownSide(t.Context(), "lost"), place.ErrNotFound)
	answer, err := s.DeleteUnknownSide(t.Context(), "lost", false)
	require.NoError(t, err)
	assert.Equal(t, LeftAnswer{}, answer)
	assert.Empty(t, daemon.did)
}

// A record that cannot be read may name any side Bot, so none is shown,
// stopped or deleted.
func TestUnknownSides_ARecordThatCannotBeReadLeavesEveryOne(t *testing.T) {
	daemon := &heldSides{sides: []place.Side{{Name: "lost", Of: "scout", Kind: place.SideWorker}}}
	off := errors.New("the records cannot be read")
	s := NewUnknownSideService(daemon,
		func(context.Context) ([]string, error) { return nil, off })

	unknown, err := s.UnknownSides(t.Context())
	assert.ErrorIs(t, err, off)
	assert.Empty(t, unknown)
	assert.ErrorIs(t, s.StopUnknownSide(t.Context(), "lost"), off)
	_, err = s.DeleteUnknownSide(t.Context(), "lost", true)
	assert.ErrorIs(t, err, off)
	assert.Empty(t, daemon.did)
}

func TestChatSides_NamesTheBotOfEachFurtherChat(t *testing.T) {
	bots := func(context.Context) ([]place.Bot, error) {
		return []place.Bot{{Name: "scout"}, {Name: "rest"}}, nil
	}
	off := errors.New("the chats cannot be read")
	var unread error
	records := ChatSides(bots, func(_ context.Context, bot string) ([]message.Chat, error) {
		return []message.Chat{{ID: bot, First: true}, {ID: "c", SideBot: "chat-" + bot}}, unread
	})

	names, err := records(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []string{"chat-scout", "chat-rest"}, names)

	unread = off
	_, err = records(t.Context())
	assert.ErrorIs(t, err, off, "a side bot is not unknown for want of a read")
}
