package remote

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/garamsh/garam/lib/errorx"
	format "github.com/garamsh/garam/lib/remote"
)

// A signed-in phone may ask this PC to show its approval code (ADR-0514).
// The request opens a window and does nothing else: what adds a device is
// what the code and the person's confirmation do.

// ErrNoRequest is a request that is closed, or whose time is over.
var ErrNoRequest = errorx.New(errorx.KindNotFound, "the phone's request is over: press Connect on the phone again")

const (
	// asksAnHour is how many windows requests open in an hour.
	asksAnHour = 5
	// askedName is how many characters of the asking device's name are
	// shown.
	askedName = 100
	// requestLasts is how long a window waits for the person, who has
	// remote use off, before they turn it on.
	requestLasts = format.ApprovalLasts
)

// Request is the window a phone's request opened.
type Request struct {
	ID string
	// Name is what the phone calls itself: words from outside, cut and
	// without line breaks or characters that turn the direction of text.
	Name string
	// On says that remote use is on, so that the code shows with nothing
	// more to ask.
	On bool
}

// window is the one there is. mu guards it.
type window struct {
	Request
	account, session string
	until            time.Time
	// accepted is set while and after the code is being opened, and code is
	// the approval that showed it.
	accepted bool
	code     format.RandomID
}

// Request implements Service.
func (s *service) Request() *Request {
	s.mu.Lock()
	r := s.window
	var view Request
	var account string
	if r != nil && (r.accepted || s.now().Before(r.until)) {
		view, account = r.Request, r.account
	} else {
		r = nil
	}
	s.mu.Unlock()
	if r == nil {
		return nil
	}
	if own, err := s.own(account); err != nil || !own {
		return nil
	}
	return &view
}

// AcceptRequest implements Service.
func (s *service) AcceptRequest(ctx context.Context, id string, b Begin) (Approval, error) {
	r, err := s.accept(id)
	if err != nil {
		return Approval{}, err
	}
	view, err := s.showRequested(ctx, r, b)
	s.mu.Lock()
	if err != nil {
		// The time the person took to be asked is not the window's.
		r.accepted, r.until = false, s.now().Add(requestLasts)
		s.mu.Unlock()
		return Approval{}, err
	}
	r.code = view.ID
	closed := s.window != r
	s.mu.Unlock()
	if !closed {
		return view, nil
	}
	// Closed while the code was being opened: an approval nobody sees would
	// refuse the next request until its time is over.
	if a := s.Approval(); a != nil && a.ID == view.ID {
		if err := s.CancelApproval(ctx); err != nil {
			return Approval{}, err
		}
	}
	return Approval{}, ErrNoRequest
}

