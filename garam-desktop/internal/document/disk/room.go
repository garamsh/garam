package disk

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"slices"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/lib/errorx"
)

// A chat room's log is the file p beside its node file p.md, as a file
// node's file is (ADR-0293): one JSON event a line, appended, so a move
// and the trash carry it with the node and purging deletes it. A bot on
// this PC reads it as it stands.

var _ document.RoomStore = (*Store)(nil)

// The kinds of a room's event.
const (
	eventMembers = "members"
	eventMessage = "message"
	eventStart   = "start"
	eventEnd     = "end"
)

// event is one line of a room's log: who is in the room from now on, a
// message, or a meeting that started or ended.
type event struct {
	Kind      string    `json:"kind"`
	ID        string    `json:"id,omitempty"`
	Members   []string  `json:"members,omitempty"`
	Sender    string    `json:"sender,omitempty"`
	Body      string    `json:"body,omitempty"`
	Page      string    `json:"page,omitempty"`
	NoteTaker string    `json:"noteTaker,omitempty"`
	By        string    `json:"by,omitempty"`
	At        time.Time `json:"at"`
}

// roomLog is a room's log read in order.
type roomLog struct {
	members  []string
	messages []document.RoomMessage
	meetings []document.Meeting
}

// room finds the chat room id; the caller holds the store.
func (s *Store) room(id string) (document.Node, error) {
	n, err := s.find(id)
	if err != nil {
		return document.Node{}, err
	}
	if n.Type != document.NodeChatRoom {
		return document.Node{}, document.ErrNotRoom
	}
	return n, nil
}

// openRoom finds a room that is written to: one in the trash is not.
func (s *Store) openRoom(id string) (document.Node, error) {
	n, err := s.room(id)
	if err == nil && document.InTrash(n.Path) {
		err = document.ErrReserved
	}
	return n, err
}

// readLog reads the log of the room n.
func (s *Store) readLog(n document.Node) (roomLog, error) {
	out := roomLog{members: []string{}}
	data, err := s.vault.Log(n.ID)
	if errors.Is(err, fs.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return roomLog{}, err
	}
	lines := bufio.NewScanner(bytes.NewReader(data))
	lines.Buffer(make([]byte, 0, 64<<10), 1<<20)
	for lines.Scan() {
		var e event
		if len(bytes.TrimSpace(lines.Bytes())) == 0 || json.Unmarshal(lines.Bytes(), &e) != nil {
			continue
		}
		switch e.Kind {
		case eventMembers:
			out.members = e.Members
		case eventMessage:
			out.messages = append(out.messages, document.RoomMessage{ID: e.ID, Sender: e.Sender, Body: e.Body, SentAt: e.At})
		case eventStart:
			out.meetings = append(out.meetings, document.Meeting{
				ID: e.ID, Room: n.ID, Page: e.Page, NoteTaker: e.NoteTaker, StartedBy: e.By, StartedAt: e.At,
			})
		case eventEnd:
			for i := range out.meetings {
				if out.meetings[i].ID == e.ID && out.meetings[i].EndedAt == nil {
					at := e.At
					out.meetings[i].EndedAt = &at
				}
			}
		}
	}
	if err := lines.Err(); err != nil {
		return roomLog{}, errorx.Wrap(err, "read a room")
	}
	return out, nil
}

// appendLog adds events at the end of the room n's log.
func (s *Store) appendLog(n document.Node, events ...event) error {
	data, err := s.vault.Log(n.ID)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	var buf bytes.Buffer
	buf.Write(data)
	for _, e := range events {
		line, err := json.Marshal(e)
		if err != nil {
			return errorx.Wrap(err, "write a room")
		}
		buf.Write(line)
		buf.WriteByte('\n')
	}
	return s.vault.PutLog(n.ID, buf.Bytes())
}

// joined answers the log's members with member, and whether it was not
// in them.
func joined(l roomLog, member string) ([]string, bool, error) {
	if slices.Contains(l.members, member) {
		return l.members, false, nil
	}
	if len(l.members) >= document.MaxRoomMembers {
		return nil, false, document.ErrRoomMembers
	}
	return append(slices.Clone(l.members), member), true, nil
}

