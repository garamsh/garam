package remote

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/garamsh/garam/lib/errorx"
	format "github.com/garamsh/garam/lib/remote"
)

// Begin is how the person turns remote use on for the first time.
type Begin struct {
	// Name is what the other devices call this PC.
	Name string
	Role format.Role
	// Anew begins a new list where the account has one already, for a
	// person who lost every device of it (Section 5.6).
	Anew bool
}

// Service makes this PC one of its owner's devices.
type Service interface {
	// Run keeps this PC's one connection to garam while remote use is on,
	// until ctx is done.
	Run(ctx context.Context)
	// Wake has Run look again at once, after somebody signed in.
	Wake()
	// AccountChanged ends the connection at once and has Run look again,
	// after somebody signed out or in as another.
	AccountChanged()
	// Offered says whether who is signed in is shown remote use. It is
	// where this PC has it on for them, so that they can turn it off
	// whatever garam says. Else garam is asked, which answers yes for an
	// account it opened it to; whatever else it answers, and no answer,
	// is a no.
	Offered(ctx context.Context) bool
	Status(ctx context.Context) (Status, error)
	// Elsewhere says that the account has a list of devices that this PC
	// is not in, for a screen to lead to Join before the person is asked
	// for anything.
	Elsewhere(ctx context.Context) (bool, error)
	// Approvable says that a device of the account began an approval that
	// Join would take up.
	Approvable(ctx context.Context) (bool, error)

	// TurnOn turns remote use on, once the person confirmed it. The first
	// time it begins the account's list with this PC, and answers
	// ErrHasList where there is one: Join is the way into it. A new list
	// in the place of one is begun after the person signed in again.
	TurnOn(ctx context.Context, b Begin) error
	// TurnOff ends the connection at once. This PC stays in the list and
	// keeps its keys.
	TurnOff(ctx context.Context) error
	// GoOn goes on after a stop, with the list this PC follows.
	GoOn(ctx context.Context) error
	// Forget turns remote use off and deletes this PC's keys and what it
	// followed. The list still names it until a device removes it.
	Forget(ctx context.Context) error
	// Discard is Forget with nothing to confirm, for a person who signed
	// out of this PC or disconnected it.
	Discard(ctx context.Context) error

	// Fars are the other PCs of the list that run bots, as far as they
	// said.
	Fars(ctx context.Context) ([]Far, error)
	// ShowFars says that their lists are on the screen, which counts for a
	// minute.
	ShowFars(ctx context.Context) error
	// OpenFar says that a chat of one is on the screen, for a minute, and
	// answers what is held of it, as Held does without saying so.
	OpenFar(ctx context.Context, host format.Hash, chat, bot string) (FarChat, error)
	Held(ctx context.Context, host format.Hash, chat, bot string) (FarChat, error)
	// Lost is what was said to another PC, will not be done, and has no
	// chat left to be shown in; ForgetLost deletes one.
	Lost(ctx context.Context) ([]Wrote, error)
	ForgetLost(ctx context.Context, word format.RandomID) error
	// OlderFar asks for what is before a chat's items, and RestFar for the
	// rest of a text that was cut.
	OlderFar(ctx context.Context, host format.Hash, chat string) error
	RestFar(ctx context.Context, host format.Hash, chat, message string) error
	ReadFar(ctx context.Context, host format.Hash, chat string, place int64) error
	// WriteFar keeps the owner's words for a chat there, or for a bot with
	// which none was begun, until that PC has them.
	WriteFar(ctx context.Context, host format.Hash, chat, bot, text string) (format.RandomID, error)
	AnswerFar(ctx context.Context, host format.Hash, card, digest, pick string) error
	TakeBackFar(ctx context.Context, host format.Hash, word format.RandomID) error
	// Remove removes a device from the list, this PC too.
	Remove(ctx context.Context, id format.Hash) error
	// Waiting are the words from other devices that did not begin yet, as
	// they came.
	Waiting(ctx context.Context) ([]Said, error)
	// BeginWaiting begins the words of a message for the owner, who does
	// not wait for the ones before them that did not come (Section 9.5).
	BeginWaiting(ctx context.Context, message string) error
	// Told records that the person saw that device was added.
	Told(ctx context.Context, device format.Hash) error

	// Approve begins the approval of a new device on this listed PC.
	Approve(ctx context.Context, adds format.Kind, way format.Way) (Approval, error)
	// Join has this PC approved by a device that began an approval.
	Join(ctx context.Context, name string, role format.Role) (Approval, error)
	// Approval is the one that is under way or ended last, nil for none.
	Approval() *Approval
	// TypeNumber takes the number the other device shows, in the approval
	// of id.
	TypeNumber(ctx context.Context, id format.RandomID, number string) (Approval, error)
	// ConfirmApproval says that the person confirmed the other device of
	// the approval of id.
	ConfirmApproval(ctx context.Context, id format.RandomID) (Approval, error)
	// CancelApproval takes back the step the person is being asked about
	// and ends the approval there is. It answers ErrSigning where what
	// they confirmed is being signed.
	CancelApproval(ctx context.Context) error

	// Request is the window a phone's request opened, nil for none
	// (ADR-0514).
	Request() *Request
	// AcceptRequest shows the code for the phone of the request id. Where
	// remote use is off it turns it on as b says first, which asks all that
	// TurnOn asks.
	AcceptRequest(ctx context.Context, id string, b Begin) (Approval, error)
	// CloseRequest closes the window, with its code. never has this PC take
	// no request from then on.
	CloseRequest(ctx context.Context, id string, never bool) error
	// TakesRequests is the switch, on at first, and TakeRequests sets it.
	TakesRequests(ctx context.Context) (bool, error)
	TakeRequests(ctx context.Context, take bool) error
}

