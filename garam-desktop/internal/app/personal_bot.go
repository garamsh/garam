package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/lib/errorx"
)

// PersonalBotService is what the page does with the personal bots this
// PC runs: whether garam answers for each, and switching it on or off.
// It also keeps garam's record of them as bots are made and deleted:
// garam holds the GRN, so this PC keeps no record of its own.
type PersonalBotService struct {
	personal personalBots
	// mu keeps one change of garam's records at a time, so two bots made
	// at once are declared one after the other and a retry never runs
	// across a declaration.
	mu      sync.Mutex
	removed *PersonalRemovals
	// gone are told of a personal bot deleted here.
	gone []func(bot string)

	// over ends with the app, by end, and with it every call to garam
	// that no page waits for. ending keeps a look from being sent once
	// it did, and looks are those being sent.
	over   context.Context
	end    context.CancelFunc
	ending sync.Mutex
	looks  sync.WaitGroup
}

// NewPersonalBotService returns the service over the bots of the
// place, the registrations that make some of them an organization's,
// and garam as the person's account holds their bots.
// removals are the deleted bots whose record garam still holds; nil
// keeps none, which only a test wants. gone are told of each personal
// bot deleted here.
func NewPersonalBotService(bots localBots, names typedNames, registered registeredbot.Service, identity botIdentity, removals *PersonalRemovals, gone ...func(bot string)) *PersonalBotService {
	if removals == nil {
		removals = OpenPersonalRemovals("")
	}
	s := personalServiceFor(personalBots{
		bots: bots, typed: names, registered: registered, account: identity, log: slog.Default().With("component", "personal-bots"), removed: removals,
	})
	s.gone = gone
	return s
}

func personalServiceFor(personal personalBots) *PersonalBotService {
	over, end := context.WithCancel(context.Background())
	return &PersonalBotService{personal: personal, removed: personal.removed, over: over, end: end}
}

// ServiceShutdown ends what is asked of garam and waits for the looks
// being sent and for a retry under way, so that none reads the hub once
// it is closed. A look garam did not take is sent at the next bind.
func (s *PersonalBotService) ServiceShutdown() error {
	s.ending.Lock()
	s.end()
	s.ending.Unlock()
	s.looks.Wait()
	s.mu.Lock()
	defer s.mu.Unlock()
	return nil
}

// whileOpen is ctx until the app ends. Whatever holds mu asks garam by
// it, since ServiceShutdown waits for mu.
func (s *PersonalBotService) whileOpen(ctx context.Context) (context.Context, context.CancelFunc) {
	ctx, stop := context.WithCancel(ctx)
	kept := context.AfterFunc(s.over, stop)
	return ctx, func() { kept(); stop() }
}

// OtherPCBot is a bot garam holds for another of the person's PCs.
type OtherPCBot struct {
	GRN string `json:"grn"`
	// Name is what people read as the bot's name.
	Name string `json:"name"`
	// PC is what its PC is called, empty where garam has no name.
	PC string `json:"pc"`
	// On says that PC last told garam the bot was there.
	On         bool      `json:"on"`
	Registered time.Time `json:"registered"`
}

// OtherPCs answers the bots of the person's other PCs, none while
// nobody is signed in.
func (s *PersonalBotService) OtherPCs(ctx context.Context) ([]OtherPCBot, error) {
	records, err := s.personal.account.OtherPCBots(ctx)
	if errorx.IsKind(err, errorx.KindUnauthenticated) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	bots := make([]OtherPCBot, 0, len(records))
	for _, r := range records {
		bots = append(bots, OtherPCBot{
			GRN: r.GRN, Name: cmp.Or(r.DisplayName, r.Name), PC: r.PCName, On: r.On, Registered: r.Registered,
		})
	}
	return bots, nil
}

// DeleteOtherPC has garam delete its record of another PC's bot. It
// answers false where garam did not answer, so that whether the record
// is deleted is not known. The bot's folders stay on that PC.
func (s *PersonalBotService) DeleteOtherPC(ctx context.Context, grn string) (bool, error) {
	err := s.personal.account.DeleteOtherPCBot(ctx, grn)
	if errors.Is(err, account.ErrDeletionUnknown) {
		return false, nil
	}
	return err == nil, err
}

