package app

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/directmessage"
)

// DirectMessages is garam's messages between the person and others.
// account.Client is it.
type DirectMessages interface {
	OrgRecipients(ctx context.Context, q string) (directmessage.Recipients, error)
	OrgConversation(ctx context.Context, org, with, older string) (directmessage.Conversation, error)
	OrgSendMessage(ctx context.Context, d directmessage.Draft) error
}

// DirectMessageService is the person's messages to one person or bot of
// an organization. It logs none of them.
type DirectMessageService struct {
	orgs DirectMessages
}

// NewDirectMessageService returns the service over orgs.
func NewDirectMessageService(orgs DirectMessages) *DirectMessageService {
	return &DirectMessageService{orgs: orgs}
}

// Recipients lists whom the person may write to whose name holds q.
func (s *DirectMessageService) Recipients(
	ctx context.Context, q string,
) (directmessage.Recipients, error) {
	return s.orgs.OrgRecipients(ctx, q)
}

// Conversation reads a page of the messages with one, the latest where
// older is empty.
func (s *DirectMessageService) Conversation(
	ctx context.Context, org, with, older string,
) (directmessage.Conversation, error) {
	return s.orgs.OrgConversation(ctx, org, with, older)
}

// Send sends a message.
func (s *DirectMessageService) Send(ctx context.Context, d directmessage.Draft) error {
	return s.orgs.OrgSendMessage(ctx, d)
}
