package app

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// BotRequests is what the signed-in account answers of the bots
// organizations asked a person to create.
type BotRequests interface {
	MyBotRequests(ctx context.Context) ([]account.BotRequest, error)
	AcceptBotRequest(ctx context.Context, id string) (account.BotRequest, error)
	RefuseBotRequest(ctx context.Context, id string) (account.BotRequest, error)
}

var _ BotRequests = (*account.Client)(nil)

// BotRequestService is the person's side of a bot an organization asked
// them to create: they read its name and SOUL, then accept or refuse.
type BotRequestService struct {
	requests BotRequests
}

// NewBotRequestService returns the service over requests.
func NewBotRequestService(requests BotRequests) *BotRequestService {
	return &BotRequestService{requests: requests}
}

// List answers the requests made of the signed-in person, only those still
// waiting for an answer.
func (s *BotRequestService) List(ctx context.Context) ([]account.BotRequest, error) {
	all, err := s.requests.MyBotRequests(ctx)
	if err != nil {
		return nil, err
	}
	waiting := make([]account.BotRequest, 0, len(all))
	for _, r := range all {
		if r.State == string(platformsdk.BotCreationRequestStateAsked) {
			waiting = append(waiting, r)
		}
	}
	return waiting, nil
}

// Accept accepts the request with id.
func (s *BotRequestService) Accept(ctx context.Context, id string) (account.BotRequest, error) {
	return s.requests.AcceptBotRequest(ctx, id)
}

// Refuse refuses the request with id.
func (s *BotRequestService) Refuse(ctx context.Context, id string) (account.BotRequest, error) {
	return s.requests.RefuseBotRequest(ctx, id)
}