// PersonalBotSwitch is whether garam answers for a personal bot.
type PersonalBotSwitch struct {
	// Declared says garam holds the bot. A bot made while signed out is
	// declared when the PC next binds the bots.
	Declared bool `json:"declared"`
	// On says garam answers for the bot; false is switched off.
	On bool `json:"on"`
	// SignedOut says nobody is signed in, so there is no switch to show.
	SignedOut bool `json:"signedOut,omitempty"`
}

// Switch reads whether garam answers for the personal bot name.
func (s *PersonalBotService) Switch(ctx context.Context, name string) (PersonalBotSwitch, error) {
	if err := s.local(ctx, name); err != nil {
		return PersonalBotSwitch{}, err
	}
	held, err := s.personal.held(ctx)
	if errorx.IsKind(err, errorx.KindUnauthenticated) {
		return PersonalBotSwitch{SignedOut: true}, nil
	}
	if err != nil {
		return PersonalBotSwitch{}, err
	}
	record, found := held[name]
	if !found {
		return PersonalBotSwitch{}, nil
	}
	return PersonalBotSwitch{Declared: true, On: !record.Off}, nil
}

// SetOn switches the personal bot name on or off and answers it as
// garam now holds it. A bot garam holds none of is declared first, so
// the switch is never lost.
func (s *PersonalBotService) SetOn(ctx context.Context, name string, on bool) (PersonalBotSwitch, error) {
	ctx, stop := s.whileOpen(ctx)
	defer stop()
	if err := s.local(ctx, name); err != nil {
		return PersonalBotSwitch{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	held, err := s.personal.held(ctx)
	if err != nil {
		return PersonalBotSwitch{}, err
	}
	record, found := held[name]
	if !found {
		if s.removed.holds(name) {
			return PersonalBotSwitch{}, errorx.New(errorx.KindFailedPrecondition, "garam still holds a bot of this name that was deleted")
		}
		grn, err := s.personal.declare(ctx, name)
		if err != nil {
			return PersonalBotSwitch{}, err
		}
		record = account.PersonalBot{Name: name, GRN: grn}
	}
	switched, err := s.personal.account.SwitchPersonalBot(ctx, record.GRN, on)
	if err != nil {
		return PersonalBotSwitch{}, err
	}
	return PersonalBotSwitch{Declared: true, On: !switched.Off}, nil
}

// local is nil for a bot of this PC that is personal, and not found for
// any other: the switch is for the person's own bots here.
func (s *PersonalBotService) local(ctx context.Context, name string) error {
	names, err := s.personal.names(ctx)
	if err != nil {
		return err
	}
	if !slices.Contains(names, name) {
		return errorx.New(errorx.KindNotFound, "no personal bot of this name")
	}
	return nil
}

// personalRecord is how the page's services keep garam's record of the
// personal bots as they are made and deleted. A call that fails leaves
// the bot made or deleted, and says so on the page (Trouble): a record
// garam still holds for a deleted bot is kept in a list and deleted at
// the next start or sign-in, and one that was not declared is declared
// at the next bind.
type personalRecord interface {
	// made has garam hold a new record for the bot name just made, once
	// for each bot made. A record garam holds of that name for this PC
	// belongs to a bot deleted before, never to this one: it is deleted
	// first, so the bot gets a GRN of its own with none of the old
	// grants. Another PC's of the name is left as it is.
	made(ctx context.Context, name string)
	// redrawn has garam hold the look the bot name is now drawn with. It
	// waits for no answer: one garam does not take in time is sent again
	// at the next bind.
	redrawn(ctx context.Context, name string)
	// isPersonal says whether name is a personal bot, which only a bot
	// not yet deleted can be told by.
	isPersonal(ctx context.Context, name string) bool
	// deleted deletes garam's records of the personal bot name that was
	// deleted, those that name this PC and those that name none, or
	// keeps the name to delete them later.
	deleted(ctx context.Context, name string)
}

var _ personalRecord = (*PersonalBotService)(nil)

// PersonalBotTrouble is what garam's record of the personal bots is
// missing, as the page shows it.
type PersonalBotTrouble struct {
	// Undeclared are the personal bots garam holds none for.
	Undeclared []string `json:"undeclared"`
	// Undeleted are the deleted bots whose record garam still holds.
	Undeleted []string `json:"undeleted"`
}

// Trouble reads what garam's record of the personal bots is missing. It
// first takes up the deletions that failed, which a sign-in or a start
// has to retry, and declares none: a bot is declared as it is made and
// at each bind.
func (s *PersonalBotService) Trouble(ctx context.Context) (PersonalBotTrouble, error) {
	ctx, stop := s.whileOpen(ctx)
	defer stop()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.settle(ctx)
	trouble := PersonalBotTrouble{Undeclared: []string{}, Undeleted: s.removed.names()}
	names, err := s.personal.names(ctx)
	if err != nil {
		return trouble, err
	}
	trouble.Undeleted = slices.DeleteFunc(trouble.Undeleted, func(name string) bool { return slices.Contains(names, name) })
	held, err := s.personal.held(ctx)
	if err != nil {
		// A PC signed out or out of reach knows nothing of what garam
		// holds: the bots are not told undeclared for it.
		return trouble, nil
	}
	for _, name := range names {
		if _, ok := held[name]; !ok || s.removed.holds(name) {
			trouble.Undeclared = append(trouble.Undeclared, name)
		}
	}
	return trouble, nil
}

// Retry takes up the deletions that failed and declares every personal
// bot: one garam holds none for is recorded, and the others' records
// take the name this session signed in with (ADR-0400). The app calls
// it at start and after a sign-in.
func (s *PersonalBotService) Retry(ctx context.Context) {
	ctx, stop := s.whileOpen(ctx)
	defer stop()
	s.mu.Lock()
	defer s.mu.Unlock()
	names, err := s.personal.names(ctx)
	if err != nil {
		s.warn(ctx, "the personal bots were not read", "", err)
		return
	}
	// The declarations tell whether garam reads PCs, which a deletion
	// asks.
	waiting := s.removed.names()
	for _, name := range names {
		s.declare(ctx, name)
	}
	s.settle(ctx)
	for _, name := range names {
		if slices.Contains(waiting, name) {
			s.declare(ctx, name)
		}
	}
}

func (s *PersonalBotService) made(ctx context.Context, name string) {
	ctx, stop := s.whileOpen(ctx)
	defer stop()
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.isPersonal(ctx, name) {
		return
	}
	s.removed.add(name)
	s.settle(ctx)
	s.declare(ctx, name)
}

// redrawnLimit is how long garam has to take a look.
const redrawnLimit = 30 * time.Second

// redrawn reads the look once it holds mu, so of two changes made one
// after the other garam is left with the later.
func (s *PersonalBotService) redrawn(ctx context.Context, name string) {
	s.ending.Lock()
	defer s.ending.Unlock()
	if s.over.Err() != nil {
		return
	}
	s.looks.Go(func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		ctx, stop := s.whileOpen(ctx)
		defer stop()
		ctx, late := context.WithTimeout(ctx, redrawnLimit)
		defer late()
		if s.isPersonal(ctx, name) {
			s.declare(ctx, name)
		}
	})
}

// declare has garam hold the personal bot name for this PC, unless it
// still holds the record of a bot of that name deleted before.
func (s *PersonalBotService) declare(ctx context.Context, name string) {
	if s.removed.holds(name) {
		return
	}
	if _, err := s.personal.declare(ctx, name); err != nil {
		s.warn(ctx, "a personal bot was not declared", name, err)
	}
}

// PersonalRecords is garam's records of the personal bots as the core
// reads them, bound to no page.
type PersonalRecords struct{ service *PersonalBotService }

// RecordsOf is the records s keeps.
func RecordsOf(s *PersonalBotService) PersonalRecords { return PersonalRecords{service: s} }

// Record answers the GRN of the personal bot name's record at garam,
// declaring one where this PC has none.
func (p PersonalRecords) Record(ctx context.Context, name string) (string, error) {
	s := p.service
	bots, err := s.personal.account.PersonalBots(ctx)
	if err != nil {
		return "", err
	}
	for _, b := range bots {
		if b.Name == name {
			return b.GRN, nil
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.removed.holds(name) {
		return "", errorx.New(errorx.KindNotFound, "the bot is deleted")
	}
	return s.personal.declare(ctx, name)
}

func (s *PersonalBotService) isPersonal(ctx context.Context, name string) bool {
	names, err := s.personal.names(ctx)
	if err != nil {
		s.warn(ctx, "the personal bots were not read", name, err)
		return false
	}
	return slices.Contains(names, name)
}

func (s *PersonalBotService) deleted(ctx context.Context, name string) {
	for _, told := range s.gone {
		told(name)
	}
	ctx, stop := s.whileOpen(ctx)
	defer stop()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.removed.add(name)
	s.settle(ctx)
}

// settle deletes every record of each name in the list that names this
// PC or none, so that a new bot of the name is given none of them, and
// takes the name off it. A name stays where garam is not reached, where
// the person is signed out, and where garam reads no PC and holds
// several of the name: one of them may be another PC's, and which is
// not told until it reads PCs. A record a local bot of another
// name has the GRN of is not deleted, which is the one rule for a GRN
// two bots would share: the name comes off the list, the record stays.
// A bot of the name made since is declared once the old record is gone.
func (s *PersonalBotService) settle(ctx context.Context) {
	s.settleBeside(ctx, s.personal.names)
}

// forsaken is deleted for a bot that goes with its disk, on a PC whose
// daemon is not reached: no bot is left there for a record to be shared
// with, so garam's are deleted without asking for them.
func (s *PersonalBotService) forsaken(ctx context.Context, name string) {
	for _, told := range s.gone {
		told(name)
	}
	ctx, stop := s.whileOpen(ctx)
	defer stop()
	s.mu.Lock()
	defer s.mu.Unlock()
	// The names are the hub's, and one may be that of a bot of another PC:
	// a record that names no PC is not taken for this one's.
	s.removed.addHere(name)
	s.settleBeside(ctx, func(context.Context) ([]string, error) { return nil, nil })
}

// settleBeside is settle with the local bots that local answers.
func (s *PersonalBotService) settleBeside(ctx context.Context,
	local func(context.Context) ([]string, error)) {
	pending := s.removed.names()
	if len(pending) == 0 {
		return
	}
	records, err := s.personal.account.PersonalBotRecords(ctx)
	if err != nil {
		s.warn(ctx, "the personal bots garam holds were not read", "", err)
		return
	}
	names, err := local(ctx)
	if err != nil {
		s.warn(ctx, "the personal bots were not read", "", err)
		return
	}
	for _, name := range pending {
		done := true
		here := s.removed.onlyHere(name)
		of := slices.DeleteFunc(slices.Clone(records), func(b account.PersonalBot) bool {
			return b.Name != name || here && b.PC == ""
		})
		if len(of) > 1 && s.personal.account.ReadsNoPC() {
			s.personal.log.WarnContext(ctx, "a deleted bot's records are kept: garam holds several of the name and does not say which PC each is of", "bot", name)
			continue
		}
		for _, record := range of {
			if s.sharedWithOther(records, names, record, name) {
				s.personal.log.ErrorContext(ctx, "a deleted bot's record is kept: another local bot has the same GRN", "bot", name, "grn", record.GRN)
				continue
			}
			if err := s.personal.account.DeletePersonalBot(ctx, record.GRN); err != nil {
				s.warn(ctx, "a personal bot's declaration was not deleted with it", name, err)
				done = false
			}
		}
		if done {
			s.removed.drop(name)
		}
	}
}

// sharedWithOther says whether a local personal bot of another name
// than name is held by the GRN of record.
func (s *PersonalBotService) sharedWithOther(records []account.PersonalBot, local []string, record account.PersonalBot, name string) bool {
	return slices.ContainsFunc(records, func(other account.PersonalBot) bool {
		return other.GRN == record.GRN && other.Name != name && slices.Contains(local, other.Name)
	})
}

// warn logs a failure to keep garam's record, except for a PC signed
// out, which holds no record to keep.
func (s *PersonalBotService) warn(ctx context.Context, what, name string, err error) {
	if errorx.IsKind(err, errorx.KindUnauthenticated) || s.over.Err() != nil {
		return
	}
	s.personal.log.WarnContext(ctx, what, "bot", name, "error", err)
}

// PersonalRemovals are the names of deleted personal bots whose record
// garam may still hold, kept in a file so that a restart does not
// forget them. A name on it is bound to no bot and declared for none
// until the record is deleted. A file that cannot be written leaves the
// names in memory, which holds until the app ends.
//
// Both that declare the bots, a bind and the page's changes, have it, so
// it also keeps, in memory alone, what garam last took of each record.
type PersonalRemovals struct {
	mu   sync.Mutex
	path string
	set  map[string]struct{}
	// here are the names of set whose records are deleted only where they
	// name this PC. They are kept in a file of their own.
	here map[string]struct{}
	last map[string]takenShown
}

// takenShown is what garam took for the record grn.
type takenShown struct {
	grn   string
	shown account.Shown
}

// took keeps that garam took shown for the bot name, whose record is
// grn.
func (r *PersonalRemovals) took(name, grn string, shown account.Shown) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.last[name] = takenShown{grn: grn, shown: shown}
}

// tookUnknown forgets what garam took last for the bot name.
func (r *PersonalRemovals) tookUnknown(name string) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.last, name)
}

