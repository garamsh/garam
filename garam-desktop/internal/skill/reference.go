package skill

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/garamsh/garam/lib/errorx"
)

// Reference is an organization's skill the person turned on for bots of
// their own (ADR-0431 decision 4). It holds none of the skill's words.
type Reference struct {
	// Account is who accepted it, as the platform names the person. It
	// is theirs alone: another account on this PC is given none of it.
	Account string `json:"-"`
	Org     string `json:"org"`
	Skill   string `json:"skill"`
	// Version is the one the person accepted.
	Version int `json:"version"`
	Target
	CreatedAt time.Time `json:"createdAt"`
}

// Applied is what garam answers of an organization's skill: the words
// of Version, and Latest the version in use.
type Applied struct {
	Draft
	Version int
	Latest  int
}

// Organizations reads organizations' skills as who is signed in.
type Organizations interface {
	// SignedIn asks who that is, once, and answers what reads as them.
	SignedIn(ctx context.Context) (Reader, error)
}

// Reader reads as the account it was answered for, whoever signs in
// after.
type Reader interface {
	// Account is who reads, as the platform names the person.
	Account() string
	// Current answers the version accepted, or the one in use where
	// accepted is 0. One the organization no longer gives is ErrGone.
	Current(ctx context.Context, org, skill string, accepted int) (Applied, error)
}

var (
	// ErrGone is a skill the organization no longer gives this person.
	ErrGone = errorx.NewWithCode(errorx.KindNotFound, "skill.gone",
		"the organization does not use this skill any more", nil)
	// errNoOrganizations is a PC that reads no organization.
	errNoOrganizations = errorx.New(errorx.KindUnavailable, "no organization is read here")
)

// Reading is a Reference and what garam answered of it just now.
type Reading struct {
	Reference
	Applied Applied
	Err     error
}

// readWithin is how long the references of a list are waited for.
const readWithin = 5 * time.Second

// SignedIn asks from who is signed in, waiting readWithin.
func SignedIn(ctx context.Context, from Organizations) (Reader, error) {
	if from == nil {
		return nil, errNoOrganizations
	}
	ctx, cancel := context.WithTimeout(ctx, readWithin)
	defer cancel()
	return from.SignedIn(ctx)
}

// Accepted answers those of refs that account accepted, in their order.
func Accepted(refs []Reference, account string) []Reference {
	return slices.DeleteFunc(slices.Clone(refs), func(r Reference) bool { return r.Account != account })
}

// Read asks as of every reference at once and waits readWithin for them
// all. refs are those as's account accepted, and the readings are in
// their order.
func Read(ctx context.Context, as Reader, refs []Reference) []Reading {
	ctx, cancel := context.WithTimeout(ctx, readWithin)
	defer cancel()
	out := make([]Reading, len(refs))
	var wait sync.WaitGroup
	for i, ref := range refs {
		out[i] = Reading{Reference: ref}
		wait.Go(func() {
			out[i].Applied, out[i].Err = as.Current(ctx, ref.Org, ref.Skill, ref.Version)
		})
	}
	wait.Wait()
	return out
}

func (s *service) References(ctx context.Context) ([]Reference, error) {
	return s.repository.References(ctx)
}

func (s *service) Refer(ctx context.Context, r Reference) error {
	s.writing.Lock()
	defer s.writing.Unlock()
	refs, err := s.repository.References(ctx)
	if err != nil {
		return err
	}
	refs = Accepted(refs, r.Account)
	r.CreatedAt = s.now()
	// One already turned on keeps the bots it reaches.
	if i := referenceOf(refs, r.Org, r.Skill); i >= 0 {
		r.AllBots = r.AllBots || refs[i].AllBots
		r.Bots = slices.Concat(r.Bots, refs[i].Bots)
		r.CreatedAt = refs[i].CreatedAt
	} else if len(refs) >= MaxSkills {
		return ErrTooMany
	}
	return s.put(ctx, refs, r)
}

func (s *service) Retarget(ctx context.Context, account, org, id string, t Target) error {
	return s.referred(ctx, account, org, id, func(refs []Reference, r Reference) error {
		r.Target = t
		return s.put(ctx, refs, r)
	})
}

// TakeVersion changes the version alone, so it asks nothing of the bots
// the reference reaches: one of them may have joined an organization
// since it was chosen.
func (s *service) TakeVersion(ctx context.Context, account, org, id string, version int) error {
	return s.referred(ctx, account, org, id, func(_ []Reference, r Reference) error {
		r.Version = version
		return s.repository.PutReference(ctx, r)
	})
}

// referred hands change the account's reference to the skill, with all
// the account accepted.
func (s *service) referred(ctx context.Context, account, org, id string, change func([]Reference, Reference) error) error {
	s.writing.Lock()
	defer s.writing.Unlock()
	refs, err := s.repository.References(ctx)
	if err != nil {
		return err
	}
	refs = Accepted(refs, account)
	i := referenceOf(refs, org, id)
	if i < 0 {
		return ErrUnknown
	}
	return change(refs, refs[i])
}

// put holds r to the bots it may reach and keeps it. refs is every
// reference r's account accepted.
func (s *service) put(ctx context.Context, refs []Reference, r Reference) error {
	all, err := s.repository.List(ctx)
	if err != nil {
		return err
	}
	others := targets(all, "")
	for _, one := range refs {
		if one.Org != r.Org || one.Skill != r.Skill {
			others = append(others, one.Target)
		}
	}
	if r.Target, err = s.fit(ctx, others, r.Target); err != nil {
		return err
	}
	return s.repository.PutReference(ctx, r)
}

func referenceOf(refs []Reference, org, id string) int {
	return slices.IndexFunc(refs, func(one Reference) bool { return one.Org == org && one.Skill == id })
}

func (s *service) Unrefer(ctx context.Context, account, org, id string) error {
	s.writing.Lock()
	defer s.writing.Unlock()
	return s.repository.RemoveReference(ctx, account, org, id)
}

func (s *service) Left(ctx context.Context, account, org string) error {
	s.writing.Lock()
	defer s.writing.Unlock()
	return s.repository.RemoveOrganization(ctx, account, org)
}

func (s *service) Referred(ctx context.Context, bot string) ([]Reference, error) {
	if !s.own(ctx, bot) {
		return nil, nil
	}
	refs, err := s.repository.References(ctx)
	if err != nil {
		return nil, err
	}
	var this, every []Reference
	for _, one := range refs {
		switch {
		case slices.Contains(one.Bots, bot):
			this = append(this, one)
		case one.AllBots:
			every = append(every, one)
		}
	}
	return append(this, every...), nil
}
