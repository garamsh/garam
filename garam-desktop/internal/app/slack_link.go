package app

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/account"
)

// SlackLinks is what the signed-in account answers of the person's own
// Slack account in an organization's workspace.
type SlackLinks interface {
	SlackLink(ctx context.Context, org string) (account.SlackLink, error)
	EndSlackLink(ctx context.Context, org string) error
}

var _ SlackLinks = (*account.Client)(nil)

// SlackLinkService shows the person's own Slack account under
// Connectors and ends its link (ADR-0485 decision 3). It starts none: a
// link begins in a browser of the person's, on the console's page, so
// the app holds no address that would link whoever opened it.
type SlackLinkService struct {
	links SlackLinks
}

// NewSlackLinkService returns the service over links.
func NewSlackLinkService(links SlackLinks) *SlackLinkService {
	return &SlackLinkService{links: links}
}

// Read answers the person's link in org's workspace.
func (s *SlackLinkService) Read(ctx context.Context, org string) (account.SlackLink, error) {
	return s.links.SlackLink(ctx, org)
}

// End ends the person's link in org's workspace.
func (s *SlackLinkService) End(ctx context.Context, org string) error {
	return s.links.EndSlackLink(ctx, org)
}
