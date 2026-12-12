package registration

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"time"

	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/grn"
)

// CredentialPrefix is what a registered bot's credential carries, so a
// scanner recognises one and a reader tells it from a session or an
// agent token (ADR-0255).
const CredentialPrefix = "garam_rbt_"

// credentialBytes sizes the secret: 256 bits.
const credentialBytes = 32

// MaxTraces is how many access entries one bot's record holds, and
// MaxTraceRead how many one read answers. A bot whose record is full
// refuses more with ErrTraceFull rather than dropping the oldest: an
// entry the organization has not read is not for the bot to discard.
const (
	MaxTraces    = 10000
	MaxTraceRead = 100
)

var (
	// ErrCredentialInvalid is the one answer to a credential that is
	// unknown, replaced, or whose registration is not active: ended,
	// removed or left with its registrant.
	ErrCredentialInvalid = errorx.New(errorx.KindUnauthenticated, "the registered bot's credential is not valid")
	// ErrTraceFull refuses an access entry for a bot whose record holds
	// as many as it may.
	ErrTraceFull = errorx.New(errorx.KindResourceExhausted, "the bot's access record is full")
)

// Credential is the secret a registered bot presents. It exists in this
// value alone; garam stores its hash.
type Credential struct {
	Token string
	Hash  string
}

// NewCredential draws a credential from the system's random source.
func NewCredential() (Credential, error) {
	b := make([]byte, credentialBytes)
	if _, err := rand.Read(b); err != nil {
		return Credential{}, errorx.Wrap(err, "draw credential", errorx.KindInternal)
	}
	token := CredentialPrefix + hex.EncodeToString(b)
	return Credential{Token: token, Hash: HashCredential(token)}, nil
}

// HashCredential is the hash garam keeps of a credential.
func HashCredential(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// Actor is who opened another bot's mailbox or chat.
type Actor string

const (
	// ActorOwner is the PC's owner, who may enter every bot on it.
	ActorOwner Actor = "owner"
	// ActorPersonalBot is a personal bot acting for the PC's owner.
	ActorPersonalBot Actor = "personal_bot"
)

// Target is what was opened.
type Target string

const (
	TargetMailbox Target = "mailbox"
	TargetChat    Target = "chat"
)

// Access is one entry of a registered bot's access record: the owner or
// their personal bot opened its mailbox or chat (ADR-0255).
type Access struct {
	ID         string
	Bot        grn.GRN
	Actor      Actor
	Target     Target
	OpenedAt   time.Time
	RecordedAt time.Time
}

// ValidateAccess refuses an entry naming an actor or a target garam
// does not know, or a time that is zero or later than now plus the
// skew a clock may be off by.
func ValidateAccess(actor Actor, target Target, openedAt, now time.Time) error {
	if actor != ActorOwner && actor != ActorPersonalBot {
		return errorx.New(errorx.KindInvalidArgument, "an actor is owner or personal_bot")
	}
	if target != TargetMailbox && target != TargetChat {
		return errorx.New(errorx.KindInvalidArgument, "a target is mailbox or chat")
	}
	if openedAt.IsZero() || openedAt.After(now.Add(5*time.Minute)) {
		return errorx.New(errorx.KindInvalidArgument, "openedAt is a time that has passed")
	}
	return nil
}
