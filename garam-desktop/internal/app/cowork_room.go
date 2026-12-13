package app

import (
	"context"
	"slices"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// A chat room of a space's Cowork (ADR-0293): the person's own, whose
// log is kept on this PC with the person and their bots in it, or an
// organization's, which the platform keeps.

// RoomParticipants lists the hub's participants: the person and their
// bots.
type RoomParticipants interface {
	List(ctx context.Context) ([]participant.Participant, error)
}

// CoworkRoomService is the personal Cowork's chat rooms as the owner
// uses them on this PC: what the page says and starts is the owner's.
type CoworkRoomService struct {
	rooms        document.RoomStore
	participants RoomParticipants
	emit         func(event string, data any)
}

// NewCoworkRoomService returns the service over the personal Cowork's
// rooms, which sends the page each node it makes through emit.
func NewCoworkRoomService(rooms document.RoomStore, participants RoomParticipants, emit func(event string, data any)) *CoworkRoomService {
	return &CoworkRoomService{rooms: rooms, participants: participants, emit: emit}
}

// joinable answers who may be in a room on this PC: the owner and the
// bots, not a correspondent who stands for people outside it.
func (s *CoworkRoomService) joinable(ctx context.Context) ([]document.RoomMember, error) {
	all, err := s.participants.List(ctx)
	if err != nil {
		return nil, err
	}
	out := []document.RoomMember{}
	for _, p := range all {
		if p.ID == participant.OwnerID || p.Kind == participant.KindBot {
			out = append(out, document.RoomMember{ID: p.ID, Name: p.Name, Bot: p.Kind == participant.KindBot})
		}
	}
	return out, nil
}

// named answers r with each member's name and kind, and who may join.
func (s *CoworkRoomService) named(ctx context.Context, r document.Room, err error) (document.Room, error) {
	if err != nil {
		return document.Room{}, err
	}
	joinable, err := s.joinable(ctx)
	if err != nil {
		return document.Room{}, err
	}
	for i, m := range r.Members {
		if at := slices.IndexFunc(joinable, func(j document.RoomMember) bool { return j.ID == m.ID }); at >= 0 {
			r.Members[i] = joinable[at]
		}
	}
	r.Joinable = joinable
	return r, nil
}

// known refuses an ID that is not the owner or a bot of this PC.
func (s *CoworkRoomService) known(ctx context.Context, ids ...string) error {
	joinable, err := s.joinable(ctx)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if !slices.ContainsFunc(joinable, func(j document.RoomMember) bool { return j.ID == id }) {
			return document.ErrRoomMember
		}
	}
	return nil
}

// CoworkRoom answers who is in a room, its meetings and who may join.
func (s *CoworkRoomService) CoworkRoom(ctx context.Context, id string) (document.Room, error) {
	r, err := s.rooms.Room(ctx, id)
	return s.named(ctx, r, err)
}

// SetCoworkRoomMembers makes members who is in a room.
func (s *CoworkRoomService) SetCoworkRoomMembers(ctx context.Context, id string, members []string) (document.Room, error) {
	if err := s.known(ctx, members...); err != nil {
		return document.Room{}, err
	}
	r, err := s.rooms.SetRoomMembers(ctx, id, members)
	return s.named(ctx, r, err)
}

// CoworkRoomMessages answers a page of a room, the latest, or the one
// older than the cursor before.
func (s *CoworkRoomService) CoworkRoomMessages(ctx context.Context, id, before string) (document.RoomMessagePage, error) {
	return s.rooms.RoomMessages(ctx, id, before)
}

// PostCoworkRoomMessage says body in a room as the owner.
func (s *CoworkRoomService) PostCoworkRoomMessage(ctx context.Context, id, body string) (document.RoomMessage, error) {
	text, err := document.RoomMessageBody(body)
	if err != nil {
		return document.RoomMessage{}, err
	}
	return s.rooms.PostRoomMessage(ctx, id, participant.OwnerID, text)
}

