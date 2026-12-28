package registeredbot

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/garamsh/garam/lib/errorx"
)

// Seats implements Service.
func (s *service) Seats(ctx context.Context) ([]SeatView, error) {
	seats, err := s.joinedSeats(ctx)
	if err != nil {
		return nil, err
	}
	all, err := s.repository.List(ctx)
	if err != nil {
		return nil, err
	}
	views := make([]SeatView, 0, len(seats))
	for _, seat := range seats {
		v := SeatView{Seat: seat, Here: seat.PC != nil && seat.PC.ID == s.pc.ID}
		if r, ok := held(all, seat); ok {
			v.Bot, v.Personal, v.Paused = r.Bot, r.Personal, r.Paused
		}
		if v.Here && v.Bot == "" && seat.State == SeatFilled {
			kept, chosen, err := s.repository.Choice(ctx, seat.Organization, seat.ID)
			if err != nil {
				return nil, err
			}
			v.BringAgain = chosen && kept.Version != seat.Running().Version
		}
		views = append(views, v)
	}
	return views, nil
}

// joinedSeats is the seats of the organizations this PC joined. A PC
// that left one follows none of its seats, so nothing connects its bot
// again.
func (s *service) joinedSeats(ctx context.Context) ([]Seat, error) {
	joined, err := s.organizations.IDs(ctx)
	if err != nil || len(joined) == 0 {
		return nil, err
	}
	seats, err := s.platform.Seats(ctx)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(seats, func(seat Seat) bool {
		return !slices.Contains(joined, seat.Organization)
	}), nil
}

// held is the registration of this PC that is seat's: the one of its
// bot, or, for a seat that has none yet, the one of an application made
// before seats, whose identifier the seat took (ADR-0394 decision 22).
func held(all []Registration, seat Seat) (Registration, bool) {
	slug := seat.Slug
	if slug == "" {
		slug = "reg-" + seat.ID
	}
	i := slices.IndexFunc(all, func(r Registration) bool {
		return r.Organization == seat.Organization && r.Slug == slug
	})
	if i < 0 {
		return Registration{}, false
	}
	return all[i], true
}

// syncSeats follows the member's seats, and answers the registrations
// that a seat speaks for, which nothing else is read for. A list that
// cannot be read, and a registration the list says nothing of, change
// nothing (ADR-0394 decision 14).
func (s *service) syncSeats(ctx context.Context) (map[string]bool, error) {
	seats, err := s.joinedSeats(ctx)
	if err != nil {
		return nil, errorx.Wrap(err, "read your seats")
	}
	var failed error
	claimed := map[string]bool{}
	// A bot that one answer holds in a seat is not cut off by another
	// that says it was once taken out.
	filled := map[string]bool{}
	// A seat that is asked or filled keeps what its owner chose for it,
	// whatever an earlier taking out of the same seat says.
	live := map[string]bool{}
	for _, seat := range seats {
		if seat.State == SeatFilled {
			filled[seat.Organization+"/"+seat.Slug] = true
		}
		if seat.State == SeatAsked || seat.State == SeatFilled {
			live[seat.Organization+"/"+seat.ID] = true
		}
	}
	for _, seat := range seats {
		if seat.State == SeatRemoved && filled[seat.Organization+"/"+seat.Slug] {
			continue
		}
		id, err := s.follow(ctx, seat, live[seat.Organization+"/"+seat.ID])
		if id != "" {
			claimed[id] = true
		}
		if err != nil {
			failed = errors.Join(failed, errorx.Wrap(err, fmt.Sprintf("follow the seat %q", seat.Running().Name)))
		}
	}
	return claimed, failed
}

