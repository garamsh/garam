package app

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/document/disk"
	"github.com/garamsh/garam/garam-desktop/internal/documentask"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
)

var (
	_ documentask.Pages         = (*disk.Store)(nil)
	_ documentask.Registrations = registeredbot.Service(nil)
	_ documentask.Chats         = (*MessageService)(nil)
	_ documentask.OrgReader     = (*account.Client)(nil)
	_ documentask.ReadChecker   = (*account.Client)(nil)
)

// DocumentAskService asks a bot of this PC about a Cowork page from the
// page's screen: the page goes to the bot as a Markdown file of the
// owner's chat with it (ADR-0319).
type DocumentAskService struct{ asks *documentask.Service }

// NewDocumentAskService returns the service over asks.
func NewDocumentAskService(asks *documentask.Service) *DocumentAskService {
	return &DocumentAskService{asks: asks}
}

// AskAboutPage hands the personal page id to bot with question. A bot
// registered with an organization is refused.
func (s *DocumentAskService) AskAboutPage(ctx context.Context, bot, id, question string) (message.Message, error) {
	return s.asks.Ask(ctx, bot, id, question)
}

// AskAboutOrgPage hands org's page id to bot with question once org has
// said the bot may read it; a deny, or an organization that cannot be
// asked, sends nothing.
func (s *DocumentAskService) AskAboutOrgPage(ctx context.Context, org, bot, id, question string) (message.Message, error) {
	return s.asks.AskOrg(ctx, org, bot, id, question)
}
