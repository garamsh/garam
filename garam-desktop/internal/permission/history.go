package permission

import (
	"context"
	"time"
)

// History is what the check asks about what was already said. The
// keeper of messages implements it.
type History interface {
	// Received answers who sent recipient the message id, and whether
	// recipient has replied to it, a task's result not counting as a
	// reply. A message recipient did not receive has no sender.
	Received(ctx context.Context, recipient, id string) (sender string, replied bool, err error)
	// MailsSince counts the mails sender has sent after since, but the
	// letters a bot sent a bot, which LettersSince counts.
	MailsSince(ctx context.Context, sender string, since time.Time) (int, error)
	// LettersSince counts the letters the bot sender has sent bots that
	// went after since, one kept for the hour from when it was sent on.
	LettersSince(ctx context.Context, sender string, since time.Time) (int, error)
	// RefusedMail answers whether the owner ever refused a mail held
	// between sender and recipient, in that direction.
	RefusedMail(ctx context.Context, sender, recipient string) (bool, error)
}