// follow brings this PC to what garam answers of seat, and answers the
// ID of the registration it speaks for, empty for none. again says the
// same seat is also asked or filled, which a taking out of it leaves
// the choice for.
func (s *service) follow(ctx context.Context, seat Seat, again bool) (string, error) {
	all, err := s.repository.List(ctx)
	if err != nil {
		return "", err
	}
	r, ok := held(all, seat)
	if ok {
		before, err := s.askedBefore(ctx, seat, r)
		if err != nil || before {
			return "", err
		}
	}
	// A seat filled since is one accepted since, which connects as any
	// does.
	if ok && r.Held && r.Seat != "" && r.Seat != seat.ID && seat.State == SeatFilled {
		if err := s.release(ctx, &r); err != nil {
			return r.ID, err
		}
	}
	if ok && r.Seat != seat.ID {
		r.Seat = seat.ID
		if err := s.repository.Save(ctx, r); err != nil {
			return r.ID, err
		}
	}
	switch seat.State {
	case SeatAsked:
		return r.ID, s.resume(ctx, seat)
	case SeatApplied:
		return r.ID, nil
	case SeatRemoved:
		if !again {
			if err := s.repository.Forget(ctx, seat.Organization, seat.ID); err != nil {
				return r.ID, err
			}
		}
		if !ok || r.State == StateEnded {
			return r.ID, nil
		}
		return r.ID, s.unlink(ctx, r)
	case SeatFilled:
		return s.run(ctx, seat, r, ok)
	}
	return r.ID, errorx.New(errorx.KindUnavailable, fmt.Sprintf("the organization answered the state %q", seat.State))
}

// askedBefore says r was asked for by the routes of before seats and
// waits for its bot, with nothing chosen for the seat. Its acceptance
// is read by those routes, which make the bot, until it has one.
func (s *service) askedBefore(ctx context.Context, seat Seat, r Registration) (bool, error) {
	if r.Bot != "" || r.State != StateRequested || r.Seat != "" || seat.State == SeatRemoved ||
		(seat.PC != nil && seat.PC.ID != s.pc.ID) {
		return false, nil
	}
	_, chosen, err := s.repository.Choice(ctx, seat.Organization, seat.ID)
	return !chosen, err
}

// run has the bot of a filled seat run on the PC the seat names, and on
// no other. Where the seat names none, the PC that holds the bot says
// it does.
func (s *service) run(ctx context.Context, seat Seat, r Registration, ok bool) (string, error) {
	hasBot := ok && r.Bot != ""
	// A deleted bot's seat is given up, unless the seat runs on another
	// PC, whose bot was not the one deleted.
	if hasBot && r.Gone {
		if seat.PC != nil && seat.PC.ID != s.pc.ID {
			return r.ID, nil
		}
		return r.ID, s.giveUp(ctx, r)
	}
	// Nothing is told of a bot its owner cut off here, and it is not
	// connected again, until they start it (ADR-0434).
	if ok && r.Held {
		return r.ID, nil
	}
	if seat.PC == nil {
		if !hasBot {
			return r.ID, nil
		}
		moved, err := s.platform.Move(ctx, seat.Organization, seat.ID, seat.Slug, "", s.pc)
		if err != nil {
			return r.ID, errorx.Wrap(err, "tell the organization which PC runs the bot")
		}
		if err := sameSeat(moved, seat.Organization, seat.ID); err != nil {
			return r.ID, err
		}
		seat = moved
	}
	if seat.PC == nil || seat.PC.ID != s.pc.ID {
		if !hasBot || r.State == StateEnded {
			return r.ID, nil
		}
		return r.ID, s.pause(ctx, &r, PausedElsewhere)
	}
	if !hasBot {
		return s.make(ctx, seat, r, ok)
	}
	on, known := s.unsandboxed(ctx)
	if on && known {
		// One a Sync already stopped is not stopped twice.
		if r.Paused != PausedDeveloperMode {
			if err := s.hub.Halt(ctx, r.Bot); err != nil {
				return r.ID, err
			}
		}
		return r.ID, s.pause(ctx, &r, PausedDeveloperMode)
	}
	if r.State == StateEnded {
		// A bot that was cut off and is in its seat after all is the
		// same bot, with its memory, connected again. It is left as
		// stopped as it is, for its owner to start.
		r.State, r.EndedAt, r.Disconnected, r.Halted, r.Aside = StateRequested, time.Time{}, false, false, false
		if err := s.repository.Save(ctx, r); err != nil {
			return r.ID, err
		}
	}
	if err := s.pause(ctx, &r, ""); err != nil {
		return r.ID, err
	}
	if err := s.hub.StartOwed(ctx, r.Bot); err != nil {
		return r.ID, errorx.Wrap(err, "start the bot again")
	}
	// Instructions reach the bot only as the version its owner accepted
	// (decision 10).
	terms := seat.Running()
	if terms.Version != r.SoulVersion && terms.Instructions != "" {
		switch err := s.hub.SetSOUL(ctx, r.Bot, terms.Instructions); {
		case errors.Is(err, ErrPending):
		case err != nil:
			return r.ID, errorx.Wrap(err, "give the bot the accepted instructions")
		default:
			// The bot is called by the accepted version's name.
			if err := s.hub.Rename(ctx, r.Bot, terms.Name); err != nil {
				return r.ID, errorx.Wrap(err, "name the bot as its seat does")
			}
			r.SoulVersion, r.SOUL, r.Name = terms.Version, terms.Instructions, terms.Name
			if err := s.repository.Save(ctx, r); err != nil {
				return r.ID, err
			}
		}
	}
	return r.ID, s.activate(ctx, r, Remote{SoulVersion: r.SoulVersion})
}

