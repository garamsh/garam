package app

import (
	"context"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/disk"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// meetingEvery is how often the personal Cowork's meetings are looked
// at for one that started.
const meetingEvery = 30 * time.Second

// Meetings reads the meetings of the personal Cowork by their pages.
type Meetings interface {
	Meetings(ctx context.Context) ([]disk.Meeting, error)
}

// MeetingWakes wakes, while the app runs, each bot of this PC that a
// meeting of the personal Cowork names when the meeting starts, by a
// chat from the owner as an automation's firing is (ADR-0295). A
// meeting that started while the app was closed wakes nobody late, and
// nothing is kept of what was woken: the sweeps follow each other.
type MeetingWakes struct {
	meetings     Meetings
	chats        bottool.Chatter
	participants bottool.Participants
	now          func() time.Time
	sleep        place.Sleep
	since        time.Time
}

// NewMeetingWakes returns the MeetingWakes over the personal Cowork's
// pages, which wakes the meetings that start from now on.
func NewMeetingWakes(
	meetings Meetings, chats bottool.Chatter, participants bottool.Participants, now func() time.Time, sleep place.Sleep,
) *MeetingWakes {
	return &MeetingWakes{meetings: meetings, chats: chats, participants: participants, now: now, sleep: sleep, since: now()}
}

// Run sweeps every meetingEvery until ctx ends.
func (m *MeetingWakes) Run(ctx context.Context, failed func(error)) {
	for m.sleep(ctx, meetingEvery) == nil {
		if err := m.Sweep(ctx); err != nil && ctx.Err() == nil {
			failed(err)
		}
	}
}

// Sweep wakes whom each meeting that started since the last sweep
// names.
func (m *MeetingWakes) Sweep(ctx context.Context) error {
	now := m.now()
	meetings, err := m.meetings.Meetings(ctx)
	if err != nil {
		return err
	}
	for _, mt := range meetings {
		if !mt.Starts.After(m.since) || mt.Starts.After(now) {
			continue
		}
		var wakes []document.Wake
		for _, who := range mt.Calls {
			wakes = append(wakes, document.Wake{Who: who, Reason: document.WakeStarts})
		}
		bottool.WakePersonal(ctx, m.chats, m.participants, participant.OwnerID, "", document.Node{
			ID: mt.ID, Name: mt.Title, Path: mt.Path, Type: document.NodeSchedule,
		}, wakes)
	}
	m.since = now
	return nil
}
