// Package orgpolicy owns what the organizations this PC joined decide
// about a bot they are shown: whether it may call a tool, reach a site
// or use a secret. The platform's policy service is the only evaluator
// of an organization's policy, so the package asks it and keeps the
// answer with its time, and never evaluates a rule of its own (bot ADR
// 0080, platform ADR-0248).
package orgpolicy

import (
	"context"
	"errors"
	"fmt"
	"slices"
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
// organization holds no declaration of is errorx.KindNotFound.
type Platform interface {
	CheckBot(ctx context.Context, org, bot string, checks []Check) ([]Answer, error)
	// Account answers who is signed in, as a stable identifier.
	Account(ctx context.Context) (string, error)
}

// Shown answers the organizations a bot is shown to.
type Shown interface {
	Showing(ctx context.Context, bot string) ([]string, error)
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
	// Covered says an organization the bot is shown to holds it, so its
	// decision applies. A bot no organization holds is uncovered, and
	// only the PC's rules decide.
	Covered bool
	// Allow is the organization's decision; false where Covered is.
	Allow bool
	// Reason says why a denial stands, for a person to read; it is set
	// where the denial rests on no decision of the organization.
	Reason string
}

// Service is the organization decision on a bot.
type Service interface {
	// Decide answers whether the organizations a bot is shown to allow
	// action on target, and denies where one of them denies. It asks
	// the platform unless an answer fetched in the last minute is kept;
	// where the platform cannot be reached it uses the last decision
	// fetched, and denies where none was.
	Decide(ctx context.Context, bot string, action Action, target string) (Decision, error)
	// View answers, for each organization the bot is shown to, the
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
}

// freshFor is how long a fetched decision stands without asking again,
// so a bot's burst of calls is one request.
const freshFor = time.Minute

type service struct {
	platform Platform
	shown    Shown
	store    Store
	now      func() time.Time
}

// NewService returns the Service asking platform for the organizations
// shown lists, and keeping decisions in store.
func NewService(platform Platform, shown Shown, store Store, now func() time.Time) Service {
	return &service{platform: platform, shown: shown, store: store, now: now}
}

func (s *service) Decide(ctx context.Context, bot string, action Action, target string) (Decision, error) {
	orgs, err := s.shown.Showing(ctx, bot)
	if err != nil {
		return Decision{}, err
	}
	out := Decision{}
	for _, org := range orgs {
		d, err := s.decideAt(ctx, org, bot, Check{Action: action, Target: target})
		if err != nil {
			return Decision{}, err
		}
		if !d.Covered {
			continue
		}
		if !out.Covered || !d.Allow {
			out = d
		}
		if !out.Allow {
			break
		}
	}
	return out, nil
}

// fetched is what asking the platform for checks came to.
type fetched struct {
	answers []Answer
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
// those are dropped first.
func (s *service) fetch(ctx context.Context, org, bot string, checks []Check) (fetched, error) {
	got, err := s.platform.CheckBot(ctx, org, bot, checks)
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
	who, err := s.platform.Account(ctx)
	if err != nil {
		return fetched{err: err}, nil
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
	if err := s.store.Put(ctx, who, org, bot, ordered, s.now()); err != nil {
		return fetched{}, err
	}
	return fetched{answers: ordered}, nil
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

func (s *service) decideAt(ctx context.Context, org, bot string, c Check) (Decision, error) {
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
		return Decision{Covered: true, Allow: kept[0].Allow}, nil
	}
	f, err := s.fetch(ctx, org, bot, []Check{c})
	switch {
	case err != nil:
		return Decision{}, err
	case f.unknown:
		return Decision{Covered: true, Reason: "the organization " + org + " does not know this bot"}, nil
	case f.err == nil:
		return Decision{Covered: true, Allow: f.answers[0].Allow}, nil
	case known:
		return Decision{Covered: true, Allow: kept[0].Allow}, nil
	}
	return Decision{
		Covered: true,
		Reason:  "no decision of the organization " + org + " was fetched and garam.sh cannot be reached: " + f.err.Error(),
	}, nil
}

func (s *service) View(ctx context.Context, bot string, checks []Check) (View, error) {
	orgs, err := s.shown.Showing(ctx, bot)
	if err != nil {
		return View{}, err
	}
	view := View{Organizations: []Organization{}}
	if len(checks) == 0 {
		return view, nil
	}
	for _, org := range orgs {
		o, err := s.viewAt(ctx, org, bot, checks)
		if err != nil {
			return View{}, err
		}
		view.Organizations = append(view.Organizations, o)
	}
	return view, nil
}

func (s *service) viewAt(ctx context.Context, org, bot string, checks []Check) (Organization, error) {
	o := Organization{ID: org}
	for chunk := range slices.Chunk(checks, maxChecks) {
		f, err := s.fetch(ctx, org, bot, chunk)
		if err != nil {
			return o, err
		}
		o.Unknown = o.Unknown || f.unknown
		o.Offline = o.Offline || f.err != nil
	}
	if o.Unknown {
		for _, c := range checks {
			o.Decisions = append(o.Decisions, Verdict{Check: c})
		}
		return o, nil
	}
	account, err := s.store.Account(ctx)
	if err != nil {
		return o, err
	}
	kept, err := s.store.Get(ctx, account, org, bot, checks)
	if err != nil {
		return o, err
	}
	for i, e := range kept {
		known := account != "" && !e.At.IsZero()
		o.Decisions = append(o.Decisions, Verdict{Check: checks[i], Known: known, Allow: known && e.Allow})
		if known && (o.FetchedAt == nil || e.At.Before(*o.FetchedAt)) {
			at := e.At
			o.FetchedAt = &at
		}
	}
	return o, nil
}

func (s *service) Forget(ctx context.Context, org string) error {
	return s.store.Forget(ctx, org)
}

// maxChecks is the most pairs one request of the platform takes.
const maxChecks = 50
