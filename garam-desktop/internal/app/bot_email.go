package app

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/account"
)

// BotEmails is what the signed-in account reads and sets of the email of
// an organization's bot. account.Client is it.
type BotEmails interface {
	BotEmail(ctx context.Context, org, bot string) (account.BotEmail, error)
	SetBotEmail(ctx context.Context, org, bot string, change account.BotEmailChange) (account.BotEmail, error)
	EmailReaders(ctx context.Context, org string) ([]account.EmailParty, error)
	AskForEmailDomain(ctx context.Context, org string) (bool, error)
}

var _ BotEmails = (*account.Client)(nil)

// BotEmailService shows and sets, with the person's own session, the
// email of a bot of theirs that an organization holds (ADR-0482).
type BotEmailService struct {
	emails BotEmails
}

// NewBotEmailService returns the service over emails.
func NewBotEmailService(emails BotEmails) *BotEmailService {
	return &BotEmailService{emails: emails}
}

// Read answers the email of org's bot, which bot names by its slug.
func (s *BotEmailService) Read(ctx context.Context, org, bot string) (account.BotEmail, error) {
	return s.emails.BotEmail(ctx, org, bot)
}

// Set sets the email of org's bot, and answers it as it then is.
func (s *BotEmailService) Set(ctx context.Context, org, bot string, change account.BotEmailChange) (account.BotEmail, error) {
	return s.emails.SetBotEmail(ctx, org, bot, change)
}

// Readers lists who may be added to read a bot's email of org.
func (s *BotEmailService) Readers(ctx context.Context, org string) ([]account.EmailParty, error) {
	return s.emails.EmailReaders(ctx, org)
}

// AskForDomain asks org's administrators to connect a domain, and
// answers false where the server does not know the request.
func (s *BotEmailService) AskForDomain(ctx context.Context, org string) (bool, error) {
	return s.emails.AskForEmailDomain(ctx, org)
}
