// Package orgpolicy owns what an organization decides about the bot
// this PC runs for it, a registered bot: whether it may call a tool, reach a site
// or use a secret. The platform's policy service is the only evaluator
// of an organization's policy, so the package asks it and keeps the
// answer with its time, and never evaluates a rule of its own (bot ADR
// 0080, platform ADR-0248, amended by bot ADR 0082). A personal bot is
// bound by none.
package orgpolicy

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/garamsh/garam/lib/errorx"
)

// Action is what an organization decides for a bot.
type Action string

// The actions the platform decides for a bot (ADR-0248 decision 1).
const (
	ToolCall  Action = "tool-call"
	SiteReach Action = "site-reach"
	SecretUse Action = "secret-use"
)

// Check is one question: an action and the tool, host or secret it is
// taken on.
type Check struct {
	Action Action `json:"action"`
	Target string `json:"target"`
}

// Answer is the platform's decision on one Check.
type Answer struct {
	Check
	Allow bool
}

// Platform asks the policy service through garam.sh. A bot the
// organization holds no declaration of is errorx.KindNotFound; bot is
// the name the organization holds it by.
type Platform interface {
	CheckBot(ctx context.Context, org, bot string, checks []Check) ([]Answer, error)
	// Account answers who is signed in, as a stable identifier.
	Account(ctx context.Context) (string, error)
}

// Registered answers the organization a bot is registered with. Only
// a registered bot is bound by an organization's rules; a personal bot
// is governed by its owner alone (garamsh/garam#2481, comment
// 7654545498).
type Registered interface {
	// Registration answers the organization where bot is the active
	// registered bot, and the name that organization holds the bot by.
	// ok is false for a personal bot and for a registration that is
	// not active.
	Registration(ctx context.Context, bot string) (org, name string, ok bool, err error)
}

// Entry is one decision kept with the time it was fetched.
type Entry struct {
	Answer
	At time.Time
}

// Store keeps the last decision fetched for each question, for the
// account that fetched it.
type Store interface {
	// Account answers the account the newest decision kept was fetched
	// for, empty while none is kept.
	Account(ctx context.Context) (string, error)
	// Get answers what is kept for account, org, bot and each of
	// checks, in their order; an entry with a zero At is one never
	// fetched.
	Get(ctx context.Context, account, org, bot string, checks []Check) ([]Entry, error)
	// Put keeps answers as fetched for account at.
	Put(ctx context.Context, account, org, bot string, answers []Answer, at time.Time) error
	// Forget drops every decision kept for org, or every one where org
	// is empty.
	Forget(ctx context.Context, org string) error
}

// Decision is the combined organization decision on one action.
type Decision struct {
	// Covered says the organization the bot is registered with holds
	// it, so its decision applies. A personal bot is uncovered, and
	// only the PC's rules decide.
	Covered bool
	// Allow is the organization's decision; false where Covered is.
	Allow bool
	// Until is when an allowance of the organization stands no longer
	// unless it is asked again, and zero for any other decision.
	Until time.Time
	// Reason says why a denial stands, for a person to read; it is set
	// where the denial rests on no decision of the organization.
	Reason string
}

// Service is the organization decision on a bot.
type Service interface {
	// Decide answers whether the organization a bot is registered with
	// allows action on target, and denies where it denies. It asks
	// the platform unless an answer fetched in the last minute is kept;
	// where the platform cannot be reached, or does not answer in
	// askLimit, it uses the last decision fetched, and denies where none
	// was or it is too old. It answers so though ctx ends meanwhile.
	Decide(ctx context.Context, bot string, action Action, target string) (Decision, error)
	// View answers, for the organization the bot is registered with, the
	// decision on every one of checks and when it was fetched, for the
	// bot's Permissions tab.
	View(ctx context.Context, bot string, checks []Check) (View, error)
	// Forget drops what is kept for org, or for every organization
	// where org is empty: at sign-out, sign-in and leaving, so a
	// decision never outlives the account or the membership it was
	// fetched for.
	Forget(ctx context.Context, org string) error
}

// View is what the organizations decide on one bot.
type View struct {
	Organizations []Organization `json:"organizations"`
}

// Organization is one organization's decisions on a bot.
type Organization struct {
	ID string `json:"id"`
	// FetchedAt is when the oldest decision kept was fetched, and nil
	// while none was.
	FetchedAt *time.Time `json:"fetchedAt"`
	// Offline says garam.sh could not be asked just now, so the
	// decisions are the last fetched.
	Offline bool `json:"offline"`
	// Unknown says the organization answered that it holds no
	// declaration of the bot, so every action is denied.
	Unknown   bool      `json:"unknown"`
	Decisions []Verdict `json:"decisions"`
}

