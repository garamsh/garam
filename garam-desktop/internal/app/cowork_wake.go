package app

import (
	"context"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// meetingEvery is how often the personal Cowork's meetings are looked
// at for one that started.
const meetingEvery = 30 * time.Second

// MeetingWakes wakes, while the app runs, each bot of this PC that a
// meeting of the personal Cowork names when the meeting starts, by a
// chat from the owner as an automation's firing is (ADR-0295). A
// meeting that started while the app was closed wakes nobody late, and
// nothing is kept of what was woken: the sweeps follow each other.
type MeetingWakes struct {
	nodes        document.NodeStore
	chats        bottool.Chatter
	participants bottool.Participants
	now          func() time.Time
	sleep        place.Sleep
	since        time.Time
}

// NewMeetingWakes returns the MeetingWakes over the personal Cowork
// nodes, which wakes the meetings that start from now on.
func NewMeetingWakes(
	nodes document.NodeStore, chats bottool.Chatter, participants bottool.Participants, now func() time.Time, sleep place.Sleep,
) *MeetingWakes {
	return &MeetingWakes{nodes: nodes, chats: chats, participants: participants, now: now, sleep: sleep, since: now()}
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
	tree, err := m.nodes.Tree(ctx)
	if err != nil {
		return err
	}
	for _, n := range tree {
		at, ok := document.Starts(n)
		if !ok || !at.After(m.since) || at.After(now) {
			continue
		}
		var wakes []document.Wake
		for _, who := range document.Named(n.Properties) {
			wakes = append(wakes, document.Wake{Who: who, Reason: document.WakeStarts})
		}
		bottool.WakePersonal(ctx, m.chats, m.participants, participant.OwnerID, "", n, wakes)
	}
	m.since = now
	return nil
}