// view answers the room as its log says: the latest meetings first, the
// one on now first of all, each with where its page now is. A meeting
// whose page was deleted for good is left out.
func (s *Store) view(l roomLog) document.Room {
	out := document.Room{Members: []document.RoomMember{}, Meetings: []document.Meeting{}, Joinable: []document.RoomMember{}}
	for _, m := range l.members {
		out.Members = append(out.Members, document.RoomMember{ID: m})
	}
	for i := len(l.meetings) - 1; i >= 0 && len(out.Meetings) < document.RoomMeetings; i-- {
		m := l.meetings[i]
		page, err := s.find(m.Page)
		if err != nil {
			continue
		}
		m.PagePath, m.Name = page.Path, page.Name
		if m.EndedAt == nil {
			live := m
			out.Live = &live
			out.Meetings = append([]document.Meeting{m}, out.Meetings...)
			continue
		}
		out.Meetings = append(out.Meetings, m)
	}
	return out
}

// Room implements document.RoomStore.
func (s *Store) Room(_ context.Context, id string) (document.Room, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Locked(); err != nil {
		return document.Room{}, err
	}
	n, err := s.room(id)
	if err != nil {
		return document.Room{}, err
	}
	l, err := s.readLog(n)
	if err != nil {
		return document.Room{}, err
	}
	return s.view(l), nil
}

// SetRoomMembers implements document.RoomStore.
func (s *Store) SetRoomMembers(_ context.Context, id string, members []string) (document.Room, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Locked(); err != nil {
		return document.Room{}, err
	}
	n, err := s.openRoom(id)
	if err != nil {
		return document.Room{}, err
	}
	once := []string{}
	for _, m := range members {
		if !slices.Contains(once, m) {
			once = append(once, m)
		}
	}
	members = once
	if len(members) > document.MaxRoomMembers {
		return document.Room{}, document.ErrRoomMembers
	}
	if err := s.appendLog(n, event{Kind: eventMembers, Members: members, At: s.now().UTC()}); err != nil {
		return document.Room{}, err
	}
	l, err := s.readLog(n)
	if err != nil {
		return document.Room{}, err
	}
	return s.view(l), nil
}

// RoomMessages implements document.RoomStore. The cursor is the number
// of messages that come before the page after it.
func (s *Store) RoomMessages(_ context.Context, id, before string) (document.RoomMessagePage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Locked(); err != nil {
		return document.RoomMessagePage{}, err
	}
	n, err := s.room(id)
	if err != nil {
		return document.RoomMessagePage{}, err
	}
	l, err := s.readLog(n)
	if err != nil {
		return document.RoomMessagePage{}, err
	}
	end := len(l.messages)
	if before != "" {
		c, err := strconv.Atoi(before)
		if err != nil || c <= 0 || c > len(l.messages) {
			return document.RoomMessagePage{}, document.ErrRoomCursor
		}
		end = c
	}
	start := max(0, end-document.RoomMessagesPerPage)
	out := document.RoomMessagePage{Messages: slices.Clone(l.messages[start:end])}
	if out.Messages == nil {
		out.Messages = []document.RoomMessage{}
	}
	if start > 0 {
		out.Next = strconv.Itoa(start)
	}
	return out, nil
}

// PostRoomMessage implements document.RoomStore.
func (s *Store) PostRoomMessage(_ context.Context, id, sender, body string) (document.RoomMessage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Locked(); err != nil {
		return document.RoomMessage{}, err
	}
	n, err := s.openRoom(id)
	if err != nil {
		return document.RoomMessage{}, err
	}
	l, err := s.readLog(n)
	if err != nil {
		return document.RoomMessage{}, err
	}
	members, added, err := joined(l, sender)
	if err != nil {
		return document.RoomMessage{}, err
	}
	at := s.now().UTC()
	events := []event{}
	if added {
		events = append(events, event{Kind: eventMembers, Members: members, At: at})
	}
	m := event{Kind: eventMessage, ID: uuid.NewString(), Sender: sender, Body: body, At: at}
	if err := s.appendLog(n, append(events, m)...); err != nil {
		return document.RoomMessage{}, err
	}
	return document.RoomMessage{ID: m.ID, Sender: sender, Body: body, SentAt: at}, nil
}