// Verdict is one decision of an organization.
type Verdict struct {
	Check
	// Known says a decision was fetched; where it is not, the action is
	// denied until one is.
	Known bool `json:"known"`
	Allow bool `json:"allow"`
	// Reason says why the action is denied, in the words a denied
	// action is reported with; empty where it is allowed.
	Reason string `json:"reason"`
}

// freshFor is how long a fetched decision stands without asking again,
// so a bot's burst of calls is one request.
const freshFor = time.Minute

// DefaultMaxAge is how long a decision fetched stands while garam.sh
// cannot be reached, where no other is set. Past it the action is
// denied as if none was fetched (bot ADR 0080 decision 4).
const DefaultMaxAge = 24 * time.Hour

// askLimit bounds one asking of the platform, who is signed in
// included, so that what waits for a decision gets the one kept in time.
const askLimit = 10 * time.Second

type service struct {
	platform Platform
	bots     Registered
	store    Store
	now      func() time.Time
	maxAge   time.Duration
	askLimit time.Duration
	// mu holds one change of the store at a time, and guards forgotten,
	// which counts the drops.
	mu        sync.Mutex
	forgotten int
}

// Option changes what NewService makes.
type Option func(*service)

// WithMaxAge sets how long a decision fetched stands while garam.sh
// cannot be reached; zero or less is DefaultMaxAge.
func WithMaxAge(d time.Duration) Option {
	return func(s *service) {
		if d > 0 {
			s.maxAge = d
		}
	}
}

// WithAskLimit sets how long one asking of the platform may take, in
// place of askLimit.
func WithAskLimit(d time.Duration) Option {
	return func(s *service) { s.askLimit = d }
}

// NewService returns the Service asking platform for the organization
// bots names for a registered bot, and keeping decisions in store.
func NewService(platform Platform, bots Registered, store Store, now func() time.Time, options ...Option) Service {
	s := &service{platform: platform, bots: bots, store: store, now: now, maxAge: DefaultMaxAge, askLimit: askLimit}
	for _, option := range options {
		option(s)
	}
	return s
}

func (s *service) Decide(ctx context.Context, bot string, action Action, target string) (Decision, error) {
	org, name, ok, err := s.bots.Registration(ctx, bot)
	if err != nil || !ok {
		return Decision{}, err
	}
	return s.decideAt(ctx, org, name, bot, Check{Action: action, Target: target})
}

// fetched is what asking the platform for checks came to.
type fetched struct {
	answers []Answer
	// at is when they were.
	at time.Time
	// err is why none were, nil where they were.
	err error
	// unknown says the organization holds no declaration of the bot.
	unknown bool
}