func (s *service) pause(ctx context.Context, r *Registration, why Paused) error {
	if r.Paused == why {
		return nil
	}
	r.Paused = why
	return s.repository.Save(ctx, *r)
}

// make makes the seat's bot of what the owner chose on this PC. With no
// choice kept it makes none: the owner brings the bot here by choosing.
func (s *service) make(ctx context.Context, seat Seat, r Registration, ok bool) (string, error) {
	kept, chosen, err := s.repository.Choice(ctx, seat.Organization, seat.ID)
	if err != nil || !chosen {
		return r.ID, err
	}
	if err := s.sandboxed(ctx); err != nil {
		return r.ID, err
	}
	terms := seat.Running()
	// The bot is made of the instructions its owner read, and no other.
	if terms.Version != kept.Version {
		return r.ID, ErrSeatChanged
	}
	if kept.Key == "" {
		kept.Key = rand.Text()
		if err := s.repository.Choose(ctx, kept); err != nil {
			return r.ID, err
		}
	}
	bot, err := s.hub.CreateSeatBot(ctx, SeatBot{
		Name: terms.Name, SOUL: terms.Instructions, Choice: kept.Choice, Key: kept.Key,
	})
	if errors.Is(err, ErrBotGone) {
		kept.Key = ""
		err = errors.Join(err, s.repository.Choose(ctx, kept))
	}
	if err != nil {
		return r.ID, err
	}
	if !ok {
		r = Registration{
			ID: rand.Text(), Organization: seat.Organization, Slug: seat.Slug, Name: terms.Name,
			State: StateRequested, SoulVersion: terms.Version, SOUL: terms.Instructions, CreatedAt: s.now().UTC(),
		}
		if err := s.repository.Add(ctx, r); err != nil {
			return "", errors.Join(err, s.hub.Remove(ctx, bot))
		}
	}
	r.Seat, r.Bot, r.Personal, r.Name, r.Gone = seat.ID, bot, kept.Personal, terms.Name, false
	r.SoulVersion, r.SOUL, r.WorkspaceKind = terms.Version, terms.Instructions, kept.WorkspaceKind
	// An application made before seats was cut off or not yet accepted;
	// its bot starts here as a new one does.
	r.State, r.EndedAt, r.Disconnected, r.Halted, r.Paused, r.Aside = StateRequested, time.Time{}, false, false, "", false
	if err := s.repository.Save(ctx, r); err != nil {
		return r.ID, errors.Join(err, s.hub.Remove(ctx, bot))
	}
	if err := s.repository.Forget(ctx, seat.Organization, seat.ID); err != nil {
		return r.ID, err
	}
	// A new bot has had none of the memory garam holds brought to it.
	delete(s.brought, r.ID)
	return r.ID, s.activate(ctx, r, Remote{SoulVersion: r.SoulVersion})
}

// resume sends again an acceptance that was cut short: the one kept
// under the request that still waits, and no other.
func (s *service) resume(ctx context.Context, seat Seat) error {
	if seat.Request == nil {
		return nil
	}
	kept, ok, err := s.repository.Choice(ctx, seat.Organization, seat.ID)
	if err != nil || !ok || kept.Request != seat.Request.ID || kept.Version != seat.Terms.Version {
		return err
	}
	return s.answer(ctx, kept)
}

