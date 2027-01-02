package app

import (
	"context"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

const (
	// How long a nickname is held before garam is asked again, and how
	// long an answer that did not come is not asked for again.
	nameHeld = time.Minute
	// How long a read of a nickname not yet known is waited for, once
	// for all who ask meanwhile.
	nameWait = 500 * time.Millisecond
	// How long garam has to answer that read.
	nameReadLimit = 10 * time.Second
)

// SignedName is who is signed in and under which nickname.
// account.Client is it.
type SignedName interface {
	// Person is the GRN kept of who is signed in, read without reaching
	// garam: empty where nobody is.
	Person() (string, error)
	Who(ctx context.Context) (account.Person, error)
}

// HubPeople is the owner and the bots, one by one and all together.
// participant.Service is it.
type HubPeople interface {
	document.Participants
	RoomParticipants
}

// OwnName names the owner wherever a task or a room names them: by the
// nickname they are signed in under, and by this PC's account where
// nobody is signed in. Everyone else is named as the participants name
// them.
type OwnName struct {
	people HubPeople
	signed SignedName
	now    func() time.Time

	mu    sync.Mutex
	of    string
	name  string
	asked time.Time
	// The read under way, if any.
	reading *nameRead
}

type nameRead struct {
	done  chan struct{}
	begun time.Time
}

// NewOwnName returns the names over people.
func NewOwnName(people HubPeople, signed SignedName, now func() time.Time) *OwnName {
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

// List answers the participants, the owner under their nickname.
func (n *OwnName) List(ctx context.Context) ([]participant.Participant, error) {
	all, err := n.people.List(ctx)
	if err != nil {
		return nil, err
	}
	nickname := n.Nickname(ctx)
	if nickname == "" {
		return all, nil
	}
	all = slices.Clone(all)
	for i := range all {
		if all[i].ID == participant.OwnerID {
			all[i].Name = nickname
		}
	}
	return all, nil
}

// Nickname is the signed-in person's, empty where nobody is signed in
// or it has not been read since the app started. A task on this PC is
// shown without waiting for garam: a name already known is answered at
// once and read again behind, and one not yet known is waited for only
// briefly.
func (n *OwnName) Nickname(ctx context.Context) string {
	who, err := n.signed.Person()
	if err != nil || who == "" {
		return ""
	}
	n.mu.Lock()
	if who != n.of {
		n.of, n.name, n.asked, n.reading = who, "", time.Time{}, nil
	}
	if n.reading == nil && n.now().Sub(n.asked) >= nameHeld {
		n.asked = n.now()
		n.reading = &nameRead{done: make(chan struct{}), begun: time.Now()}
		// The caller leaving does not end a read others wait for.
		go n.read(context.WithoutCancel(ctx), who, n.reading)
	}
	name, reading := n.name, n.reading
	n.mu.Unlock()
	if name != "" || reading == nil {
		return name
	}
	select {
	case <-reading.done:
	case <-time.After(nameWait - time.Since(reading.begun)):
	case <-ctx.Done():
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.of != who {
		return ""
	}
	return n.name
}

// read asks garam for the nickname of the account who.
func (n *OwnName) read(ctx context.Context, who string, reading *nameRead) {
	defer close(reading.done)
	ctx, cancel := context.WithTimeout(ctx, nameReadLimit)
	defer cancel()
	person, err := n.signed.Who(ctx)
	// Another may have signed in meanwhile, whose name this would be.
	now, signedErr := n.signed.Person()
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.reading != reading {
		return
	}
	n.reading = nil
	switch {
	case err != nil:
		slog.WarnContext(ctx, "the signed-in name was not read", "error", err)
	case signedErr == nil && now == who:
		n.name = person.Name
	}
}