// service holds two locks. change is held by whatever changes the list
// or the keys, over its calls of garam, and never while the person is
// asked. mu guards what is only in memory.
type service struct {
	repository Repository
	keyring    Keyring
	relay      Relay
	confirmer  Confirmer
	hub        Hub
	person     func() (string, error)
	now        func() time.Time
	lookEvery  time.Duration
	log        *slog.Logger

	change sync.Mutex
	// discarded says that no device an earlier run made is left.
	discarded bool
	settled   bool
	// held are the words that wait for what came before them or for what
	// this PC does them with, and beyond the last number of each device
	// that was one too many to hold.
	held   []heldWord
	beyond map[format.Hash]int64
	// values are those that approvals of sends are for. A restart ends
	// them.
	values map[opened]sendValue
	// sent are the kept words that garam took on this connection, resent
	// is when a device was last sent again what it missed, and dropped when
	// this PC last looked for words to forget.
	sent    map[sentWord]bool
	resent  map[format.Hash]time.Time
	dropped time.Time
	// watches are what the devices have on their screens, and numbered is
	// the last number rising gave.
	watches  map[watched]*watch
	numbered int64
	wake     chan struct{}
	// opened wakes the sending of changes.
	opened chan struct{}
	// fars are the other PCs that this one asks, and changed is told as
	// what is held of them changes. change guards them.
	fars    map[format.Hash]*far
	changed func()
	// shown is when the other PCs' lists were last on the screen.
	shown time.Time

	mu        sync.Mutex
	hangUp    context.CancelFunc
	connected bool
	problem   error
	approving *approving
	// errands are the steps the person may still take back.
	errands map[*errand]struct{}
	// apart says that garam's clock and this PC's do not agree.
	apart bool
	// request is the window a phone's request opened, askedAt when each one
	// of the last hour did, and hangUpAsks ends the stream for requests.
	window     *window
	askedAt    []time.Time
	hangUpAsks context.CancelFunc

	wakeAsks  chan struct{}
	requested func()
	locked    func(context.Context) bool
}