// answer tells garam the request of kept is accepted, and makes the
// bot.
func (s *service) answer(ctx context.Context, kept Kept) error {
	if err := s.sandboxed(ctx); err != nil {
		return err
	}
	ai, isolation, err := s.hub.Chosen(ctx, kept.Choice)
	if err != nil {
		return err
	}
	seat, err := s.platform.Accept(ctx, kept.Organization, kept.Request, Acceptance{
		Version: kept.Version, PC: s.pc, Isolation: isolation, AI: ai,
	})
	if err != nil {
		if refusedForGood(err) {
			err = errors.Join(err, s.repository.Forget(ctx, kept.Organization, kept.Seat))
		}
		return errorx.Wrap(err, "accept the seat")
	}
	if err := sameSeat(seat, kept.Organization, kept.Seat); err != nil {
		return err
	}
	_, err = s.follow(ctx, seat, false)
	return err
}

// release has the held registration r connect again.
func (s *service) release(ctx context.Context, r *Registration) error {
	if !r.Held {
		return nil
	}
	if err := s.repository.Unhold(ctx, r.ID); err != nil {
		return err
	}
	r.Held = false
	return nil
}

// Started implements Service. It waits for no turn: it writes only what
// no Sync writes, and the next Sync connects the bot.
func (s *service) Started(ctx context.Context, bot string) error {
	r, ok, err := s.repository.ByBot(ctx, bot)
	if err != nil || !ok {
		return err
	}
	return s.release(ctx, &r)
}

// sameSeat refuses an answer that is of another seat than the one
// asked about.
func sameSeat(got Seat, org, id string) error {
	if got.Organization != org || got.ID != id {
		return errorx.New(errorx.KindUnavailable, "the organization answered for another seat")
	}
	return nil
}

// refusedForGood says garam read the answer and will not take it, so
// sending it again would be refused again. Any other failure leaves
// open whether it was taken.
func refusedForGood(err error) bool {
	return errorx.IsKind(err, errorx.KindInvalidArgument) || errorx.IsKind(err, errorx.KindPermissionDenied) ||
		errorx.IsKind(err, errorx.KindNotFound) || errorx.IsKind(err, errorx.KindFailedPrecondition)
}

// seat reads the one seat of org that matches.
func (s *service) seat(ctx context.Context, org string, match func(Seat) bool) (Seat, error) {
	seats, err := s.joinedSeats(ctx)
	if err != nil {
		return Seat{}, err
	}
	i := slices.IndexFunc(seats, func(seat Seat) bool { return seat.Organization == org && match(seat) })
	if i < 0 {
		return Seat{}, ErrSeatChanged
	}
	return seats[i], nil
}

// checked is c with its engine settled, refused where this PC cannot
// fill a seat with it.
func (s *service) checked(ctx context.Context, c Choice) (Choice, error) {
	if err := s.sandboxed(ctx); err != nil {
		return Choice{}, err
	}
	if c.Personal != "" {
		all, err := s.repository.List(ctx)
		if err != nil {
			return Choice{}, err
		}
		if slices.ContainsFunc(all, func(r Registration) bool {
			return r.Bot == c.Personal || (r.Personal == c.Personal && r.State != StateEnded)
		}) {
			return Choice{}, ErrPersonal
		}
	}
	return s.hub.Settle(ctx, c)
}

// Accept implements Service.
func (s *service) Accept(ctx context.Context, org, request string, version int, c Choice) error {
	done, err := s.alone(ctx)
	if err != nil {
		return err
	}
	defer done()
	seat, err := s.seat(ctx, org, func(seat Seat) bool {
		return seat.State == SeatAsked && seat.Request != nil && seat.Request.ID == request && seat.Terms.Version == version
	})
	if err != nil {
		return err
	}
	c, err = s.checked(ctx, c)
	if err != nil {
		return err
	}
	all, err := s.repository.List(ctx)
	if err != nil {
		return err
	}
	// A seat asked again names no bot yet, so what the seat kept one by
	// is read.
	for _, r := range all {
		if r.Organization == org && r.Seat == seat.ID {
			if err := s.release(ctx, &r); err != nil {
				return err
			}
		}
	}
	kept := Kept{Choice: c, Organization: org, Seat: seat.ID, Request: request, Version: version}
	if err := s.repository.Choose(ctx, kept); err != nil {
		return err
	}
	return s.answer(ctx, kept)
}

