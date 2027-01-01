package app

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// How long a nickname is held before garam is asked again, and how long
// an answer that did not come is not asked for again.
const nameHeld = time.Minute

// SignedName is who is signed in and under which nickname.
// account.Client is it.
type SignedName interface {
	// Person is the GRN kept of who is signed in, read without reaching
	// garam: empty where nobody is.
	Person() (string, error)
	Who(ctx context.Context) (account.Person, error)
}

// OwnName names the owner wherever a task names them: by the nickname
// they are signed in under, and by this PC's account where nobody is
// signed in. Everyone else is named as the participants name them.
type OwnName struct {
	people document.Participants
	signed SignedName
	now    func() time.Time

	mu    sync.Mutex
	of    string
	name  string
	asked time.Time
}

// NewOwnName returns the names over people.
func NewOwnName(people document.Participants, signed SignedName, now func() time.Time) *OwnName {
	return &OwnName{people: people, signed: signed, now: now}
}

// Resolve answers the participant id, the owner under their nickname.
func (n *OwnName) Resolve(ctx context.Context, id string) (participant.Participant, error) {
	found, err := n.people.Resolve(ctx, id)
	if err != nil || id != participant.OwnerID {
		return found, err
	}
	if nickname := n.Nickname(ctx); nickname != "" {
		found.Name = nickname
	}
	return found, nil
}

// Nickname is the signed-in person's, empty where nobody is signed in
// or it has not been read since the app started.
func (n *OwnName) Nickname(ctx context.Context) string {
	who, err := n.signed.Person()
	if err != nil || who == "" {
		return ""
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if who != n.of {
		n.of, n.name, n.asked = who, "", time.Time{}
	}
	if n.now().Sub(n.asked) < nameHeld {
		return n.name
	}
	n.asked = n.now()
	person, err := n.signed.Who(ctx)
	if err != nil {
		slog.WarnContext(ctx, "the signed-in name was not read", "error", err)
		return n.name
	}
	n.name = person.Name
	return n.name
}
