package app

import (
	"context"
	"errors"
	"fmt"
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

// Unattended says whether a bot may be run with nobody having pressed
// anything (ADR-0377). place.Client is it.
type Unattended interface {
	RunsUnattended(ctx context.Context, bot string) (bool, error)
}

// MeetingWakes wakes, while the app runs, each bot of this PC that a
// meeting of the personal Cowork names when the meeting starts, by a
// chat from the owner as an automation's firing is (ADR-0295), where
// the bot's engine runs on an API key when it starts (ADR-0377). A
// meeting that started while the app was closed wakes nobody late, and
// nothing is kept of what was woken: the sweeps follow each other.
type MeetingWakes struct {
	meetings     Meetings
	chats        bottool.Chatter
	participants bottool.Participants
	runs         Unattended
	now          func() time.Time
	sleep        place.Sleep
	since        time.Time
}

// NewMeetingWakes returns the MeetingWakes over the personal Cowork's
// pages, which wakes the meetings that start from now on.
func NewMeetingWakes(
	meetings Meetings, chats bottool.Chatter, participants bottool.Participants, runs Unattended,
	now func() time.Time, sleep place.Sleep,
) *MeetingWakes {
	return &MeetingWakes{
		meetings: meetings, chats: chats, participants: participants, runs: runs, now: now, sleep: sleep, since: now(),
	}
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
// names. A bot whose sign-in cannot be read is not woken, and the
// error is answered once the others are.
func (m *MeetingWakes) Sweep(ctx context.Context) error {
	now := m.now()
	meetings, err := m.meetings.Meetings(ctx)
	if err != nil {
		return err
	}
	var unread []error
	for _, mt := range meetings {
		if !mt.Starts.After(m.since) || mt.Starts.After(now) {
			continue
		}
		var wakes []document.Wake
		for _, who := range mt.Calls {
			runs, err := m.runs.RunsUnattended(ctx, who)
			if err != nil {
				unread = append(unread, fmt.Errorf("read the sign-in of %s: %w", who, err))
			}
			if runs {
				wakes = append(wakes, document.Wake{Who: who, Reason: document.WakeStarts})
			}
		}
		bottool.WakePersonal(ctx, m.chats, m.participants, participant.OwnerID, "", document.Node{
			ID: mt.ID, Name: mt.Title, Path: mt.Path, Type: document.NodeSchedule,
		}, wakes)
	}
	m.since = now
	return errors.Join(unread...)
}