// tookLast says whether shown is what garam last took for the bot name,
// whose record is grn, since the app began.
func (r *PersonalRemovals) tookLast(name, grn string, shown account.Shown) bool {
	if r == nil {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.last[name] == takenShown{grn: grn, shown: shown}
}

// OpenPersonalRemovals reads the names kept in the file at path; an
// empty path keeps them in memory only.
func OpenPersonalRemovals(path string) *PersonalRemovals {
	r := &PersonalRemovals{path: path, set: map[string]struct{}{}, here: map[string]struct{}{}, last: map[string]takenShown{}}
	if path != "" {
		readNames(path, r.set)
		readNames(path+hereSuffix, r.here)
	}
	return r
}

// hereSuffix is of the file of the names that are deleted here alone.
const hereSuffix = ".here"

func readNames(path string, into map[string]struct{}) {
	data, err := os.ReadFile(path) //nolint:gosec // the app's own
	if err != nil {
		return
	}
	var names []string
	if json.Unmarshal(data, &names) == nil {
		for _, n := range names {
			into[n] = struct{}{}
		}
	}
}

func (r *PersonalRemovals) names() []string {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Sorted(maps.Keys(r.set))
}

func (r *PersonalRemovals) holds(name string) bool {
	if r == nil {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.set[name]
	return ok
}

func (r *PersonalRemovals) add(name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.set[name] = struct{}{}
	delete(r.here, name)
	r.save()
}

// addHere is add of a name whose records are deleted only where they name
// this PC.
func (r *PersonalRemovals) addHere(name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.set[name]; !ok {
		r.here[name] = struct{}{}
	}
	r.set[name] = struct{}{}
	r.save()
}

func (r *PersonalRemovals) onlyHere(name string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.here[name]
	return ok
}

func (r *PersonalRemovals) drop(name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.set, name)
	delete(r.here, name)
	r.save()
}

func (r *PersonalRemovals) save() {
	if r.path == "" {
		return
	}
	// The names that are held to this PC go first: one that is pending
	// without its mark would be deleted for every PC's.
	writeNames(r.path+hereSuffix, r.here)
	writeNames(r.path, r.set)
}

func writeNames(path string, names map[string]struct{}) {
	data, err := json.Marshal(slices.Sorted(maps.Keys(names)))
	if err == nil {
		err = os.WriteFile(path+".tmp", data, 0o600)
	}
	if err == nil {
		err = os.Rename(path+".tmp", path)
	}
	if err != nil {
		slog.Warn("the deleted bots whose records garam holds are kept in memory alone", "error", err)
	}
}
