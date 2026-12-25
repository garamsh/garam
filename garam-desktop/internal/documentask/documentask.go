// Package documentask hands one Cowork page to a bot of this PC with
// the owner's question, as a Markdown file attached to the owner's chat
// with the bot (ADR-0319). The send is the owner's chat, so the rule
// table writes it to the bot's record as it does every send
// (ADR-0258); this package keeps no record of its own.
//
// A personal page is this PC's, and goes to a personal bot alone. An
// organization's page is its server's, and the server decides, before
// anything is sent, whether the bot may be handed it: this PC never
// decides an organization's rule itself (#2481).
package documentask

import (
	"context"
	"strings"

	"github.com/garamsh/garam/lib/errorx"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/page"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
)

// Pages reads a page of the personal Cowork.
type Pages interface {
	// Readable answers the page id, and whether it is a plain page
	// outside the trash and the bots' memory.
	Readable(ctx context.Context, id string) (page.Page, bool, error)
}

// Registrations says whether a bot of this PC is registered with an
// organization, and which registration it is.
type Registrations interface {
	Standing(ctx context.Context, bot string) (string, registeredbot.State, bool, error)
	Active(ctx context.Context, bot string) (registeredbot.Registration, bool, error)
}

// Chats sends the owner's chat to a bot with files attached.
type Chats interface {
	SendMessageWithFiles(
		ctx context.Context, bot, body, repliedTo string, files []message.Upload,
	) (message.Message, error)
}

// OrgReader reads an organization's page as a file, as the signed-in
// person.
type OrgReader interface {
	ExportOrgCoworkNode(ctx context.Context, org, id string, format document.ExportFormat) (document.ExportFile, error)
}

// ReadChecker asks an organization whether a bot may be handed its page
// id: bot is the slug of the bot's registration with org, or empty for
// the person's own personal bot acting for them.
type ReadChecker interface {
	CheckOrgCoworkBotRead(ctx context.Context, org, id, bot string) (bool, error)
}

var (
	// ErrEmptyQuestion is a question with nothing in it.
	ErrEmptyQuestion = errorx.NewWithCode(errorx.KindInvalidArgument, "documentask.empty_question",
		"a question to a bot holds text", nil)
	// ErrNotAPage is a node that is not a page outside the trash and the
	// bots' memory.
	ErrNotAPage = errorx.NewWithCode(errorx.KindInvalidArgument, "documentask.not_a_page",
		"only a page outside the trash and the bots' memory is handed to a bot", nil)
	// ErrRegisteredBot is a personal page asked of a bot registered with
	// an organization, which a personal page never goes to.
	ErrRegisteredBot = errorx.NewWithCode(errorx.KindPermissionDenied, "documentask.registered_bot",
		"a personal page is not handed to a bot registered with an organization", nil)
	// ErrOtherOrganization is an organization's page asked of a bot
	// registered with another organization.
	ErrOtherOrganization = errorx.NewWithCode(errorx.KindPermissionDenied, "documentask.other_organization",
		"an organization's page is not handed to a bot registered with another organization", nil)
	// ErrRegistrationNotActive is an organization's page asked of a bot
	// whose registration with it is not active.
	ErrRegistrationNotActive = errorx.NewWithCode(errorx.KindFailedPrecondition, "documentask.registration_not_active",
		"the bot's registration with the organization is not active", nil)
	// ErrRefusedByOrganization is the organization's deny.
	ErrRefusedByOrganization = errorx.NewWithCode(errorx.KindPermissionDenied, "documentask.refused",
		"the organization does not allow this bot to be handed this page", nil)
	// ErrUnreachable is an organization that could not be asked, which
	// sends nothing.
	ErrUnreachable = errorx.NewWithCode(errorx.KindUnavailable, "documentask.unreachable",
		"the organization could not be asked, so nothing was sent", nil)
)