// Bring implements Service.
func (s *service) Bring(ctx context.Context, org, id string, c Choice) error {
	done, err := s.alone(ctx)
	if err != nil {
		return err
	}
	defer done()
	seat, err := s.seat(ctx, org, func(seat Seat) bool { return seat.ID == id && seat.State == SeatFilled })
	if err != nil {
		return err
	}
	// A move to a PC that may not run the bot leaves it running nowhere,
	// whether or not this PC keeps one.
	if err := s.sandboxed(ctx); err != nil {
		return err
	}
	all, err := s.repository.List(ctx)
	if err != nil {
		return err
	}
	// A bot this PC kept comes back as it was; only a PC with none, or
	// whose bot was deleted, asks what to make it of.
	r, ok := held(all, seat)
	if ok {
		if err := s.release(ctx, &r); err != nil {
			return err
		}
	}
	if !ok || r.Bot == "" || r.Gone {
		if c, err = s.checked(ctx, c); err != nil {
			return err
		}
		kept := Kept{Choice: c, Organization: org, Seat: id, Version: seat.Running().Version}
		if err := s.repository.Choose(ctx, kept); err != nil {
			return err
		}
	}
	// The deleted bot is let go of before the organization is told of this
	// PC: a move that is applied and whose answer is lost leaves the seat
	// here, and a Sync would give it up for that bot.
	if ok && r.Gone {
		r.Seat, r.Bot, r.Gone = id, "", false
		if err := s.repository.Save(ctx, r); err != nil {
			return err
		}
	}
	if seat.PC == nil || seat.PC.ID != s.pc.ID {
		from := ""
		if seat.PC != nil {
			from = seat.PC.ID
		}
		if seat, err = s.platform.Move(ctx, org, id, seat.Slug, from, s.pc); err != nil {
			return errorx.Wrap(err, "bring the bot to this PC")
		}
		if err := sameSeat(seat, org, id); err != nil {
			return err
		}
	}
	_, err = s.follow(ctx, seat, false)
	return err
}

// Decline implements Service.
func (s *service) Decline(ctx context.Context, org, request string, version int) error {
	done, err := s.alone(ctx)
	if err != nil {
		return err
	}
	defer done()
	seat, err := s.seat(ctx, org, func(seat Seat) bool { return seat.Request != nil && seat.Request.ID == request })
	if err != nil {
		return err
	}
	if err := s.platform.Decline(ctx, org, request, version); err != nil {
		return errorx.Wrap(err, "decline the seat")
	}
	return s.repository.Forget(ctx, org, seat.ID)
}

// Apply implements Service.
func (s *service) Apply(ctx context.Context, org string, a Application) error {
	a.Name, a.Instructions = strings.TrimSpace(a.Name), strings.TrimSpace(a.Instructions)
	if a.Seat == "" && (a.Name == "" || a.Instructions == "") {
		return ErrSOUL
	}
	if _, err := s.platform.Apply(ctx, org, a); err != nil {
		return errorx.Wrap(err, "apply for the seat")
	}
	return nil
}

// Withdraw implements Service.
func (s *service) Withdraw(ctx context.Context, org, request string, version int) error {
	if err := s.platform.Withdraw(ctx, org, request, version); err != nil {
		return errorx.Wrap(err, "take the application back")
	}
	return nil
}

// AcceptTerms implements Service.
func (s *service) AcceptTerms(ctx context.Context, org, id string, version int) error {
	done, err := s.alone(ctx)
	if err != nil {
		return err
	}
	defer done()
	seat, err := s.platform.AcceptTerms(ctx, org, id, version)
	if err != nil {
		return errorx.Wrap(err, "accept the new instructions")
	}
	if err := sameSeat(seat, org, id); err != nil {
		return err
	}
	// A choice that waits for its bot is made of what was accepted now.
	kept, ok, err := s.repository.Choice(ctx, org, id)
	if err != nil {
		return err
	}
	if ok {
		kept.Version = seat.Running().Version
		if err := s.repository.Choose(ctx, kept); err != nil {
			return err
		}
	}
	_, err = s.follow(ctx, seat, false)
	return err
}