// StartCoworkMeeting starts a meeting in a room as the owner.
func (s *CoworkRoomService) StartCoworkMeeting(ctx context.Context, id string, draft document.MeetingDraft) (document.Meeting, error) {
	if draft.NoteTaker != "" {
		if err := s.known(ctx, draft.NoteTaker); err != nil {
			return document.Meeting{}, err
		}
	}
	m, err := s.rooms.StartMeeting(ctx, participant.OwnerID, id, draft)
	if err == nil {
		s.emit(CoworkChanged, CoworkNamed{Node: m.Page})
	}
	return m, err
}

// EndCoworkMeeting ends a meeting of a room.
func (s *CoworkRoomService) EndCoworkMeeting(ctx context.Context, room, meeting string) (document.Meeting, error) {
	return s.rooms.EndMeeting(ctx, room, meeting)
}

// AddCoworkActionItem makes a to-do of a meeting as the owner.
func (s *CoworkRoomService) AddCoworkActionItem(ctx context.Context, room, meeting string, item document.ActionItem) (document.Node, error) {
	n, err := s.rooms.AddActionItem(ctx, participant.OwnerID, room, meeting, item)
	if err == nil {
		s.emit(CoworkChanged, CoworkNamed{Node: n.ID})
	}
	return n, err
}

// OrgCoworkRooms is an organization's chat rooms as the platform keeps
// them (ADR-0293).
type OrgCoworkRooms interface {
	OrgCoworkRoom(ctx context.Context, org, id string) (document.Room, error)
	SetOrgCoworkRoomMembers(ctx context.Context, org, id string, members []string) (document.Room, error)
	OrgCoworkRoomMessages(ctx context.Context, org, id, before string) (document.RoomMessagePage, error)
	PostOrgCoworkRoomMessage(ctx context.Context, org, id, body string) (document.RoomMessage, error)
	StartOrgCoworkMeeting(ctx context.Context, org, id string, d document.MeetingDraft) (document.Meeting, error)
	EndOrgCoworkMeeting(ctx context.Context, org, room, meeting string) (document.Meeting, error)
	AddOrgCoworkActionItem(ctx context.Context, org, room, meeting string, a document.ActionItem) (document.Node, error)
}

// Room answers who is in a room of the organization and its meetings.
func (s *OrgCoworkService) Room(ctx context.Context, org, id string) (document.Room, error) {
	return s.cowork.OrgCoworkRoom(ctx, org, id)
}

// SetRoomMembers makes members who is in a room.
func (s *OrgCoworkService) SetRoomMembers(ctx context.Context, org, id string, members []string) (document.Room, error) {
	return s.cowork.SetOrgCoworkRoomMembers(ctx, org, id, members)
}

// RoomMessages answers a page of a room.
func (s *OrgCoworkService) RoomMessages(ctx context.Context, org, id, before string) (document.RoomMessagePage, error) {
	return s.cowork.OrgCoworkRoomMessages(ctx, org, id, before)
}

// PostRoomMessage says body in a room as the person.
func (s *OrgCoworkService) PostRoomMessage(ctx context.Context, org, id, body string) (document.RoomMessage, error) {
	return s.cowork.PostOrgCoworkRoomMessage(ctx, org, id, body)
}

// StartMeeting starts a meeting in a room.
func (s *OrgCoworkService) StartMeeting(ctx context.Context, org, id string, draft document.MeetingDraft) (document.Meeting, error) {
	return s.cowork.StartOrgCoworkMeeting(ctx, org, id, draft)
}

// EndMeeting ends a meeting of a room.
func (s *OrgCoworkService) EndMeeting(ctx context.Context, org, room, meeting string) (document.Meeting, error) {
	return s.cowork.EndOrgCoworkMeeting(ctx, org, room, meeting)
}

// AddActionItem makes a to-do of a meeting.
func (s *OrgCoworkService) AddActionItem(ctx context.Context, org, room, meeting string, item document.ActionItem) (document.Node, error) {
	return s.cowork.AddOrgCoworkActionItem(ctx, org, room, meeting, item)
}