func (s *service) accept(id string) (*window, error) {
	if s.Request() == nil {
		return nil, ErrNoRequest
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.window
	if r == nil || r.ID != id || r.accepted {
		return nil, ErrNoRequest
	}
	r.accepted = true
	return r, nil
}

// showRequested turns remote use on where it is off, with all that asks of
// the person, and shows the code for the phone that asked.
func (s *service) showRequested(ctx context.Context, r *window, b Begin) (Approval, error) {
	use, err := s.repository.Use(ctx)
	if err != nil {
		return Approval{}, err
	}
	if !use.On {
		if err := s.TurnOn(ctx, b); err != nil {
			return Approval{}, err
		}
		s.mu.Lock()
		r.On = true
		s.mu.Unlock()
	}
	s.mu.Lock()
	closed := s.window != r
	s.mu.Unlock()
	if closed {
		return Approval{}, ErrNoRequest
	}
	return s.approve(ctx, format.KindPhone, format.WayQR, r.session)
}

// CloseRequest implements Service.
func (s *service) CloseRequest(ctx context.Context, id string, never bool) error {
	s.mu.Lock()
	r := s.window
	s.mu.Unlock()
	if r == nil || r.ID != id {
		r = nil
	}
	if a := s.Approval(); r != nil && a != nil && a.ID == r.code && a.Step != StepDone && a.Step != StepEnded {
		if err := s.CancelApproval(ctx); err != nil {
			return err
		}
	}
	s.mu.Lock()
	if s.window == r {
		s.window = nil
	}
	s.mu.Unlock()
	if never {
		return s.TakeRequests(ctx, false)
	}
	return nil
}

// TakesRequests implements Service.
func (s *service) TakesRequests(ctx context.Context) (bool, error) {
	return s.repository.TakesRequests(ctx)
}

// TakeRequests implements Service.
func (s *service) TakeRequests(ctx context.Context, take bool) error {
	if err := s.repository.TakeRequests(ctx, take); err != nil {
		return err
	}
	// The stream for requests alone opens or closes by it.
	s.lookAsks()
	return nil
}

// asked answers a request, and opens a window for one it takes.
func (s *service) asked(ctx context.Context, a Asked) error {
	answer, r, err := s.consider(ctx, a)
	if err != nil {
		s.log.WarnContext(ctx, "a phone's request was not considered", "err", err)
		answer = AnswerRefused
	}
	if err := s.relay.Answer(ctx, a.ID, answer); err != nil {
		// The phone shows this PC as off, so no window is opened for it.
		s.log.InfoContext(ctx, "a phone's request was not answered", "err", err)
		s.mu.Lock()
		if r != nil && s.window == r {
			s.window = nil
		}
		s.mu.Unlock()
		return nil
	}
	if r == nil {
		return nil
	}
	if s.changed != nil {
		s.changed()
	}
	if s.requested != nil {
		s.requested()
	}
	return nil
}

// consider says what this PC does with a request, and makes the window of
// one it takes.
func (s *service) consider(ctx context.Context, a Asked) (Answer, *window, error) {
	take, err := s.repository.TakesRequests(ctx)
	if err != nil || !take {
		return AnswerRefused, nil, err
	}
	if s.busy() {
		return AnswerRefused, nil, nil
	}
	if s.locked != nil && s.locked(ctx) {
		return AnswerLocked, nil, nil
	}
	account, on, ok, err := s.mayShow(ctx)
	if err != nil || !ok {
		return AnswerRefused, nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	s.askedAt = slices.DeleteFunc(s.askedAt, func(at time.Time) bool { return now.Sub(at).Abs() >= time.Hour })
	if len(s.askedAt) >= asksAnHour {
		return AnswerRefused, nil, nil
	}
	s.askedAt = append(s.askedAt, now)
	s.window = &window{
		Request: Request{ID: a.ID, Name: outside(a.Name), On: on},
		account: account, session: a.Session, until: now.Add(requestLasts),
	}
	return AnswerOpened, s.window, nil
}

// busy says whether a window or an approval is open, which a request does
// not take the place of.
func (s *service) busy() bool {
	if a := s.Approval(); a != nil && a.Step != StepDone && a.Step != StepEnded {
		return true
	}
	s.mu.Lock()
	r := s.window
	var waiting bool
	if r != nil {
		waiting = r.code == format.RandomID{} && (r.accepted || s.now().Before(r.until))
	}
	s.mu.Unlock()
	return waiting
}

// mayShow says whether this PC may show a code as its account stands: it
// is in the list garam holds, or there is none and it follows none, so
// that it begins one. A list that was started anew opens nothing
// (ADR-0447 §1 decision 13).
func (s *service) mayShow(ctx context.Context) (account string, on, ok bool, err error) {
	use, err := s.repository.Use(ctx)
	if err != nil || use.Stopped != "" {
		return "", false, false, err
	}
	at, err := s.relay.Standing(ctx)
	if err != nil {
		return "", false, false, err
	}
	s.change.Lock()
	defer s.change.Unlock()
	d, err := s.load(ctx)
	if none(err) {
		return at.Account, use.On, at.List == nil && !use.On, nil
	}
	if err != nil {
		return "", false, false, err
	}
	_, listed := d.list.Device(d.Device)
	return at.Account, use.On, listed && d.Account == at.Account && at.List != nil && at.List.ID == d.list.ID(), nil
}

// outside makes words from outside fit to be shown in a line.
func outside(name string) string {
	name = strings.Map(func(r rune) rune {
		if unicode.In(r, unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp) {
			return -1
		}
		return r
	}, name)
	if runes := []rune(name); len(runes) > askedName {
		name = string(runes[:askedName])
	}
	return strings.TrimSpace(name)
}

// lookAsks has keepAsked begin again by what is stored now.
func (s *service) lookAsks() {
	s.mu.Lock()
	if s.hangUpAsks != nil {
		s.hangUpAsks()
	}
	s.mu.Unlock()
	select {
	case s.wakeAsks <- struct{}{}:
	default:
	}
}

// keepAsked holds the stream for requests alone while remote use is off
// (ADR-0514).
func (s *service) keepAsked(ctx context.Context) {
	failed := 0
	for ctx.Err() == nil {
		stream, hangUp := context.WithCancel(ctx)
		// Set before what is stored is read, so that a change of it ends
		// whatever began.
		s.mu.Lock()
		s.hangUpAsks = hangUp
		s.mu.Unlock()
		began := s.now()
		err := s.followAsks(stream)
		hangUp()
		if errorx.IsKind(err, errorx.KindUnauthenticated) {
			err = ErrSignedOut
		}
		if errors.Is(err, context.Canceled) {
			err = nil
		}
		if s.now().Sub(began) >= steadyFor {
			failed = 0
		}
		wait := pause(err, failed)
		failed++
		select {
		case <-ctx.Done():
		case <-s.wakeAsks:
			failed = 0
		case <-after(wait):
		}
	}
}

// after is time.After that never comes for a wait of 0.
func after(wait time.Duration) <-chan time.Time {
	if wait == 0 {
		return nil
	}
	return time.After(wait)
}

// followAsks follows the requests to this PC where it takes them: remote
// use off and a person signed in. garam refuses the stream for an account it
// does not offer remote use to. It answers ErrOff where it takes none.
func (s *service) followAsks(ctx context.Context) error {
	use, err := s.repository.Use(ctx)
	if err != nil {
		return err
	}
	take, err := s.repository.TakesRequests(ctx)
	if err != nil {
		return err
	}
	if use.On || !take {
		return ErrOff
	}
	return s.relay.FollowAsks(ctx, func(a Asked) error { return s.asked(ctx, a) })
}
