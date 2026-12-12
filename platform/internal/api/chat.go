package api

import (
	"net/http"

	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/grn"
	apigen "github.com/garamsh/garam/platform/api"
	"github.com/garamsh/garam/platform/internal/chat"
	"github.com/garamsh/garam/platform/internal/org"
)

// WithChat gives the server the store of the organizations' chats
// (ADR-0274). A server without it answers those routes unavailable.
func (s *Server) WithChat(store chat.Store) *Server {
	s.chats = store
	return s
}

// chatCall is what a chat route reads before it acts: the signed-in
// member of the organization, who holds action in it.
func (s *Server) chatCall(r *http.Request, orgSlug apigen.Org, action string) (*caller, error) {
	if s.chats == nil {
		return nil, errorx.New(errorx.KindUnavailable, "chat is not configured")
	}
	u, err := s.currentUser(r)
	if err != nil {
		return nil, err
	}
	c, err := s.callerIn(r, orgGRN(orgSlug), u)
	if err != nil {
		return nil, err
	}
	if err := s.authorize(r, c.org, c.user, action); err != nil {
		return nil, err
	}
	return c, nil
}

// chatPeer checks that with names a group the caller is in or a member
// or bot of the organization other than the caller, and says which. A
// group the caller is not in, a participant of another organization and
// one that does not exist are refused alike, so a conversation says
// nothing of who exists.
func (s *Server) chatPeer(r *http.Request, c *caller, with string) (isGroup bool, err error) {
	g, err := grn.Parse(with)
	if err != nil {
		return false, chat.ErrNoPartner
	}
	if g.Service == "iam" && g.ServiceType == "group" {
		in, err := s.chats.InGroup(r.Context(), c.org, with, c.user.GRN.String())
		if err != nil {
			return false, err
		}
		if !in {
			return false, chat.ErrNotInGroup
		}
		return true, nil
	}
	if with == c.user.GRN.String() {
		return false, chat.ErrSelf
	}
	ok, err := s.chats.Participant(r.Context(), c.org, with)
	if err != nil {
		return false, err
	}
	if !ok {
		return false, chat.ErrNoPartner
	}
	return false, nil
}

func chatMessageToAPI(m chat.Message) apigen.ChatMessage {
	out := apigen.ChatMessage{
		Id: m.ID, Kind: apigen.ChatMessageKindChat, Sender: m.Sender, Recipient: m.Recipient,
		ToGroup: m.ToGroup, Body: m.Body, SentAt: m.SentAt,
	}
	if m.RepliedTo != "" {
		out.RepliedTo = &m.RepliedTo
	}
	return out
}

// ListChats lists the caller's conversations.
func (s *Server) ListChats(w http.ResponseWriter, r *http.Request, orgSlug apigen.Org) {
	c, err := s.chatCall(r, orgSlug, org.ActionChatRead)
	if err != nil {
		writeError(w, err)
		return
	}
	list, err := s.chats.Conversations(r.Context(), c.org, c.user.GRN.String())
	if err != nil {
		writeError(w, err)
		return
	}
	out := apigen.ChatList{Conversations: make([]apigen.Conversation, 0, len(list))}
	for _, v := range list {
		item := apigen.Conversation{With: v.With, Group: v.IsGroup, Unread: v.Unread}
		if v.Last != nil {
			last := chatMessageToAPI(*v.Last)
			item.Last = &last
		}
		out.Unread += v.Unread
		out.Conversations = append(out.Conversations, item)
	}
	writeJSON(w, http.StatusOK, out)
}

// ListChatMessages reads one conversation of the caller.
func (s *Server) ListChatMessages(w http.ResponseWriter, r *http.Request, orgSlug apigen.Org, params apigen.ListChatMessagesParams) {
	c, err := s.chatCall(r, orgSlug, org.ActionChatRead)
	if err != nil {
		writeError(w, err)
		return
	}
	isGroup, err := s.chatPeer(r, c, params.With)
	if err != nil {
		writeError(w, err)
		return
	}
	list, err := s.chats.Messages(r.Context(), c.org, c.user.GRN.String(), params.With, isGroup)
	if err != nil {
		writeError(w, err)
		return
	}
	out := apigen.ChatMessageList{Messages: make([]apigen.ChatMessage, 0, len(list))}
	for _, m := range list {
		out.Messages = append(out.Messages, chatMessageToAPI(m))
	}
	writeJSON(w, http.StatusOK, out)
}

// PostChatMessage says something to a member, a bot or a group.
func (s *Server) PostChatMessage(w http.ResponseWriter, r *http.Request, orgSlug apigen.Org) {
	c, err := s.chatCall(r, orgSlug, org.ActionChatPost)
	if err != nil {
		writeError(w, err)
		return
	}
	var body apigen.ChatDraft
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, err)
		return
	}
	text, err := chat.Body(body.Body)
	if err != nil {
		writeError(w, err)
		return
	}
	isGroup, err := s.chatPeer(r, c, body.To)
	if err != nil {
		writeError(w, err)
		return
	}
	d := chat.Draft{To: body.To, Body: text}
	if body.RepliedTo != nil {
		d.RepliedTo = *body.RepliedTo
	}
	m, err := s.chats.Post(r.Context(), c.org, c.user.GRN.String(), isGroup, d)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, chatMessageToAPI(m))
}

// ReadChat marks a conversation of the caller read.
func (s *Server) ReadChat(w http.ResponseWriter, r *http.Request, orgSlug apigen.Org, params apigen.ReadChatParams) {
	c, err := s.chatCall(r, orgSlug, org.ActionChatRead)
	if err != nil {
		writeError(w, err)
		return
	}
	isGroup, err := s.chatPeer(r, c, params.With)
	if err != nil {
		writeError(w, err)
		return
	}
	if err := s.chats.Read(r.Context(), c.org, c.user.GRN.String(), params.With, isGroup); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
