package hostedbot

import "context"

// Platform is garam.sh as a hosting uses it: the person's session for
// the requests, the approval and giving the bot back, and the bootstrap
// secret for the enrollment.
type Platform interface {
	// Requests lists the requests made of the signed-in person.
	Requests(ctx context.Context) ([]Request, error)
	// Approve approves this PC as the host of request's bot. The same
	// approval again answers what the first answered.
	Approve(ctx context.Context, request string, a Approval) (Approved, error)
	// Enroll spends the approval at url with secret, whose SHA-256 the
	// approval holds, and answers the supervisor's credential.
	Enroll(ctx context.Context, url, secret, enrollment string) (string, error)
	// SetIsolation tells the organization how the bot is isolated on
	// this PC now, isolated or on_this_pc.
	SetIsolation(ctx context.Context, request, isolation string) error
	// GiveBack revokes this PC's supervisor of request's bot, which
	// stays the organization's with no host.
	GiveBack(ctx context.Context, request string) error
}

// Credentials keeps each hosting's secrets, in the keyring and nowhere
// else: the bootstrap secret until it is spent, then the supervisor
// credential.
type Credentials interface {
	// Set keeps value under name.
	Set(ctx context.Context, name, value string) error
	// Get answers it, or an error of kind not found.
	Get(ctx context.Context, name string) (string, error)
	// Delete forgets it; one already gone is no error.
	Delete(ctx context.Context, name string) error
}

// bootstrapName and supervisorName are the keyring names of a hosting's
// two secrets.
func bootstrapName(id string) string  { return "hosted-bot/" + id + "/bootstrap" }
func supervisorName(id string) string { return "hosted-bot/" + id + "/supervisor" }

// Hub is what a hosting needs of the local hub.
type Hub interface {
	// CreateBot makes a bot named name, seeded with soul alone, and
	// answers its identifier.
	CreateBot(ctx context.Context, name, soul, kind string) (string, error)
	// Tag shows bot to organization as one of its bots.
	Tag(ctx context.Context, organization, bot string) error
	// Contain has the bot declare no egress until its organization's
	// decision on each host is held.
	Contain(ctx context.Context, bot string) error
	// Release has the bot declare the hosts it was made with again, once
	// this PC holds its credential: its engine's model hosts, which no
	// decision of its organization can narrow yet (ADR-0315).
	Release(ctx context.Context, bot string) error
	// Untag takes the tag away.
	Untag(ctx context.Context, organization, bot string) error
	// Remove stops the bot at once and deletes it from this PC; its
	// chats stay as the record.
	Remove(ctx context.Context, bot string) error
	// Halt stops the bot at once and keeps it, with its memory.
	Halt(ctx context.Context, bot string) error
	// Run starts a bot Halt stopped.
	Run(ctx context.Context, bot string) error
	// Isolation says how bot is isolated on this PC now, isolated or
	// on_this_pc.
	Isolation(ctx context.Context, bot string) (string, error)
}

// Repository keeps the hostings.
type Repository interface {
	// Add keeps h.
	Add(ctx context.Context, h Hosting) error
	// Get answers the hosting id, or ErrUnknown.
	Get(ctx context.Context, id string) (Hosting, error)
	// List answers every hosting, oldest first.
	List(ctx context.Context) ([]Hosting, error)
	// ByBot answers the hosting whose local bot is bot.
	ByBot(ctx context.Context, bot string) (Hosting, bool, error)
	// Save replaces what is kept of h.ID except its SOUL.
	Save(ctx context.Context, h Hosting) error
}
