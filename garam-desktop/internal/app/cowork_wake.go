package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/document/disk"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// meetingEvery is how often the personal Cowork's meetings are looked
// at for one that started.
const meetingEvery = 30 * time.Second

// meetingLate is how long after its start a meeting still wakes, as when
// the PC slept through it.
const meetingLate = 10 * time.Minute

// Meetings reads the meetings of the personal Cowork by their pages.
type Meetings interface {
	Meetings(ctx context.Context) ([]disk.Meeting, error)
}

// Chatter sends the chat that wakes a bot. message.Service is it.
type Chatter interface {
	Send(ctx context.Context, d message.Draft) (message.Message, error)
	// StopSwitch answers the owner's switch over what starts by itself.
	StopSwitch(ctx context.Context) (message.StopSwitch, error)
	// ItemsMarked answers whether a meeting's page is marked.
	ItemsMarked(ctx context.Context, items []string) (message.Marks, error)
}

// MeetingWakes wakes, while the app runs, each bot of this PC that a
// meeting of the personal Cowork names when the meeting starts,
// whatever its engine signs in with (ADR-0450 decision 24). The wake is
// garam's line in the bot's chat with its owner, a woken turn as one by
// another bot is (decision 25). Only a meeting the owner made and
// changed last, and that bears no mark, wakes them: any other is
// outside content, which wakes nobody. A meeting that started while the
// app was closed, or while the owner's stop switch was on (decision
// 23), wakes nobody late, nor does one that started over meetingLate
// ago, and nothing is kept of what was woken: the sweeps follow each
// other.
type MeetingWakes struct {
	meetings     Meetings
	chats        Chatter
	participants bottool.Participants
	barrier      WakeBarrier
	now          func() time.Time
	sleep        place.Sleep
	since        time.Time
}

// NewMeetingWakes returns the MeetingWakes over the personal Cowork's
// pages, which wakes the meetings that start from now on.
func NewMeetingWakes(
	meetings Meetings, chats Chatter, participants bottool.Participants, barrier WakeBarrier,
	now func() time.Time, sleep place.Sleep,
) *MeetingWakes {
	return &MeetingWakes{
		meetings: meetings, chats: chats, participants: participants, barrier: barrier,
		now: now, sleep: sleep, since: now(),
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
// names. A bot whom a chat does not reach is not woken, and the error
// is answered once the others are.
func (m *MeetingWakes) Sweep(ctx context.Context) error {
	now := m.now()
	held, err := m.chats.StopSwitch(ctx)
	if err != nil || held.On {
		return err
	}
	if held.ReleasedAt.After(m.since) {
		m.since = held.ReleasedAt
	}
	meetings, err := m.meetings.Meetings(ctx)
	if err != nil {
		return err
	}
	bots, err := m.bots(ctx)
	if err != nil {
		return err
	}
	var failed []error
	for _, mt := range meetings {
		if !mt.Starts.After(m.since) || mt.Starts.After(now) ||
			now.Sub(mt.Starts) > meetingLate || !owners(mt) {
			continue
		}
		for _, who := range mt.Calls {
			if !slices.Contains(bots, who) {
				continue
			}
			if err := m.wake(ctx, mt, who); err != nil {
				failed = append(failed, err)
			}
		}
	}
	m.since = now
	return errors.Join(failed...)
}

// owners says whether the owner made mt and changed it last. One
// whose author or editor is not known is not the owner's.
func owners(mt disk.Meeting) bool {
	return mt.Author == participant.OwnerID && mt.Editor == participant.OwnerID
}

// bots are the bots of this PC.
func (m *MeetingWakes) bots(ctx context.Context) ([]string, error) {
	all, err := m.participants.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("list the bots a meeting may name: %w", err)
	}
	var ids []string
	for _, p := range all {
		if p.Kind == participant.KindBot {
			ids = append(ids, p.ID)
		}
	}
	return ids, nil
}

// wake tells bot, as garam, that mt starts. A bot registered with an
// organization is not woken (ADR-0450 decision 6); one that runs
// without isolation is, a meeting of the owner's being no outside
// content (decision 8).
func (m *MeetingWakes) wake(ctx context.Context, mt disk.Meeting, bot string) error {
	barrier, err := m.barrier(ctx, bot)
	if err != nil && !errors.Is(err, errWakeIsolationUnknown) {
		return fmt.Errorf("read whether %s may be woken: %w", bot, err)
	}
	if barrier == WakeRegistered {
		return nil
	}
	// A meeting a marked turn made bears that turn's marks.
	marks, err := m.chats.ItemsMarked(ctx, []string{mt.ID})
	if err != nil {
		return fmt.Errorf("read the marks of a meeting: %w", err)
	}
	if marks.Outside() {
		return nil
	}
	title := message.OneLine(mt.Title)
	_, err = m.chats.Send(ctx, message.Draft{
		Kind: message.KindChat, Sender: participant.OwnerID, Recipient: bot,
		// No path: it names the drawers above, which may be marked.
		Body: fmt.Sprintf("[From garam, not the owner] The meeting %q, Cowork node %s, starts now.",
			title, mt.ID),
		ByItself: true,
		Marks:    marks,
		Wake:     true,
		Woke:     &message.Woke{Meeting: title, Page: mt.ID},
	})
	// The switch was turned on since the sweep read it.
	if errors.Is(err, message.ErrStopped) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("wake %s for a meeting: %w", bot, err)
	}
	return nil
}