// fetch asks the platform for checks and keeps the answers. Each
// answer is matched to its question by action and target, and a
// response that misses one, repeats one or holds one not asked is an
// error, so a decision is never applied to a question it was not made
// for. Where the account changed since the answers kept were fetched,
// those are dropped first. Answers are kept only for an account that was
// signed in before the question and after it, with none dropped between:
// one asked for as another person is not the one's who signed in since.
func (s *service) fetch(ctx context.Context, org, name, bot string, checks []Check) (fetched, error) {
	s.mu.Lock()
	drops := s.forgotten
	s.mu.Unlock()
	asking, cancel := context.WithTimeout(ctx, s.askLimit)
	defer cancel()
	asker, err := s.platform.Account(asking)
	if err != nil {
		return fetched{err: err}, nil
	}
	got, err := s.platform.CheckBot(asking, org, name, checks)
	if errorx.IsKind(err, errorx.KindNotFound) {
		return fetched{unknown: true}, nil
	}
	if err != nil {
		return fetched{err: err}, nil
	}
	ordered, err := match(checks, got)
	if err != nil {
		return fetched{err: err}, nil
	}
	who, err := s.platform.Account(asking)
	if err != nil {
		return fetched{err: err}, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if who != asker || drops != s.forgotten {
		return fetched{err: errors.New("the account changed while the organization was asked")}, nil
	}
	last, err := s.store.Account(ctx)
	if err != nil {
		return fetched{}, err
	}
	if last != "" && last != who {
		if err := s.store.Forget(ctx, ""); err != nil {
			return fetched{}, err
		}
	}
	at := s.now()
	if err := s.store.Put(ctx, who, org, bot, ordered, at); err != nil {
		return fetched{}, err
	}
	return fetched{answers: ordered, at: at}, nil
}

// match answers got in the order of checks, or an error where got is
// not exactly one answer for each.
func match(checks []Check, got []Answer) ([]Answer, error) {
	if len(got) != len(checks) {
		return nil, errors.New("the platform answered a different number of checks than were asked")
	}
	ordered := make([]Answer, len(checks))
	seen := make([]bool, len(checks))
	for _, a := range got {
		i := slices.Index(checks, a.Check)
		if i < 0 || seen[i] {
			return nil, fmt.Errorf("the platform answered %s %q, which was not asked or was answered twice", a.Action, a.Target)
		}
		seen[i], ordered[i] = true, a
	}
	return ordered, nil
}

// The words for why an organization denies; the Permissions tab shows
// the same text a denied action is reported with.
func deniedBy(org string) string { return "the organization " + org + " denies this" }

func doesNotKnow(org string) string { return "the organization " + org + " does not know this bot" }

func noneHeld(org string) string {
	return "no current decision of the organization " + org + " is held and garam.sh cannot be reached"
}

func (s *service) decideAt(ctx context.Context, org, name, bot string, c Check) (Decision, error) {
	account, err := s.store.Account(ctx)
	if err != nil {
		return Decision{}, err
	}
	kept, err := s.store.Get(ctx, account, org, bot, []Check{c})
	if err != nil {
		return Decision{}, err
	}
	known := account != "" && len(kept) == 1 && !kept[0].At.IsZero()
	if known && s.now().Sub(kept[0].At) < freshFor {
		return s.decision(org, kept[0].Allow, kept[0].At), nil
	}
	f, err := s.fetch(ctx, org, name, bot, []Check{c})
	switch {
	case err != nil:
		return Decision{}, err
	case f.unknown:
		return Decision{Covered: true, Reason: doesNotKnow(org)}, nil
	case f.err == nil:
		return s.decision(org, f.answers[0].Allow, f.at), nil
	case known && s.now().Sub(kept[0].At) <= s.maxAge:
		return s.decision(org, kept[0].Allow, kept[0].At), nil
	}
	return Decision{Covered: true, Reason: noneHeld(org)}, nil
}

// decision is what the organization decided, fetched at.
func (s *service) decision(org string, allow bool, at time.Time) Decision {
	if allow {
		return Decision{Covered: true, Allow: true, Until: at.Add(s.maxAge)}
	}
	return Decision{Covered: true, Reason: deniedBy(org)}
}

func (s *service) View(ctx context.Context, bot string, checks []Check) (View, error) {
	org, name, ok, err := s.bots.Registration(ctx, bot)
	if err != nil {
		return View{}, err
	}
	view := View{Organizations: []Organization{}}
	if !ok || len(checks) == 0 {
		return view, nil
	}
	o, err := s.viewAt(ctx, org, name, bot, checks)
	if err != nil {
		return View{}, err
	}
	view.Organizations = append(view.Organizations, o)
	return view, nil
}

func (s *service) viewAt(ctx context.Context, org, name, bot string, checks []Check) (Organization, error) {
	o := Organization{ID: org}
	account, err := s.store.Account(ctx)
	if err != nil {
		return o, err
	}
	kept, err := s.store.Get(ctx, account, org, bot, checks)
	if err != nil {
		return o, err
	}
	// Asking is only for what is not kept or not fresh, so opening the
	// tab again inside the bound shows the kept decisions and their time.
	var stale []Check
	for i, e := range kept {
		if account == "" || e.At.IsZero() || s.now().Sub(e.At) >= freshFor {
			stale = append(stale, checks[i])
		}
	}
	for chunk := range slices.Chunk(stale, maxChecks) {
		f, err := s.fetch(ctx, org, name, bot, chunk)
		if err != nil {
			return o, err
		}
		o.Unknown = o.Unknown || f.unknown
		o.Offline = o.Offline || f.err != nil
	}
	if o.Unknown {
		for _, c := range checks {
			o.Decisions = append(o.Decisions, Verdict{Check: c, Reason: doesNotKnow(org)})
		}
		return o, nil
	}
	if len(stale) > 0 {
		if account, err = s.store.Account(ctx); err != nil {
			return o, err
		}
		if kept, err = s.store.Get(ctx, account, org, bot, checks); err != nil {
			return o, err
		}
	}
	for i, e := range kept {
		// A decision older than the most a PC may use offline stands for
		// nothing, as one never fetched.
		known := account != "" && !e.At.IsZero() && s.now().Sub(e.At) <= s.maxAge
		v := Verdict{Check: checks[i], Known: known, Allow: known && e.Allow}
		switch {
		case !known:
			v.Reason = noneHeld(org)
		case !e.Allow:
			v.Reason = deniedBy(org)
		}
		o.Decisions = append(o.Decisions, v)
		if known && (o.FetchedAt == nil || e.At.Before(*o.FetchedAt)) {
			at := e.At
			o.FetchedAt = &at
		}
	}
	return o, nil
}

func (s *service) Forget(ctx context.Context, org string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.forgotten++
	return s.store.Forget(ctx, org)
}

// maxChecks is the most pairs one request of the platform takes.
const maxChecks = 50