// StartMeeting implements document.RoomStore.
func (s *Store) StartMeeting(_ context.Context, editor, id string, d document.MeetingDraft) (document.Meeting, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Locked(); err != nil {
		return document.Meeting{}, err
	}
	n, err := s.openRoom(id)
	if err != nil {
		return document.Meeting{}, err
	}
	l, err := s.readLog(n)
	if err != nil {
		return document.Meeting{}, err
	}
	for _, m := range l.meetings {
		if m.EndedAt == nil {
			if _, err := s.find(m.Page); err == nil {
				return document.Meeting{}, document.ErrMeetingLive
			}
		}
	}
	members := l.members
	for _, who := range []string{editor, d.NoteTaker} {
		if who == "" {
			continue
		}
		if members, _, err = joined(roomLog{members: members}, who); err != nil {
			return document.Meeting{}, err
		}
	}
	parent := n.Parent
	if d.Parent != nil {
		parent = *d.Parent
	}
	page, err := s.create(editor, document.NodeDraft{
		Parent: parent, Name: d.Name, Type: document.NodePage, Body: d.Body, Properties: d.Properties,
	}, "")
	if err != nil {
		return document.Meeting{}, err
	}
	at := s.now().UTC()
	m := document.Meeting{
		ID: uuid.NewString(), Room: n.ID, Page: page.ID, PagePath: page.Path, Name: page.Name,
		NoteTaker: d.NoteTaker, StartedBy: editor, StartedAt: at,
	}
	events := []event{}
	if len(members) != len(l.members) {
		events = append(events, event{Kind: eventMembers, Members: members, At: at})
	}
	events = append(events, event{Kind: eventStart, ID: m.ID, Page: page.ID, NoteTaker: d.NoteTaker, By: editor, At: at})
	if err := s.appendLog(n, events...); err != nil {
		return document.Meeting{}, err
	}
	return m, nil
}

// meeting finds the meeting id in the log of the room n.
func (s *Store) meeting(n document.Node, id string) (document.Meeting, error) {
	l, err := s.readLog(n)
	if err != nil {
		return document.Meeting{}, err
	}
	for _, m := range l.meetings {
		if m.ID == id {
			page, err := s.find(m.Page)
			if err != nil {
				return document.Meeting{}, document.ErrNoMeeting
			}
			m.PagePath, m.Name = page.Path, page.Name
			return m, nil
		}
	}
	return document.Meeting{}, document.ErrNoMeeting
}

// EndMeeting implements document.RoomStore.
func (s *Store) EndMeeting(_ context.Context, roomID, meetingID string) (document.Meeting, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Locked(); err != nil {
		return document.Meeting{}, err
	}
	n, err := s.room(roomID)
	if err != nil {
		return document.Meeting{}, err
	}
	m, err := s.meeting(n, meetingID)
	if err != nil {
		return document.Meeting{}, err
	}
	if m.EndedAt != nil {
		return document.Meeting{}, document.ErrMeetingEnded
	}
	at := s.now().UTC()
	if err := s.appendLog(n, event{Kind: eventEnd, ID: m.ID, At: at}); err != nil {
		return document.Meeting{}, err
	}
	m.EndedAt = &at
	return m, nil
}

// AddActionItem implements document.RoomStore.
func (s *Store) AddActionItem(_ context.Context, editor, roomID, meetingID string, a document.ActionItem) (document.Node, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Locked(); err != nil {
		return document.Node{}, err
	}
	n, err := s.room(roomID)
	if err != nil {
		return document.Node{}, err
	}
	m, err := s.meeting(n, meetingID)
	if err != nil {
		return document.Node{}, err
	}
	page, err := s.find(m.Page)
	if err != nil {
		return document.Node{}, err
	}
	if err := writable(page, ""); err != nil {
		return document.Node{}, err
	}
	parent := page.Parent
	if a.Parent != nil {
		parent = *a.Parent
	}
	todo, err := s.create(editor, document.NodeDraft{
		Parent: parent, Name: a.Name, Type: document.NodeTodo, Body: a.Body, Properties: a.Properties,
	}, "")
	if err != nil {
		return document.Node{}, err
	}
	body := document.AppendLine(page.Body, document.ActionItemLine(todo))
	if _, err := s.changeNode(editor, page, document.NodeChange{Body: &body}, ""); err != nil {
		return document.Node{}, err
	}
	return todo, nil
}