// DeclineTerms implements Service.
func (s *service) DeclineTerms(ctx context.Context, org, id string, version int) error {
	if _, err := s.platform.DeclineTerms(ctx, org, id, version); err != nil {
		return errorx.Wrap(err, "decline the new instructions")
	}
	return nil
}

// Remove implements Service.
func (s *service) Remove(ctx context.Context, org, id string) error {
	done, err := s.alone(ctx)
	if err != nil {
		return err
	}
	defer done()
	seat, err := s.seat(ctx, org, func(seat Seat) bool { return seat.ID == id && seat.State == SeatFilled })
	if err != nil {
		return err
	}
	if err := s.platform.Remove(ctx, org, id, seat.Slug); err != nil {
		return errorx.Wrap(err, "take the bot out of the seat")
	}
	seat.State = SeatRemoved
	_, err = s.follow(ctx, seat, false)
	return err
}

// BotDeleted implements Service.
func (s *service) BotDeleted(ctx context.Context, bot string) error {
	done, err := s.alone(ctx)
	if err != nil {
		return err
	}
	defer done()
	all, err := s.repository.List(ctx)
	if err != nil {
		return err
	}
	var failed error
	for _, r := range all {
		if r.Bot != bot {
			continue
		}
		if r.State == StateEnded {
			// A deleted bot is not connected again.
			if r.Aside {
				r.Aside = false
				failed = errors.Join(failed, s.repository.Save(ctx, r))
			}
			continue
		}
		r.Gone = true
		if err := s.repository.Save(ctx, r); err != nil {
			failed = errors.Join(failed, err)
			continue
		}
		if r.Paused != PausedElsewhere {
			failed = errors.Join(failed, s.giveUpHere(ctx, r))
		}
	}
	return failed
}

// giveUpHere gives up the seat of r's deleted bot as the organization
// answers it now: a seat that moved to another PC since it was last read
// runs another bot, which is not taken out. A seat that cannot be read
// is left to a later Sync.
func (s *service) giveUpHere(ctx context.Context, r Registration) error {
	if r.Seat == "" {
		return nil
	}
	seat, err := s.seat(ctx, r.Organization, func(seat Seat) bool { return seat.ID == r.Seat })
	switch {
	case errors.Is(err, ErrSeatChanged):
		return nil
	case err != nil:
		return errorx.Wrap(err, "read the deleted bot's seat")
	case seat.State != SeatFilled || (seat.PC != nil && seat.PC.ID != s.pc.ID):
		return nil
	}
	return s.giveUp(ctx, r)
}

// giveUp takes a deleted bot out of the seat it fills. A later Sync
// reads the seat as taken out and ends the registration.
func (s *service) giveUp(ctx context.Context, r Registration) error {
	if r.Seat == "" {
		return nil
	}
	err := s.platform.Remove(ctx, r.Organization, r.Seat, r.Slug)
	if errorx.IsKind(err, errorx.KindNotFound) {
		return nil
	}
	return errorx.Wrap(err, "take the deleted bot out of its seat")
}

// Seated implements Service.
func (s *service) Seated(ctx context.Context, bot string) (bool, error) {
	r, ok, err := s.repository.ByBot(ctx, bot)
	return err == nil && ok && r.Seat != "" && r.State != StateEnded, err
}

// MayStart implements Service.
func (s *service) MayStart(ctx context.Context, bot string) error {
	seated, err := s.Seated(ctx, bot)
	if err != nil || !seated {
		return err
	}
	return s.sandboxed(ctx)
}

// sandboxed refuses a PC that runs bots with no sandbox, or does not
// say that it does not.
func (s *service) sandboxed(ctx context.Context) error {
	if s.hub.OldDaemon(ctx) {
		return ErrDaemonOld
	}
	if on, known := s.unsandboxed(ctx); !known || on {
		return ErrDeveloperMode
	}
	return nil
}