// Config is what a Service is made of.
type Config struct {
	Repository Repository
	Keyring    Keyring
	Relay      Relay
	Confirmer  Confirmer
	Hub        Hub
	// Person says who is signed in, without reaching garam, "" for
	// nobody known. What was kept of another's devices is then not told.
	// Nil tells it whoever is signed in.
	Person func() (string, error)
	// Changed is called as what is held of another PC changes and as a
	// phone's request opens a window, and must return at once. Nil for
	// nobody to tell.
	Changed func()
	// Requested is called as a phone's request opens a window, and must
	// return at once. Nil for nobody to tell.
	Requested func()
	// Locked says whether the screen is locked, over which no window opens.
	// Nil for never.
	Locked func(context.Context) bool
	// Now is the clock, nil for the system's.
	Now func() time.Time
	// LookEvery is how often the PC looks which bots its devices may know
	// of, 0 for 5 minutes.
	LookEvery time.Duration
	Log       *slog.Logger
}

// NewService returns the service. Nothing runs and nothing is asked
// before Run or a step of the person's.
func NewService(c Config) Service {
	s := &service{
		beyond: map[format.Hash]int64{}, values: map[opened]sendValue{}, sent: map[sentWord]bool{}, resent: map[format.Hash]time.Time{},
		repository: c.Repository, keyring: c.Keyring, relay: c.Relay, confirmer: c.Confirmer, hub: c.Hub,
		person: c.Person, now: c.Now, lookEvery: cmp.Or(c.LookEvery, lookEvery), log: cmp.Or(c.Log, slog.Default()), wake: make(chan struct{}, 1),
		opened: make(chan struct{}, 1), watches: map[watched]*watch{}, fars: map[format.Hash]*far{}, changed: c.Changed,
		wakeAsks: make(chan struct{}, 1), locked: c.Locked, requested: c.Requested,
	}
	now := s.now
	if now == nil {
		now = time.Now
	}
	// By the wall clock alone, since the other stands still while the
	// computer sleeps.
	s.now = func() time.Time { return now().Round(0) }
	return s
}

// load is kept where the device is of who is signed in. It answers
// ErrOtherAccount where it is another's, so that nothing of theirs is
// told, changed or sent for.
func (s *service) load(ctx context.Context) (device, error) {
	d, err := s.kept(ctx)
	if err != nil {
		return device{}, err
	}
	own, err := s.own(d.Account)
	if err != nil {
		return device{}, err
	}
	if !own {
		return device{}, ErrOtherAccount
	}
	return d, nil
}

// kept reads the device this PC is, whoever's. It answers ErrOff where it
// is none.
func (s *service) kept(ctx context.Context) (device, error) {
	listed, err := s.repository.Devices(ctx, StateListed)
	if err != nil {
		return device{}, err
	}
	if len(listed) == 0 {
		return device{}, ErrOff
	}
	d := device{Own: listed[0], documents: map[format.Hash]Document{}}
	f, err := s.repository.Followed(ctx, d.Folder)
	if err != nil {
		return device{}, err
	}
	d.entries = f.Entries
	signed := make([]format.Signed, len(f.Entries))
	for i, entry := range f.Entries {
		signed[i] = entry.Signed
	}
	if d.list, err = format.ReadList(d.Account, signed); err != nil {
		return device{}, errorx.Wrap(err, "read the list of devices that is kept here")
	}
	documents, err := s.repository.Documents(ctx, d.Folder)
	if err != nil {
		return device{}, err
	}
	for _, one := range documents {
		d.documents[one.Device] = one
	}
	d.receiving, err = s.repository.Receiving(ctx, d.Folder)
	return d, err
}

// active is load where remote use is on and not stopped. A stop for what
// a device named does not hold for removing that device.
func (s *service) active(ctx context.Context, removing ...format.Hash) (device, error) {
	if err := s.on(ctx, removing...); err != nil {
		return device{}, err
	}
	return s.load(ctx)
}

// on answers nil while remote use is on and not stopped. Whatever opens
// or seals asks it each time, since the person turns remote use off
// without waiting for what is under way.
func (s *service) on(ctx context.Context, removing ...format.Hash) error {
	use, err := s.repository.Use(ctx)
	switch {
	case err != nil:
		return err
	case !use.On:
		return ErrOff
	case use.Stopped != "" && !(use.Stopped == StoppedEntry && slices.Contains(removing, use.By)):
		return ErrStopped
	}
	return nil
}

