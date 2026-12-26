package document

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/garamsh/garam/lib/errorx"
)

// A chat room is a node of type chat_room where people and bots talk
// together (ADR-0293), copied from the platform's rules as the rest of
// this package is. A meeting's notes are the body of its meeting page,
// a page node made when it starts, and its action items are to-do nodes
// linked from those notes. On this PC the room is the person's and
// their bots', and who is in it is named by participant IDs of the hub.

// The limits of a room.
const (
	MaxRoomMembers      = 50
	MaxRoomMessageBytes = 32 << 10
	RoomMessagesPerPage = 50
	RoomMeetings        = 20
)

// Sentinel errors of a room; the codes are the platform's.
var (
	ErrNotRoom      = errorx.NewWithCode(errorx.KindInvalidArgument, "cowork.not_room", "only a chat room holds messages and meetings", nil)
	ErrRoomMessage  = errorx.NewWithCode(errorx.KindInvalidArgument, "cowork.room_message", "a message is 1 byte to 32 KiB of text without control characters", nil)
	ErrRoomMember   = errorx.NewWithCode(errorx.KindInvalidArgument, "cowork.room_member", "a room holds the person and their bots", nil)
	ErrRoomMembers  = errorx.NewWithCode(errorx.KindResourceExhausted, "cowork.room_members", fmt.Sprintf("a room holds at most %d people and bots", MaxRoomMembers), map[string]string{"max": strconv.Itoa(MaxRoomMembers)})
	ErrRoomCursor   = errorx.NewWithCode(errorx.KindInvalidArgument, "cowork.room_cursor", "the cursor is not one a page gave", nil)
	ErrMeetingLive  = errorx.NewWithCode(errorx.KindAlreadyExists, "cowork.meeting_live", "a meeting is already on in this room", nil)
	ErrMeetingEnded = errorx.NewWithCode(errorx.KindInvalidArgument, "cowork.meeting_ended", "the meeting has ended", nil)
	ErrNoMeeting    = errorx.NewWithCode(errorx.KindNotFound, "cowork.unknown_meeting", "no such meeting in this room", nil)
)

// RoomMember is one person or bot in a room.
type RoomMember struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Bot  bool   `json:"bot"`
	// Look is how garam answers a bot is drawn, nil for none.
	Look *Look `json:"look,omitempty"`
}

// RoomMessage is one thing said in a room.
type RoomMessage struct {
	ID     string    `json:"id"`
	Sender string    `json:"sender"`
	Body   string    `json:"body"`
	SentAt time.Time `json:"sentAt"`
}

// RoomMessagePage is one page of a room, oldest first. Next is the
// cursor of the page of older messages, empty when there is none.
type RoomMessagePage struct {
	Messages []RoomMessage `json:"messages"`
	Next     string        `json:"next,omitempty"`
}

// Meeting is a meeting held in a room. Page is the meeting page whose
// body is the notes.
type Meeting struct {
	ID        string     `json:"id"`
	Room      string     `json:"room"`
	Page      string     `json:"page"`
	PagePath  string     `json:"pagePath"`
	Name      string     `json:"name"`
	NoteTaker string     `json:"noteTaker,omitempty"`
	StartedBy string     `json:"startedBy"`
	StartedAt time.Time  `json:"startedAt"`
	EndedAt   *time.Time `json:"endedAt,omitempty"`
}

// Room is a room as it stands: who is in it, the meeting on now, its
// latest meetings, and who may be added.
type Room struct {
	Members  []RoomMember `json:"members"`
	Live     *Meeting     `json:"live,omitempty"`
	Meetings []Meeting    `json:"meetings"`
	Joinable []RoomMember `json:"joinable"`
}

// MeetingDraft is a meeting to start: the meeting page, made in the
// room's drawer where Parent is empty, and who is asked to take the
// notes.
type MeetingDraft struct {
	Name       string     `json:"name"`
	Parent     *string    `json:"parent,omitempty"`
	Body       *string    `json:"body,omitempty"`
	Properties Properties `json:"properties,omitempty"`
	NoteTaker  string     `json:"noteTaker,omitempty"`
}

// ActionItem is a to-do a meeting decided, made in the meeting page's
// drawer where Parent is empty and linked from the notes.
type ActionItem struct {
	Name       string     `json:"name"`
	Parent     *string    `json:"parent,omitempty"`
	Body       *string    `json:"body,omitempty"`
	Properties Properties `json:"properties,omitempty"`
}

// RoomStore keeps the personal Cowork's chat rooms. Members are checked
// by the caller, which knows the hub's participants; the store keeps
// their IDs.
type RoomStore interface {
	Room(ctx context.Context, id string) (Room, error)
	SetRoomMembers(ctx context.Context, id string, members []string) (Room, error)
	RoomMessages(ctx context.Context, id, before string) (RoomMessagePage, error)
	// PostRoomMessage keeps what sender said, and adds the sender to the
	// room where they are not in it.
	PostRoomMessage(ctx context.Context, id, sender, body string) (RoomMessage, error)
	StartMeeting(ctx context.Context, editor, id string, d MeetingDraft) (Meeting, error)
	EndMeeting(ctx context.Context, room, meeting string) (Meeting, error)
	AddActionItem(ctx context.Context, editor, room, meeting string, a ActionItem) (Node, error)
}

// RoomMessageBody checks what is said in a room.
func RoomMessageBody(s string) (string, error) {
	if !utf8.ValidString(s) || strings.ContainsFunc(s, func(r rune) bool {
		return r < 0x20 && r != '\n' && r != '\t' && r != '\r' || r == 0x7f
	}) || strings.TrimSpace(s) == "" || len(s) > MaxRoomMessageBytes {
		return "", ErrRoomMessage
	}
	return s, nil
}

// ActionItemLine is the line that links the to-do todo from a
// meeting's notes (ADR-0298).
func ActionItemLine(todo Node) string {
	return "- [ ] " + LinkTo(todo.Name, todo.ID)
}

// AppendLine adds line at the end of body, on a line of its own.
func AppendLine(body, line string) string {
	if body != "" && !strings.HasSuffix(body, "\n") {
		body += "\n"
	}
	return body + line + "\n"
}
