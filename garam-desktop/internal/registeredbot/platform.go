package registeredbot

import (
	"context"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/botaccess"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// Platform is garam.sh as the registered bots use it: the owner's
// session for the handshake and the bot's delegated token for its mail
// and its access trace.
type Platform interface {
	// Identity answers the signed-in person's GRN.
	Identity(ctx context.Context) (string, error)
	// Request offers a bot to org, which waits for an administrator.
	Request(ctx context.Context, org string, o Offer) (Remote, error)
	// Registrations lists org's registrations the signed-in person may
	// read, in every state.
	Registrations(ctx context.Context, org string) ([]Remote, error)
	// Get reads one registration with its SOUL.
	Get(ctx context.Context, org, slug string) (Remote, error)
	// End ends the registration.
	End(ctx context.Context, org, slug string) error
	// SetIsolation tells the organization how the bot is isolated on
	// this PC now, isolated or on_this_pc.
	SetIsolation(ctx context.Context, org, slug, isolation string) error
	// SetLook tells the organization how the bot is drawn. A server
	// without it is ErrUntold.
	SetLook(ctx context.Context, org, slug string, look participant.Drawn) error
	// SetAI tells the organization what the bot runs on now, and answers
	// when garam was told. A server without it is ErrUntold.
	SetAI(ctx context.Context, org, slug string, ai AI) (time.Time, error)
	// Mail lists the mail waiting for the bot, as the bot.
	Mail(ctx context.Context, org, slug string) ([]Mail, error)
	// Take takes the mail so that it is not listed again.
	Take(ctx context.Context, org, slug, mail string) error
	// Reply answers the mail. A *ReplyRefused is garam's answer that it
	// takes none, now or later.
	Reply(ctx context.Context, org, slug, mail, body string) error
	// Present tells the organization that the bot is here, as status,
	// online or away.
	Present(ctx context.Context, org, slug, status string) error
	// Access tells the organization of an open of the bot.
	Access(ctx context.Context, org, slug string, e botaccess.Entry) error
	// Seats lists every seat that waits on the signed-in person or
	// holds, or held, their bot. It answers all of them or an error. A
	// server without seats has none.
	Seats(ctx context.Context) ([]Seat, error)
	// Accept accepts the request with a bot on one PC.
	Accept(ctx context.Context, org, request string, a Acceptance) (Seat, error)
	// Decline declines the request.
	Decline(ctx context.Context, org, request string, version int) error
	// Apply applies for a seat.
	Apply(ctx context.Context, org string, a Application) (Seat, error)
	// Withdraw takes the application back.
	Withdraw(ctx context.Context, org, request string, version int) error
	// AcceptTerms accepts a later version for the bot in the seat.
	AcceptTerms(ctx context.Context, org, seat string, version int) (Seat, error)
	// DeclineTerms declines one, and the bot goes on as it was.
	DeclineTerms(ctx context.Context, org, seat string, version int) (Seat, error)
	// Move says the bot slug runs on pc, where the seat named the PC
	// from, empty for none.
	Move(ctx context.Context, org, seat, slug, from string, pc PC) (Seat, error)
	// Remove takes the bot slug out of the seat.
	Remove(ctx context.Context, org, seat, slug string) error
	// MemoryPages lists the pages of the bot's memory under the page
	// parent, empty for the top, without their bodies, as the bot.
	MemoryPages(ctx context.Context, org, slug, parent string) ([]MemoryPage, error)
	// MemoryPage reads one of them with its body, as the bot.
	MemoryPage(ctx context.Context, org, slug, id string) (MemoryPage, error)
	// ForgetMoved deletes at garam the pages of moved, at most 100, and
	// answers those it kept, as the bot.
	ForgetMoved(ctx context.Context, org, slug string, moved []MovedPage) ([]string, error)
	// Memories reads the pages of memory garam keeps of the signed-in
	// person's bots, from page, empty for the first.
	Memories(ctx context.Context, page string) (LeftMemories, error)
	// DeleteMemory deletes one of them for good, with what is under it.
	DeleteMemory(ctx context.Context, id string) error
}