// Status implements Service.
func (s *service) Status(ctx context.Context) (Status, error) {
	use, err := s.repository.Use(ctx)
	if err != nil {
		return Status{}, err
	}
	status := Status{Use: use}
	if use.On {
		s.mu.Lock()
		status.Connected, status.Problem, status.ClockWrong = s.connected, s.problem, s.connected && s.apart
		s.mu.Unlock()
	}
	d, err := s.kept(ctx)
	if errors.Is(err, ErrOff) {
		return status, nil
	}
	if err != nil {
		return Status{}, err
	}
	if own, err := s.own(d.Account); err != nil || !own {
		// Nothing of another's list, nor what was said of it.
		return Status{Use: Use{On: use.On}, Problem: status.Problem}, err
	}
	if status.Devices, err = d.listed(); err != nil {
		return Status{}, err
	}
	return status, nil
}

// offeredWait is how long garam has to say that it offers remote use. A
// screen waits for the answer before it opens.
const offeredWait = 10 * time.Second

// Offered implements Service.
func (s *service) Offered(ctx context.Context) bool {
	if use, err := s.repository.Use(ctx); err == nil && use.On {
		if _, err := s.load(ctx); err == nil {
			return true
		}
	}
	ctx, cancel := context.WithTimeout(ctx, offeredWait)
	defer cancel()
	_, err := s.relay.Standing(ctx)
	return err == nil
}

// Elsewhere implements Service.
func (s *service) Elsewhere(ctx context.Context) (bool, error) {
	if err := s.known(ctx); err != nil {
		return false, err
	}
	if _, err := s.load(ctx); !none(err) {
		return false, err
	}
	at, err := s.relay.Standing(ctx)
	if err != nil {
		return false, err
	}
	return at.List != nil, nil
}

// Approvable implements Service.
func (s *service) Approvable(ctx context.Context) (bool, error) {
	_, err := s.forPC(ctx)
	if errors.Is(err, ErrNoApproval) {
		return false, nil
	}
	return err == nil, err
}

// forPC is the open approval that this PC may take up as the new device,
// or ErrNoApproval: one that adds another kind of device is not its.
func (s *service) forPC(ctx context.Context) (Carried, error) {
	open, err := s.relay.OpenApproval(ctx)
	if err == nil && open.Adds != "" && open.Adds != format.KindPC {
		return Carried{}, ErrNoApproval
	}
	return open, err
}

// own says whether account is who is signed in.
func (s *service) own(account string) (bool, error) {
	if s.person == nil {
		return true, nil
	}
	who, err := s.person()
	return who == account, err
}

// known has garam asked who is signed in where their sign-in did not keep
// it, as one made by an earlier build did not. The relay keeps the answer.
func (s *service) known(ctx context.Context) error {
	if s.person == nil {
		return nil
	}
	who, err := s.person()
	if err != nil || who != "" {
		return err
	}
	_, err = s.relay.Standing(ctx)
	return err
}

// none says whether err leaves who is signed in without a device here.
func none(err error) bool {
	return errors.Is(err, ErrOff) || errors.Is(err, ErrOtherAccount)
}

// Told implements Service.
func (s *service) Told(ctx context.Context, device format.Hash) error {
	s.change.Lock()
	defer s.change.Unlock()
	d, err := s.load(ctx)
	if err != nil {
		return err
	}
	additions, err := d.additions(device)
	if err != nil {
		return err
	}
	for _, sequence := range additions {
		if err := s.repository.Told(ctx, d.Folder, sequence); err != nil {
			return err
		}
	}
	return nil
}

// ready has the keyring open for a step of the person's, and deletes
// what it did not let go before.
func (s *service) ready(ctx context.Context) error {
	if err := s.keyring.Available(ctx); err != nil {
		return err
	}
	if err := s.keyring.Unlock(ctx); err != nil {
		return err
	}
	s.change.Lock()
	defer s.change.Unlock()
	s.tidy(ctx)
	return nil
}

