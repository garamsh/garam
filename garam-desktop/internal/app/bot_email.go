package app

import (
	"context"
	"errors"
	"io"
	"path"
	"strings"
	"unicode"

	"github.com/garamsh/garam/garam-desktop/internal/account"
)

// BotEmails is what the signed-in account reads and sets of the email of
// an organization's bot. account.Client is it.
type BotEmails interface {
	BotEmail(ctx context.Context, org, bot string) (account.BotEmail, error)
	SetBotEmail(ctx context.Context, org, bot string, change account.BotEmailChange) (account.BotEmail, error)
	EmailReaders(ctx context.Context, org string) ([]account.EmailParty, error)
	AskForEmailDomain(ctx context.Context, org string) (bool, error)
	EmailThread(ctx context.Context, org, bot, thread string) (account.EmailThread, error)
	AnswerEmailSend(ctx context.Context, org, bot, send string, answer account.EmailAnswer) error
	EmailAttachment(ctx context.Context, org, bot string, file account.EmailFile) (io.ReadCloser, error)
	EmailSpam(ctx context.Context, org, bot string) ([]account.EmailThreadLine, error)
	EmailIsNoSpam(ctx context.Context, org, bot, email string) error
	DeleteEmailThread(ctx context.Context, org, bot, thread string) error
	WriteToReturned(ctx context.Context, org, address string) error
	UnownedEmail(ctx context.Context, org string) ([]account.UnownedEmail, error)
	AnswerForEmail(ctx context.Context, org, bot, person string) error
	DeleteUnownedEmail(ctx context.Context, org, bot string) error
}

var _ BotEmails = (*account.Client)(nil)

// BotEmailService shows and sets, with the person's own session, the
// email of a bot of theirs that an organization holds (ADR-0482).
type BotEmailService struct {
	emails BotEmails
	// saveAs asks the person where to save a file, and answers nothing
	// where they chose no place.
	saveAs func(name string) (string, error)
}

// NewBotEmailService returns the service over emails.
func NewBotEmailService(emails BotEmails, saveAs func(name string) (string, error)) *BotEmailService {
	return &BotEmailService{emails: emails, saveAs: saveAs}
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

// Thread reads a thread of the email of org's bot.
func (s *BotEmailService) Thread(ctx context.Context, org, bot, thread string) (account.EmailThread, error) {
	return s.emails.EmailThread(ctx, org, bot, thread)
}

// Answer presses on what org's bot asked to send.
func (s *BotEmailService) Answer(ctx context.Context, org, bot, send string, answer account.EmailAnswer) error {
	return s.emails.AnswerEmailSend(ctx, org, bot, send, answer)
}

// Spam lists what is taken for spam in the email of org's bot.
func (s *BotEmailService) Spam(ctx context.Context, org, bot string) ([]account.EmailThreadLine, error) {
	return s.emails.EmailSpam(ctx, org, bot)
}

// NotSpam takes an email of org's bot out of its spam folder.
func (s *BotEmailService) NotSpam(ctx context.Context, org, bot, email string) error {
	return s.emails.EmailIsNoSpam(ctx, org, bot, email)
}

// DeleteThread deletes a thread of the email of org's bot for good.
func (s *BotEmailService) DeleteThread(ctx context.Context, org, bot, thread string) error {
	return s.emails.DeleteEmailThread(ctx, org, bot, thread)
}

// WriteAgain lets org's bots write to an address an email came back
// from.
func (s *BotEmailService) WriteAgain(ctx context.Context, org, address string) error {
	return s.emails.WriteToReturned(ctx, org, address)
}

// Unowned lists the bots of org whose email nobody answers for.
func (s *BotEmailService) Unowned(ctx context.Context, org string) ([]account.UnownedEmail, error) {
	return s.emails.UnownedEmail(ctx, org)
}

// AnswerFor names who answers for the email of org's bot that nobody
// does.
func (s *BotEmailService) AnswerFor(ctx context.Context, org, bot, person string) error {
	return s.emails.AnswerForEmail(ctx, org, bot, person)
}

// DeleteUnowned deletes for good the email of org's bot that nobody
// answers for.
func (s *BotEmailService) DeleteUnowned(ctx context.Context, org, bot string) error {
	return s.emails.DeleteUnownedEmail(ctx, org, bot)
}

// SaveAttachment saves an attachment where the person chooses.
func (s *BotEmailService) SaveAttachment(ctx context.Context, org, bot string, file account.EmailFile) error {
	to, err := s.saveAs(offered(file.Name))
	if err != nil || to == "" {
		return err
	}
	r, err := s.emails.EmailAttachment(ctx, org, bot, file)
	if err != nil {
		return err
	}
	return errors.Join(saveTo(to, r), r.Close())
}

// maxOffered is the most bytes of an offered name, under the 255 that
// file systems take.
const maxOffered = 200

// offered is the name a file is offered to be saved by. Its writer is a
// stranger, so it keeps no folder, no dot that would hide the file, and
// no character that is not seen, which could show another ending than
// the file has.
func offered(name string) string {
	name = strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r):
			return ' '
		case strings.ContainsRune(`\:*?"<>|`, r):
			return '_'
		case unicode.In(r, unicode.Cc, unicode.Cf, unicode.Other_Default_Ignorable_Code_Point, unicode.Variation_Selector):
			return -1
		}
		return r
	}, name)), " ")
	name = strings.Trim(path.Base(name), ". ")
	if name == "" || name == "/" {
		return "attachment"
	}
	if len(name) <= maxOffered {
		return name
	}
	ending := path.Ext(name)
	if len(ending) > maxOffered/10 {
		ending = ""
	}
	return strings.TrimRight(strings.ToValidUTF8(name[:maxOffered-len(ending)], ""), ". ") + ending
}
