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
	"slices"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/garam-desktop/internal/stopped"

	"github.com/garamsh/garam/lib/errorx"
)

// PlaceService is the PC's own place, reached through interface 12.
type PlaceService struct {
	client *place.Client
	// personal keeps garam's record of the personal bots as they are
	// made and deleted; nil keeps none.
	personal personalRecord
	reveal   func(folder string) error
	// chats ends the chat of a Bot that is deleted; nil ends none.
	chats chatEnder
	// pauses is told of a bot paused or started here, and spent answers
	// the bots with no tokens of their model key left for the day.
	pauses Pauses
	// stops keeps the bots the app is to start again of itself.
	stops stopped.Repository
	spent func(ctx context.Context) (map[string]bool, error)
	// sideChats answers the chat a side Bot holds; nil names none.
	sideChats func(ctx context.Context, side string) (string, bool, error)
	// seats is nil where no bot fills a seat.
	seats   SeatBots
	secrets botSecrets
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

// WithStops drops a bot its owner starts or stops from those kept to be
// started again.
func WithStops(stops stopped.Repository) PlaceOption {
	return func(s *PlaceService) { s.stops = stops }
}

// WithSpent has the list say which bots have no tokens of their model
// key left for the day.
func WithSpent(spent func(ctx context.Context) (map[string]bool, error)) PlaceOption {
	return func(s *PlaceService) { s.spent = spent }
}

// WithSideChats has the list say which chat each side Bot of a chat
// holds, as chat answers it.
func WithSideChats(chat func(ctx context.Context, side string) (string, bool, error)) PlaceOption {
	return func(s *PlaceService) { s.sideChats = chat }
}

// chatEnder is what a delete does with the owner's chat with the Bot.
type chatEnder interface {
	DeleteChat(ctx context.Context, bot string) (message.Deletion, error)
	SetChat(ctx context.Context, bot string, change message.ChatChange) error
}

// WithChats has a delete end the Bot's chat with chats.
func WithChats(chats chatEnder) PlaceOption { return func(s *PlaceService) { s.chats = chats } }

// botSecrets are the grants of secrets to bots.
type botSecrets interface {
	TakeAllBack(ctx context.Context, bot string) error
	ForgetGrants(ctx context.Context, bot string) error
}

// WithSecrets has a delete take back the secrets the Bot was given.
func WithSecrets(secrets botSecrets) PlaceOption {
	return func(s *PlaceService) { s.secrets = secrets }
}

// NewPlaceService returns the service over client. reveal opens a folder
// in the system's file manager. A bot it makes is
// declared to garam as the person's own, and one it deletes is deleted
// there, through personal, which is nil where this PC has no account.
// seats is nil where no bot fills a seat.
func NewPlaceService(client *place.Client, personal personalRecord,
	reveal func(folder string) error, seats SeatBots, opts ...PlaceOption) *PlaceService {
	s := &PlaceService{client: client, personal: personal, reveal: reveal, seats: seats}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// listWait is how long the daemon has to answer a list before its
// socket counts as not answering.
const listWait = 5 * time.Second

// limitWait is how long the daemon has to set a limit, which asks the
// service manager twice.
const limitWait = 30 * time.Second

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
	// ChatBots are the side Bots that hold further chats, by the chat's
	// ID: such a chat is worked on by that Bot, which Bots does not list.
	ChatBots map[string]place.ChatBot `json:"chatBots,omitempty"`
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
	bots, sides, err := s.client.BotsAndChats(ctx)
	if err == nil {
		s.markSpent(ctx, bots)
		return Listing{State: ListingRead, Bots: bots, ChatBots: s.byChat(ctx, sides)}, nil
	}
	listing := Listing{Bots: []place.Bot{}, ChatBots: map[string]place.ChatBot{}, Detail: err.Error()}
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

// byChat keys the chats' side Bots by chat. One whose chat is not read is
// left out, and the page then goes by the works.
func (s *PlaceService) byChat(ctx context.Context, sides map[string]place.ChatBot) map[string]place.ChatBot {
	chats := map[string]place.ChatBot{}
	if s.sideChats == nil {
		return chats
	}
	for name, bot := range sides {
		chat, found, err := s.sideChats(ctx, name)
		if err != nil {
			slog.WarnContext(ctx, "the chat of a bot was not read", "error", err)
			continue
		}
		if found {
			chats[chat] = bot
		}
	}
	return chats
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

// SetBotsMemory sets the limit of all bots' memory together, 0 being
// the PC's own number again.
func (s *PlaceService) SetBotsMemory(ctx context.Context, limit uint64) error {
	ctx, cancel := context.WithTimeout(ctx, limitWait)
	defer cancel()
	return s.client.SetBotsMemory(ctx, limit)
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
	if err == nil {
		s.ownersWord(ctx, name)
		if s.pauses != nil {
			s.pauses.Paused(name)
		}
	}
	return StopAnswer{}, err
}

// StartAnswer is what a start that started the Bot came to.
type StartAnswer struct {
	// NotReconnected says the Bot runs and was not connected again to
	// the organization it was cut off from, which another start does.
	NotReconnected bool `json:"notReconnected"`
}

// Start starts the Bot name, cancelling a pending stop.
func (s *PlaceService) Start(ctx context.Context, name string) (StartAnswer, error) {
	_, err := s.client.Start(ctx, name)
	if err != nil {
		return StartAnswer{}, err
	}
	s.ownersWord(ctx, name)
	if s.pauses != nil {
		s.pauses.Touch()
	}
	if s.seats == nil {
		return StartAnswer{}, nil
	}
	if err := s.seats.Started(ctx, name); err != nil {
		slog.WarnContext(ctx, "a started bot could not be connected to its organization again", "bot", name, "error", err)
		return StartAnswer{NotReconnected: true}, nil
	}
	return StartAnswer{}, nil
}

// ownersWord drops a bot its owner started or stopped from those the app
// would start again of itself.
func (s *PlaceService) ownersWord(ctx context.Context, name string) {
	if s.stops == nil {
		return
	}
	if err := s.stops.Forget(context.WithoutCancel(ctx), name); err != nil {
		slog.WarnContext(ctx, "a bot the app stopped is still kept to be started", "bot", name, "error", err)
	}
}

// Restart stops the Bot name at once and starts it again.
func (s *PlaceService) Restart(ctx context.Context, name string) error {
	s.ownersWord(ctx, name)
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

// SeatBots says which bots fill a seat of an organization.
type SeatBots interface {
	Seated(ctx context.Context, bot string) (bool, error)
	// Started is told that the owner started a bot.
	Started(ctx context.Context, bot string) error
	// BotDeleted gives up the seat of a bot that was deleted.
	BotDeleted(ctx context.Context, bot string) error
}

// seatKeeps refuses a form that changes what a seat's bot is told, or
// puts it on an engine a seat's bot does not run on (ADR-0394 decisions
// 8 and 10).
func (s *PlaceService) seatKeeps(ctx context.Context, name string, form place.Settings) error {
	if s.seats == nil {
		return nil
	}
	seated, err := s.seats.Seated(ctx, name)
	if err != nil || !seated {
		return err
	}
	if !slices.Contains(seatEngines, form.Definition.Harness) {
		return registeredbot.ErrSeatEngine
	}
	held, err := s.Settings(ctx, name)
	if err != nil {
		return err
	}
	was := held.Settings.Definition
	if form.Definition.Soul != was.Soul || form.Definition.Instructions != was.Instructions {
		return registeredbot.ErrSeatInstructions
	}
	return nil
}

// UpdateBot changes the Bot name to the form after its current task.
func (s *PlaceService) UpdateBot(ctx context.Context, name string, form place.Settings) (StopAnswer, error) {
	if err := s.seatKeeps(ctx, name, form); err != nil {
		return StopAnswer{}, err
	}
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
	// TrashUnavailable says the PC has no trash for the Bot's folders,
	// so it was stopped and left, to be deleted for good if the person
	// says so.
	TrashUnavailable bool `json:"trashUnavailable"`
	// Left is the step that failed once the Bot had stopped, empty where
	// none did; Mounted says why it was the folders.
	Left    place.DeleteStep `json:"left"`
	Mounted bool             `json:"mounted"`
	// Kept is what stayed of its chat.
	Kept message.Deletion `json:"kept"`
}

// DeleteCheck is what stands against deleting a Bot, asked before
// anything of it is deleted.
type DeleteCheck struct {
	// TooOld says the daemon cannot remove the Bot's folders.
	TooOld bool `json:"tooOld"`
	// TrashUnavailable says the PC has no trash for them.
	TrashUnavailable bool `json:"trashUnavailable"`
	// Mounted says something is mounted inside one of its folders.
	Mounted bool `json:"mounted"`
}

// CheckDelete answers whether the Bot name can be deleted as asked, its
// folders to the trash or for good. It stops and changes nothing.
func (s *PlaceService) CheckDelete(ctx context.Context, name string, permanent bool) (DeleteCheck, error) {
	ctx, cancel := context.WithTimeout(ctx, listWait)
	defer cancel()
	err := s.client.CheckRemoval(ctx, name, permanent)
	switch {
	case errors.Is(err, place.ErrUnsupported):
		return DeleteCheck{TooOld: true}, nil
	case errors.Is(err, place.ErrTrashUnavailable):
		return DeleteCheck{TrashUnavailable: true}, nil
	case errors.Is(err, place.ErrFolderMounted):
		return DeleteCheck{Mounted: true}, nil
	}
	return DeleteCheck{}, err
}

// DeleteAfterTask deletes the Bot name once its current task has ended,
// and returns then. Start undoes it until it has been deleted. Once it
// has stopped, its folders go, as removal says, then its chat, deleted
// where removal takes the conversations and archived, to be read only,
// where it does not (ADR-0413), then every secret given to it is taken
// back, then the Bot. One whose secrets stayed given is not deleted: a
// grant goes by the Bot's name, which a later Bot may take.
func (s *PlaceService) DeleteAfterTask(ctx context.Context, name string,
	removal place.FolderRemoval) (DeleteAnswer, error) {
	// Which bots are personal is read while the bot still exists.
	personal := s.personal != nil && s.personal.isPersonal(ctx, name)
	var kept message.Deletion
	endChat := func(ctx context.Context) error {
		if s.chats == nil {
			return nil
		}
		further, err := endFurtherChats(ctx, s.chats, name, removal.Conversations)
		// Also where it failed: the chats already gone are not asked again.
		kept = leftBoth(kept, further)
		if err != nil {
			return err
		}
		if !removal.Conversations {
			archived := true
			return s.chats.SetChat(ctx, name, message.ChatChange{Archived: &archived})
		}
		first, err := s.chats.DeleteChat(ctx, name)
		kept = leftBoth(kept, first)
		return err
	}
	// What runs once the folders are gone, right before the Bot goes.
	chat := func(ctx context.Context) error {
		if err := endChat(ctx); err != nil || s.secrets == nil {
			return err
		}
		if err := s.secrets.TakeAllBack(ctx, name); err != nil {
			return &place.StepError{Step: place.StepSecrets, Err: err}
		}
		return nil
	}
	outcome, err := s.client.DeleteAfterTask(ctx, name, removal, chat)
	var step *place.StepError
	switch {
	case errors.Is(err, place.ErrUnsupported):
		return DeleteAnswer{AfterCurrentUnsupported: true}, nil
	case errors.Is(err, place.ErrTrashUnavailable):
		return DeleteAnswer{TrashUnavailable: true}, nil
	case errors.As(err, &step):
		slog.WarnContext(ctx, "a bot was stopped and not deleted", "bot", name, "error", err)
		return DeleteAnswer{Left: step.Step, Mounted: errors.Is(err, place.ErrFolderMounted), Kept: kept}, nil
	}
	if err == nil && outcome == place.Deleted && s.seats != nil {
		if err := s.seats.BotDeleted(context.WithoutCancel(ctx), name); err != nil {
			slog.WarnContext(ctx, "the deleted bot's seat was not given up", "bot", name, "error", err)
		}
	}
	if err == nil && outcome == place.Deleted && personal {
		s.personal.deleted(context.WithoutCancel(ctx), name)
	}
	return DeleteAnswer{Deleted: outcome == place.Deleted, Kept: kept}, err
}

// OpenBotFolders opens the folders that hold the data of the Bot name.
// The page names no folder, so it can open these alone.
func (s *PlaceService) OpenBotFolders(ctx context.Context, name string) error {
	ctx, cancel := context.WithTimeout(ctx, listWait)
	defer cancel()
	folders, err := s.client.BotFolders(ctx, name)
	if err != nil {
		return err
	}
	for _, folder := range folders {
		if err := s.reveal(folder); err != nil {
			return errorx.Wrap(err, "open the bot's folder", errorx.KindInternal)
		}
	}
	return nil
}

// LeftFolders reads what the PC keeps of bots deleted before, none where
// the daemon says of none: one too old or not this account's.
func (s *PlaceService) LeftFolders(ctx context.Context) ([]place.LeftFolder, error) {
	ctx, cancel := context.WithTimeout(ctx, listWait)
	defer cancel()
	left, err := s.client.LeftFolders(ctx)
	if errors.Is(err, place.ErrUnsupported) || errors.Is(err, place.ErrNotAdmitted) {
		return []place.LeftFolder{}, nil
	}
	return left, err
}

// LeftFolderSize is what is left of the bot uid holds. It reads every
// file's size, so it has no time limit of its own.
func (s *PlaceService) LeftFolderSize(ctx context.Context, uid string) (int64, error) {
	return s.client.LeftFolderSize(ctx, uid)
}

// LeftAnswer is what moving what is left of a bot came to.
type LeftAnswer struct {
	// TrashUnavailable says the PC has no trash for the folders, which
	// stay until the person says to remove them for good.
	TrashUnavailable bool `json:"trashUnavailable"`
	// Mounted says something is mounted inside one of them, so none went.
	Mounted bool `json:"mounted"`
}

// RemoveLeftFolders moves what is left of the bot uid to the trash, or
// removes it for good where permanent says so.
func (s *PlaceService) RemoveLeftFolders(ctx context.Context, uid string, permanent bool) (LeftAnswer, error) {
	err := s.client.RemoveLeftFolders(ctx, uid, permanent)
	if errors.Is(err, place.ErrTrashUnavailable) {
		return LeftAnswer{TrashUnavailable: true}, nil
	}
	if errors.Is(err, place.ErrFolderMounted) {
		return LeftAnswer{Mounted: true}, nil
	}
	return LeftAnswer{}, err
}
