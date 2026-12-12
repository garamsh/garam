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

// Store keeps the last decision fetched for each question.
type Store interface {
	// Get answers what is kept for org, bot and each of checks, in
	// their order; an entry with a zero At is one never fetched.
	Get(ctx context.Context, org, bot string, checks []Check) ([]Entry, error)
	// Put keeps answers as fetched at.
	Put(ctx context.Context, org, bot string, answers []Answer, at time.Time) error
}

// Decision is the combined organization decision on one action.
type Decision struct {
	// Covered says an organization the bot is shown to holds it, so its
	// decision applies. A bot no organization holds is uncovered, and
	// only the PC's rules decide.
	Covered bool
	// Allow is the organization's decision; false where Covered is.
	Allow bool
	// Reason says why a denial stands, for a person to read.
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
	Offline   bool      `json:"offline"`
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

func (s *service) decideAt(ctx context.Context, org, bot string, c Check) (Decision, error) {
	kept, err := s.store.Get(ctx, org, bot, []Check{c})
	if err != nil {
		return Decision{}, err
	}
	known := len(kept) == 1 && !kept[0].At.IsZero()
	if known && s.now().Sub(kept[0].At) < freshFor {
		return Decision{Covered: true, Allow: kept[0].Allow}, nil
	}
	answers, err := s.platform.CheckBot(ctx, org, bot, []Check{c})
	switch {
	case err == nil:
		if err := s.store.Put(ctx, org, bot, answers, s.now()); err != nil {
			return Decision{}, err
		}
		return Decision{Covered: true, Allow: answers[0].Allow}, nil
	case errorx.IsKind(err, errorx.KindNotFound):
		return Decision{}, nil
	case known:
		return Decision{Covered: true, Allow: kept[0].Allow}, nil
	}
	return Decision{
		Covered: true,
		Reason:  "no decision of the organization " + org + " was fetched and garam.sh cannot be reached: " + err.Error(),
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
		o, covered, err := s.viewAt(ctx, org, bot, checks)
		if err != nil {
			return View{}, err
		}
		if covered {
			view.Organizations = append(view.Organizations, o)
		}
	}
	return view, nil
}

func (s *service) viewAt(ctx context.Context, org, bot string, checks []Check) (Organization, bool, error) {
	o := Organization{ID: org}
	for chunk := range slices.Chunk(checks, maxChecks) {
		answers, err := s.platform.CheckBot(ctx, org, bot, chunk)
		switch {
		case err == nil:
			if err := s.store.Put(ctx, org, bot, answers, s.now()); err != nil {
				return o, false, err
			}
		case errorx.IsKind(err, errorx.KindNotFound):
			return o, false, nil
		default:
			o.Offline = true
		}
	}
	kept, err := s.store.Get(ctx, org, bot, checks)
	if err != nil {
		return o, false, err
	}
	if len(kept) != len(checks) {
		return o, false, errors.New("the store answered fewer decisions than asked")
	}
	for i, e := range kept {
		o.Decisions = append(o.Decisions, Verdict{Check: checks[i], Known: !e.At.IsZero(), Allow: e.Allow})
		if e.At.IsZero() {
			o.Decisions[i].Allow = false
			continue
		}
		if o.FetchedAt == nil || e.At.Before(*o.FetchedAt) {
			at := e.At
			o.FetchedAt = &at
		}
	}
	return o, true, nil
}

// maxChecks is the most pairs one request of the platform takes.
const maxChecks = 50