// leaves are the devices of the list this PC follows, none where it
// follows none.
func (s *service) leaves(ctx context.Context) ([]format.Device, error) {
	d, err := s.load(ctx)
	if none(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var all []format.Device
	for _, id := range d.list.Devices() {
		one, _ := d.list.Device(id)
		all = append(all, one)
	}
	return all, nil
}

// Wake implements Service.
func (s *service) Wake() {
	for _, wake := range []chan struct{}{s.wake, s.wakeAsks} {
		select {
		case wake <- struct{}{}:
		default:
		}
	}
}

// AccountChanged implements Service.
func (s *service) AccountChanged() {
	s.forgetApproval()
	s.look()
}

// TurnOn implements Service.
func (s *service) TurnOn(ctx context.Context, b Begin) error {
	if err := checkNamed(b.Name, b.Role); err != nil {
		return err
	}
	if err := s.ready(ctx); err != nil {
		return err
	}
	if err := s.known(ctx); err != nil {
		return err
	}
	act := Act{Kind: ActTurnOn}
	if b.Anew {
		leaves, err := s.leaves(ctx)
		if err != nil {
			return err
		}
		act = Act{Kind: ActAnew, Leaves: leaves}
	}
	ctx, e, done := s.errand(ctx)
	defer done()
	if err := s.confirmer.Confirm(ctx, act); err != nil {
		return err
	}
	_, err := s.load(ctx)
	if err != nil && !none(err) {
		return err
	}
	account := ""
	if err != nil || b.Anew {
		// Without a new list it answers ErrHasList where there is one, for
		// which nobody signs in.
		if account, err = s.freshly(ctx, func(at Standing, same bool) bool { return b.Anew || same && at.List == nil }); err != nil {
			return err
		}
	}
	if ctx, err = s.commit(ctx, e); err != nil {
		return err
	}
	s.drop()
	s.change.Lock()
	defer s.change.Unlock()
	_, err = s.load(ctx)
	if err != nil && !none(err) {
		return err
	}
	if err != nil || b.Anew {
		if err := s.begin(ctx, b, account); err != nil {
			return err
		}
	} else if err := s.repository.TurnOn(ctx); err != nil {
		return err
	}
	s.look()
	return nil
}

// freshly has this PC signed in as a session that no device of its own
// had before, and answers the account. asks says whether the person has
// to sign in, same being that the session was another device's.
func (s *service) freshly(ctx context.Context, asks func(at Standing, same bool) bool) (string, error) {
	at, err := s.relay.Standing(ctx)
	if err != nil {
		return "", err
	}
	use, err := s.repository.Use(ctx)
	if err != nil {
		return "", err
	}
	if asks(at, use.Claimed != "" && use.Claimed == at.Session) {
		err = s.relay.SignInAgain(ctx, at.Account)
	}
	return at.Account, err
}

// begin begins the account's list with this PC.
func (s *service) begin(ctx context.Context, b Begin, account string) error {
	at, err := s.relay.Standing(ctx)
	if err != nil {
		return err
	}
	if account != "" && at.Account != account {
		return ErrOtherAccount
	}
	if done, err := s.adopt(ctx, at); err != nil || done {
		return err
	}
	var replaces *format.Hash
	if at.List != nil {
		if !b.Anew {
			return ErrHasList
		}
		replaces = &at.List.Hash
	}
	made, err := s.make(ctx, at.Account, b.Name, b.Role)
	if err != nil {
		return err
	}
	list, err := format.Begin(at.Account, s.now().UnixMilli(), made.device, made.approval)
	if err != nil {
		return err
	}
	entry := list.Entries()[0]
	if err := s.repository.Identify(ctx, made.folder, made.device.ID(), &entry); err != nil {
		return err
	}
	if err := s.relay.Begin(ctx, entry, replaces); err != nil {
		// garam may have taken it where its answer was lost: adopt sees
		// that the next time.
		if !unsure(err) {
			s.abandon(ctx, made.folder)
		}
		return err
	}
	return s.list(ctx, made.folder, made.device, []format.Signed{entry})
}

// adopt takes up the list this PC began where garam took its first entry
// and the answer was lost. Any other device that was made is discarded.
func (s *service) adopt(ctx context.Context, at Standing) (bool, error) {
	made, err := s.repository.Devices(ctx, StateMade)
	if err != nil {
		return false, err
	}
	for _, one := range made {
		if one.Entry == nil || at.List == nil || at.Account != one.Account || entryHash(*one.Entry) != at.List.ID {
			if err := s.end(ctx, one.Folder, time.Time{}); err != nil {
				return false, err
			}
			continue
		}
		list, err := format.ReadList(one.Account, []format.Signed{*one.Entry})
		if err != nil {
			return false, err
		}
		self, _ := list.Device(one.Device)
		return true, s.list(ctx, one.Folder, self, list.Entries())
	}
	// From here on one that is made is of this run.
	s.discarded = true
	return false, nil
}

// unsure says whether garam may have done what err answers.
func unsure(err error) bool {
	return away(err) || errorx.IsKind(err, errorx.KindUnknown)
}

// away says whether what err answers may be there later.
func away(err error) bool {
	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) ||
		errorx.IsKind(err, errorx.KindUnavailable)
}

