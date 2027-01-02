package remote

import (
	"context"
	"time"

	"github.com/garamsh/garam/lib/errorx"
	format "github.com/garamsh/garam/lib/remote"
)

var (
	// ErrUnserved is a garam that serves no remote use.
	ErrUnserved = errorx.New(errorx.KindUnimplemented, "garam serves no remote use")
	// ErrListMoved is a list that got another entry first. The person is
	// shown it and asked again.
	ErrListMoved = errorx.New(errorx.KindAborted, "the list of devices changed: look at it and confirm again")
	// ErrSignInAgain is a new list where the person signed in over 10
	// minutes ago.
	ErrSignInAgain = errorx.New(errorx.KindPermissionDenied, "garam asks that you signed in within the last 10 minutes before a new list of devices takes the place of the one you have: sign in and try again")
	// ErrSequence is a key document that is not newer than garam's.
	ErrSequence = errorx.New(errorx.KindAborted, "garam has a newer key document")
	// ErrBoxFull is a device for which too much waits at garam.
	ErrBoxFull = errorx.New(errorx.KindResourceExhausted, "too much waits for the device at garam")
)

// Place is where a list stands.
type Place struct {
	// ID is the hash of the first entry and Hash that of the last.
	ID, Hash format.Hash
	Sequence int64
}

// Standing is what a device needs before it signs anything.
type Standing struct {
	Account, Session string
	// List is nil where the account has none.
	List *Place
}

// Known is what garam knows of a listed device.
type Known struct {
	Device   format.Hash
	Document format.Signed
	// Connected says that it has a connection to garam now.
	Connected bool
}

// Event is one thing the connection told. One of its members is set.
type Event struct {
	// Moved is a list that got an entry.
	Moved *Place
	// Keys says that a device has a newer key document.
	Keys bool
	// Envelope is sealed to this PC, and Ended the head of one whose time
	// is over.
	Envelope, Ended *format.Envelope
	// Ready says that all that waited was given.
	Ready *Ready
	// Present says that another device came to garam or left it.
	Present *Presence
	// Asked is a phone that asks this PC to show its code.
	Asked *Asked
}

// Asked is a request of a signed-in phone that this PC show its approval
// code (ADR-0514). It carries no key and proves nothing.
type Asked struct {
	// ID is garam's name for the request, and Session the session that
	// asks, which the approval is begun for.
	ID, Session string
	// Name is what that session calls its device: words from outside.
	Name string
}

// Answer is what a PC says to the session that asked.
type Answer string

// The answers.
const (
	AnswerOpened  Answer = "opened"
	AnswerLocked  Answer = "locked"
	AnswerRefused Answer = "refused"
)

// Presence is whether a device has a connection to garam.
type Presence struct {
	Device format.Hash
	On     bool
}

// Ready is where garam and the other devices stand once all that waited
// was given.
type Ready struct {
	// Now is garam's time.
	Now time.Time
	// Kept is the last kept number garam has of each sender.
	Kept map[format.Hash]int64
}

// Name names an envelope to garam.
type Name struct {
	From           format.Hash
	Class          format.Class
	Number         int64
	CiphertextHash format.Hash
}

// Carried is an approval with the parts that garam was given so far.
type Carried struct {
	ID  format.RandomID
	Way format.Way
	// Adds is the kind the listed device wrote that it adds, empty where
	// it wrote none. garam carries it unsigned: a device chooses by it
	// whether to take part, and believes nothing for it.
	Adds        format.Kind
	Commitment  *format.Hash
	ListedOffer *format.Signed
	NewOffer    *format.Signed
	Proof       *format.Hash
}

// Part names a part of an approval.
type Part string

// The parts.
const (
	PartCommitment  Part = "commitment"
	PartListedOffer Part = "listed-offer"
	PartNewOffer    Part = "new-offer"
	PartProof       Part = "proof"
)

// Relay is garam, which stores and carries and is trusted with nothing.
type Relay interface {
	// Standing answers ErrUnserved where garam serves no remote use.
	Standing(ctx context.Context) (Standing, error)
	// SignInAgain has the person sign in to garam now, in a session that
	// takes the place of the one there is. Where they sign in as another
	// than account it answers ErrOtherAccount and nothing changed.
	SignInAgain(ctx context.Context, account string) error
	// Begin begins the account's list with its first entry, in place of
	// the list whose last entry is replaces. That one asks for a sign-in
	// of the last 10 minutes, else it answers ErrSignInAgain.
	Begin(ctx context.Context, entry format.Signed, replaces *format.Hash) error
	// Entries are the entries of a list after a sequence.
	Entries(ctx context.Context, list format.Hash, after int64) ([]format.Signed, error)
	// Append adds an entry, or answers ErrListMoved.
	Append(ctx context.Context, list format.Hash, entry format.Signed) error
	Known(ctx context.Context) ([]Known, error)
	// Publish gives garam the device's newest key document, or answers
	// ErrSequence.
	Publish(ctx context.Context, device format.Hash, document format.Signed) error
	// Claim says that the session is the device's. It answers ErrClaimed
	// for one that is another's.
	Claim(ctx context.Context, device format.Hash, claim format.Signed) error
	// Follow hands each event of the device's connection to on, and
	// returns once the connection ends or on fails.
	Follow(ctx context.Context, device format.Hash, on func(Event) error) error
	// FollowAsks hands each request to on while this PC has remote use
	// off, and returns once the stream ends or on fails.
	FollowAsks(ctx context.Context, on func(Asked) error) error
	// Answer tells the session that asked what this PC did.
	Answer(ctx context.Context, ask string, answer Answer) error
	// Send gives garam an envelope, or answers ErrBoxFull. wake asks
	// garam to push to the recipient, a phone.
	Send(ctx context.Context, e format.Envelope, wake bool) error
	// Taken has garam delete envelopes that the device took.
	Taken(ctx context.Context, device format.Hash, taken []Name) error

	// BeginApproval opens an approval of a device of the kind adds, which
	// garam reads only to choose by: what is added is proved and signed.
	// Where asker is not empty, garam takes the other device's parts from
	// that session alone.
	BeginApproval(ctx context.Context, id format.RandomID, adds format.Kind, way format.Way, asker string) error
	// OpenApproval answers ErrNoApproval where none is open.
	OpenApproval(ctx context.Context) (Carried, error)
	GiveOffer(ctx context.Context, id format.RandomID, part Part, offer format.Signed) error
	GiveHash(ctx context.Context, id format.RandomID, part Part, hash format.Hash) error
	EndApproval(ctx context.Context, id format.RandomID) error
}
