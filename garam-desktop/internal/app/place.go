// Package app is what the page may call: the core's bound services.
// A service returns what the page shows and nothing the core holds,
// so no token, socket path or address of garam crosses to the page
// (ADR-0202 decision 2).
package app

import (
	"context"
	"errors"
	"log/slog"
	"os/user"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// PlaceService is the PC's own place, reached through interface 12.
type PlaceService struct {
	client *place.Client
	// personal keeps garam's record of the personal bots as they are
	// made and deleted; nil keeps none.
	personal personalRecord
	// pauses is told of a bot paused or started here, and spent answers
	// the bots with no tokens of their model key left for the day.
	pauses Pauses
	spent  func(ctx context.Context) (map[string]bool, error)
}

// Pauses is what goes on for a bot beside its own work. errand.Service
// is it.
type Pauses interface {
	// Paused ends what is done for bot.
	Paused(bot string)
	// Touch has what waits for a bot looked at again.
	Touch()
}

// PlaceOption sets what NewPlaceService is not given positionally.
type PlaceOption func(*PlaceService)

// WithPauses tells pauses of the bots paused and started here.
func WithPauses(pauses Pauses) PlaceOption { return func(s *PlaceService) { s.pauses = pauses } }

// WithSpent has the list say which bots have no tokens of their model
// key left for the day.
func WithSpent(spent func(ctx context.Context) (map[string]bool, error)) PlaceOption {
	return func(s *PlaceService) { s.spent = spent }
}

// NewPlaceService returns the service over client. A bot it makes is
// declared to garam as the person's own, and one it deletes is deleted
// there, through personal, which is nil where this PC has no account.
func NewPlaceService(client *place.Client, personal personalRecord, opts ...PlaceOption) *PlaceService {
	s := &PlaceService{client: client, personal: personal}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// listWait is how long the daemon has to answer a list before its
// socket counts as not answering.
const listWait = 5 * time.Second

// ListingState says what reading the place came to.
type ListingState string

// The states of a Listing.
const (
	ListingRead        ListingState = "read"
	ListingDown        ListingState = "down"
	ListingNotAdmitted ListingState = "notAdmitted"
	ListingUnsupported ListingState = "unsupported"
)

// Listing is the place's Bots, or why there is no list of them.
type Listing struct {
	State ListingState `json:"state"`
	// Bots are set where State is read, sorted by name.
	Bots []place.Bot `json:"bots"`
	// Detail is the core's error, where State is not read.
	Detail string `json:"detail"`
	// User is the account to admit, where State is notAdmitted.
	User string `json:"user"`
	// DaemonOlder says the daemon, not the app, is behind, where State
	// is unsupported.
	DaemonOlder bool `json:"daemonOlder"`
}

// Bots lists the Bots of the place. A daemon that is down, refuses this
// account or serves no release the app speaks is an answer, which the
// page reads; any other failure is an error.
func (s *PlaceService) Bots(ctx context.Context) (Listing, error) {
	ctx, cancel := context.WithTimeout(ctx, listWait)
	defer cancel()
	bots, err := s.client.Bots(ctx)
	if err == nil {
		s.markSpent(ctx, bots)
		return Listing{State: ListingRead, Bots: bots}, nil
	}
	listing := Listing{Bots: []place.Bot{}, Detail: err.Error()}
	switch {
	case errors.Is(err, place.ErrNotAdmitted):
		account, userErr := user.Current()
		if userErr != nil {
			return Listing{}, errors.Join(err, userErr)
		}
		listing.State, listing.User = ListingNotAdmitted, account.Username
	case errors.Is(err, place.ErrUnreachable):
		listing.State = ListingDown
	case errors.Is(err, place.ErrUnsupported):
		listing.State = ListingUnsupported
		listing.DaemonOlder = errors.Is(err, place.ErrDaemonOlder)
	default:
		return Listing{}, err
	}
	return listing, nil
}

func (s *PlaceService) markSpent(ctx context.Context, bots []place.Bot) {
	if s.spent == nil {
		return
	}
	spent, err := s.spent(ctx)
	if err != nil {
		slog.WarnContext(ctx, "what the bots used of their model keys was not read", "error", err)
		return
	}
	for i := range bots {
		bots[i].KeySpent = spent[bots[i].Name]
	}
}

// DaemonStatus is the daemon's own account of itself, or why there is
// none. State and the other fields are the Listing's: a daemon that is
// down, refuses this account or serves no release the app speaks is an
// answer the page reads.
type DaemonStatus struct {
	State ListingState `json:"state"`
	// Status is set where State is read.
	Status place.DaemonStatus `json:"status"`
	// Detail is the core's error, where State is not read.
	Detail string `json:"detail"`
	// User is the account to admit, where State is notAdmitted.
	User string `json:"user"`
	// DaemonOlder says the daemon, not the app, is behind, where State
	// is unsupported.
	DaemonOlder bool `json:"daemonOlder"`
}

// Daemon reads what the PC's daemon says of itself.
func (s *PlaceService) Daemon(ctx context.Context) (DaemonStatus, error) {
	ctx, cancel := context.WithTimeout(ctx, listWait)
	defer cancel()
	status, err := s.client.Daemon(ctx)
	if err == nil {
		return DaemonStatus{State: ListingRead, Status: status}, nil
	}
	got := DaemonStatus{Detail: err.Error()}
	switch {
	case errors.Is(err, place.ErrNotAdmitted):
		account, userErr := user.Current()
		if userErr != nil {
			return DaemonStatus{}, errors.Join(err, userErr)
		}
		got.State, got.User = ListingNotAdmitted, account.Username
	case errors.Is(err, place.ErrUnreachable):
		got.State = ListingDown
	case errors.Is(err, place.ErrUnsupported):
		got.State = ListingUnsupported
		got.DaemonOlder = errors.Is(err, place.ErrDaemonOlder)
	default:
		return DaemonStatus{}, err
	}
	return got, nil
}

// StopAnswer is what a stop that failed in no other way came to.
type StopAnswer struct {
	// AfterCurrentUnsupported says the daemon is too old to wait for
	// the current task, so the Bot was not asked to stop.
	AfterCurrentUnsupported bool `json:"afterCurrentUnsupported"`
}

// Stop stops the Bot name: after its current task, unless mode is now.
func (s *PlaceService) Stop(ctx context.Context, name string, mode place.StopMode) (StopAnswer, error) {
	_, err := s.client.Stop(ctx, name, mode)
	if mode != place.StopNow && errors.Is(err, place.ErrUnsupported) {
		return StopAnswer{AfterCurrentUnsupported: true}, nil
	}
	if err == nil && s.pauses != nil {
		s.pauses.Paused(name)
	}
	return StopAnswer{}, err
}

// Start starts the Bot name, cancelling a pending stop.
func (s *PlaceService) Start(ctx context.Context, name string) error {
	_, err := s.client.Start(ctx, name)
	if err == nil && s.pauses != nil {
		s.pauses.Touch()
	}
	return err
}

// Restart stops the Bot name at once and starts it again.
func (s *PlaceService) Restart(ctx context.Context, name string) error {
	return s.client.Restart(ctx, name)
}

// Settings reads the Bot name whole, which a form needs before it
// changes one: a list's Bot carries no spec.
func (s *PlaceService) Settings(ctx context.Context, name string) (place.Described, error) {
	described, err := s.client.Describe(ctx, name)
	// A bot the app made before it had a SOUL of its own reads as its
	// SOUL and the memory note apart, and the next save writes them so
	// (bot ADR 0074 decision 6).
	described.Settings.Definition = described.Settings.Definition.Apart(participant.MemoryNote)
	return described, err
}

// CreateBot writes a new Bot of this PC's own from the form. A name any
// Bot of the place holds is refused with place.ErrExists.
func (s *PlaceService) CreateBot(ctx context.Context, name string, form place.Settings) error {
	if _, err := s.client.CreateBot(ctx, name, form); err != nil {
		return err
	}
	if s.personal != nil {
		s.personal.made(context.WithoutCancel(ctx), name)
	}
	return nil
}

// UpdateBot changes the Bot name to the form after its current task.
func (s *PlaceService) UpdateBot(ctx context.Context, name string, form place.Settings) (StopAnswer, error) {
	err := s.client.UpdateBot(ctx, name, form)
	if errors.Is(err, place.ErrUnsupported) {
		return StopAnswer{AfterCurrentUnsupported: true}, nil
	}
	return StopAnswer{}, err
}

// ChangePending reports whether a change of the Bot name waits for its
// current task to end.
func (s *PlaceService) ChangePending(name string) bool {
	return s.client.ChangePending(name)
}

// CancelChange drops the change of the Bot name that waits for its
// current task. The task is not stopped, and the Bot runs on as it was.
func (s *PlaceService) CancelChange(ctx context.Context, name string) error {
	return s.client.CancelChange(ctx, name)
}

// DeleteAnswer is what a delete that failed in no other way came to.
type DeleteAnswer struct {
	// Deleted says the Bot is gone. False with no error is an undo: the
	// Bot was started again while it waited.
	Deleted bool `json:"deleted"`
	// AfterCurrentUnsupported says the daemon is too old to wait for
	// the current task, so the Bot was left as it was.
	AfterCurrentUnsupported bool `json:"afterCurrentUnsupported"`
}

// DeleteAfterTask deletes the Bot name once its current task has ended,
// and returns then. Start undoes it until it has been deleted.
func (s *PlaceService) DeleteAfterTask(ctx context.Context, name string) (DeleteAnswer, error) {
	// Which bots are personal is read while the bot still exists.
	personal := s.personal != nil && s.personal.isPersonal(ctx, name)
	outcome, err := s.client.DeleteAfterTask(ctx, name)
	if errors.Is(err, place.ErrUnsupported) {
		return DeleteAnswer{AfterCurrentUnsupported: true}, nil
	}
	if err == nil && outcome == place.Deleted && personal {
		s.personal.deleted(context.WithoutCancel(ctx), name)
	}
	return DeleteAnswer{Deleted: outcome == place.Deleted}, err
}