// list makes the device of folder the one this PC is.
func (s *service) list(ctx context.Context, folder string, self format.Device, entries []format.Signed) error {
	f := Followed{Entries: make([]Entry, len(entries))}
	for i, entry := range entries {
		f.Entries[i] = Entry{Signed: entry, Told: true}
	}
	own := Document{Device: self.ID(), Signed: self.KeyDocument, Published: true}
	if err := s.repository.List(ctx, folder, f, own); err != nil {
		return err
	}
	s.sweep(ctx)
	return nil
}

// end ends the device of folder and deletes its keys.
func (s *service) end(ctx context.Context, folder string, removed time.Time) error {
	if err := s.repository.End(ctx, folder, removed); err != nil {
		return err
	}
	s.sweep(ctx)
	return nil
}

// abandon ends a device that was made and is not to be.
func (s *service) abandon(ctx context.Context, folder string) {
	if err := s.end(ctx, folder, time.Time{}); err != nil {
		s.log.WarnContext(ctx, "a device that was not approved is not discarded yet", "err", err)
	}
}

// TurnOff implements Service.
func (s *service) TurnOff(ctx context.Context) error {
	s.drop()
	if err := s.repository.TurnOff(ctx); err != nil {
		return err
	}
	s.look()
	return nil
}

// GoOn implements Service.
func (s *service) GoOn(ctx context.Context) error {
	if _, err := s.load(ctx); err != nil && !errors.Is(err, ErrOff) {
		return err
	}
	from, err := s.repository.Use(ctx)
	if err != nil {
		return err
	}
	if err := s.confirmer.Confirm(ctx, Act{Kind: ActGoOn}); err != nil {
		return err
	}
	if err := s.repository.Go(ctx, from); err != nil {
		return err
	}
	s.look()
	return nil
}

// Forget implements Service.
func (s *service) Forget(ctx context.Context) error {
	if err := s.confirmer.Confirm(ctx, Act{Kind: ActForget}); err != nil {
		return err
	}
	return s.Discard(ctx)
}

// Discard implements Service.
func (s *service) Discard(ctx context.Context) error {
	s.forgetApproval()
	s.change.Lock()
	defer s.change.Unlock()
	listed, err := s.repository.Devices(ctx, StateListed)
	if err != nil {
		return err
	}
	made, err := s.repository.Devices(ctx, StateMade)
	if err != nil {
		return err
	}
	for _, one := range append(listed, made...) {
		if err := s.end(ctx, one.Folder, time.Time{}); err != nil {
			return err
		}
	}
	s.look()
	return nil
}

func checkNamed(name string, role format.Role) error {
	if !format.ValidName(name) {
		return errorx.New(errorx.KindInvalidArgument, "a device's name has 1 to 64 characters that can be seen")
	}
	if !role.Hosts() && !role.Views() {
		return errorx.New(errorx.KindInvalidArgument, "a device is a host, a viewer or both")
	}
	return nil
}