// Service hands pages to bots.
type Service struct {
	pages         Pages
	registrations Registrations
	chats         Chats
	orgs          OrgReader
	checks        ReadChecker
}

// New returns the service over the personal Cowork's pages, this PC's
// registrations, the owner's chats and the organizations' Cowork.
func New(pages Pages, registrations Registrations, chats Chats, orgs OrgReader, checks ReadChecker) *Service {
	return &Service{pages: pages, registrations: registrations, chats: chats, orgs: orgs, checks: checks}
}

// Ask hands the personal page id to bot with question. A bot registered
// with an organization is refused, and so is a lookup that fails:
// nothing is sent on either.
func (s *Service) Ask(ctx context.Context, bot, id, question string) (message.Message, error) {
	if strings.TrimSpace(question) == "" {
		return message.Message{}, ErrEmptyQuestion
	}
	p, plain, err := s.pages.Readable(ctx, id)
	if err != nil {
		return message.Message{}, err
	}
	if !plain {
		return message.Message{}, ErrNotAPage
	}
	if err := s.allowed(ctx, bot); err != nil {
		return message.Message{}, err
	}
	file, err := document.Export(p.Title, p.Body, document.ExportMarkdown)
	if err != nil {
		return message.Message{}, err
	}
	return s.send(ctx, bot, question, file)
}

// allowed says whether a personal page goes to bot: only to a bot no
// organization holds a registration of.
func (s *Service) allowed(ctx context.Context, bot string) error {
	_, _, found, err := s.registrations.Standing(ctx, bot)
	if err != nil {
		return err
	}
	if found {
		return ErrRegisteredBot
	}
	return nil
}

// AskOrg hands org's page id to bot with question once org has said the
// bot may read it. A bot registered with org is asked about by its
// registration; a personal bot reads for the person, by no bot. A deny,
// an organization that cannot be asked and a bot of another
// organization send nothing.
func (s *Service) AskOrg(ctx context.Context, org, bot, id, question string) (message.Message, error) {
	if strings.TrimSpace(question) == "" {
		return message.Message{}, ErrEmptyQuestion
	}
	slug, err := s.registration(ctx, org, bot)
	if err != nil {
		return message.Message{}, err
	}
	allowed, err := s.checks.CheckOrgCoworkBotRead(ctx, org, id, slug)
	if errorx.IsKind(err, errorx.KindUnavailable) {
		return message.Message{}, ErrUnreachable
	}
	if err != nil {
		return message.Message{}, err
	}
	if !allowed {
		return message.Message{}, ErrRefusedByOrganization
	}
	file, err := s.orgs.ExportOrgCoworkNode(ctx, org, id, document.ExportMarkdown)
	if errorx.IsKind(err, errorx.KindUnavailable) {
		return message.Message{}, ErrUnreachable
	}
	if err != nil {
		return message.Message{}, err
	}
	return s.send(ctx, bot, question, file)
}

// registration answers the slug bot is registered with org by, empty
// for a bot no organization holds a registration of.
func (s *Service) registration(ctx context.Context, org, bot string) (string, error) {
	held, state, found, err := s.registrations.Standing(ctx, bot)
	if err != nil || !found {
		return "", err
	}
	if held != org {
		return "", ErrOtherOrganization
	}
	if state != registeredbot.StateActive {
		return "", ErrRegistrationNotActive
	}
	r, ok, err := s.registrations.Active(ctx, bot)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", ErrRegistrationNotActive
	}
	return r.Slug, nil
}

// send attaches file to the owner's chat with bot, within the size a
// chat's file is held to.
func (s *Service) send(ctx context.Context, bot, question string, file document.ExportFile) (message.Message, error) {
	if len(file.Content) > message.MaxFileBytes {
		return message.Message{}, message.ErrFiles
	}
	return s.chats.SendMessageWithFiles(ctx, bot, question, "", []message.Upload{{
		Name: file.Name, Type: file.MediaType, Data: []byte(file.Content),
	}})
}