// unsandboxed is whether this PC runs bots with no sandbox or is about
// to, and whether that can be told.
func (s *service) unsandboxed(ctx context.Context) (on, known bool) {
	if s.holds.Load() > 0 {
		return true, true
	}
	return s.hub.DeveloperMode(ctx)
}

// HoldSeats implements Service.
func (s *service) HoldSeats(ctx context.Context) (func(resume bool) error, error) {
	done, err := s.alone(ctx)
	if err != nil {
		return nil, err
	}
	defer done()
	all, err := s.repository.List(ctx)
	if err != nil {
		return nil, err
	}
	s.holds.Add(1)
	release := func(resume bool) error {
		defer s.holds.Add(-1)
		if !resume {
			return nil
		}
		ctx := context.WithoutCancel(ctx)
		done, err := s.alone(ctx)
		if err != nil {
			return err
		}
		defer done()
		return s.unpauseHeld(ctx, all)
	}
	err = s.requireSandboxes(ctx, all)
	if err == nil {
		err = s.keepSandboxed(ctx, all)
	}
	if err != nil {
		s.holds.Add(-1)
		return nil, errors.Join(err, s.unpauseHeld(context.WithoutCancel(ctx), all))
	}
	return release, nil
}

// unpauseHeld gives each seat's registration of before back what paused
// it, where a hold is what changed that. The turn guards it.
func (s *service) unpauseHeld(ctx context.Context, before []Registration) error {
	var failed error
	for _, was := range registeredBots(before) {
		if was.Seat == "" || was.Paused == PausedDeveloperMode {
			continue
		}
		r, ok, err := s.repository.ByBot(ctx, was.Bot)
		if err == nil && ok && r.Paused == PausedDeveloperMode {
			err = s.pause(ctx, &r, was.Paused)
		}
		failed = errors.Join(failed, err)
	}
	return failed
}

// SandboxRegistered implements Service.
func (s *service) SandboxRegistered(ctx context.Context) error {
	done, err := s.alone(ctx)
	if err != nil {
		return err
	}
	defer done()
	all, err := s.repository.List(ctx)
	if err != nil {
		return err
	}
	return s.requireSandboxes(ctx, all)
}

// requireSandboxes has each registered bot of all require a sandbox, and
// stops at the first that cannot be had to. The turn guards it.
func (s *service) requireSandboxes(ctx context.Context, all []Registration) error {
	all = registeredBots(all)
	if len(all) > 0 && s.hub.OldDaemon(ctx) {
		return ErrDaemonOld
	}
	for _, r := range all {
		if err := s.hub.RequireSandbox(ctx, r.Bot); err != nil {
			return errorx.Wrap(err, fmt.Sprintf("keep the registered bot %q in a sandbox", r.Name))
		}
	}
	return nil
}

// registeredBots are the registrations whose bot is registered with an
// organization now, one in a seat or not.
func registeredBots(all []Registration) []Registration {
	return slices.DeleteFunc(slices.Clone(all), func(r Registration) bool {
		return r.Bot == "" || r.State == StateEnded
	})
}

// keepSandboxed has every registered bot require a sandbox, and stops
// the seats' bots on a PC that runs bots with none. It asks garam
// nothing, so a PC cut off or signed out does it too. A bot a change is
// under way for is left to the next time, so that nothing here waits for
// a bot's task.
func (s *service) keepSandboxed(ctx context.Context, all []Registration) error {
	all = registeredBots(all)
	if len(all) == 0 {
		return nil
	}
	var failed error
	for _, r := range all {
		if err := s.hub.RequireSandbox(ctx, r.Bot); err != nil && !errors.Is(err, ErrBotBusy) {
			failed = errors.Join(failed, errorx.Wrap(err, fmt.Sprintf("keep the registered bot %q in a sandbox", r.Name)))
		}
	}
	if on, known := s.unsandboxed(ctx); !on || !known {
		return failed
	}
	for _, r := range all {
		if r.Seat == "" {
			continue
		}
		err := s.hub.Halt(ctx, r.Bot)
		if err == nil {
			err = s.pause(ctx, &r, PausedDeveloperMode)
		}
		if err != nil {
			failed = errors.Join(failed, errorx.Wrap(err, fmt.Sprintf("stop the seat's bot %q", r.Name)))
		}
	}
	return failed
}
