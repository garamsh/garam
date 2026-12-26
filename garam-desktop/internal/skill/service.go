package skill

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/skilltext"
)

// IDPrefix keeps a skill kept here apart from an organization's, whose
// ID is its page's, and from one of the public list.
const IDPrefix = "p-"

// Personal says whether bot is one of the person's own: not one of an
// organization's seat, not one that does a task and not one that reads a
// request from outside.
type Personal func(ctx context.Context, bot string) (bool, error)

// Service is the person's own skills.
type Service interface {
	// List answers every skill kept, the oldest first.
	List(ctx context.Context) ([]Skill, error)
	// Create keeps a skill written here.
	Create(ctx context.Context, d Draft, t Target) (Skill, error)
	// Add keeps a skill from a file, a GitHub address or the public
	// list, at the version c is.
	Add(ctx context.Context, c Content, t Target) (Skill, error)
	// Edit changes the words of a skill written here.
	Edit(ctx context.Context, id string, d Draft) (Skill, error)
	// TakeNew puts c, a later version of the source of the skill id, in
	// place of its text. seen is the Seen of what the person was shown;
	// another is ErrChanged.
	TakeNew(ctx context.Context, id string, c Content, seen string) (Skill, error)
	// Give changes who the skill id reaches.
	Give(ctx context.Context, id string, t Target) (Skill, error)
	// Switch turns the skill id off or on for bot, one of the person's
	// own.
	Switch(ctx context.Context, id, bot string, on bool) (Skill, error)
	// AddTo has the skill id reach bot, one of the person's own, and no
	// other bot it did not reach.
	AddTo(ctx context.Context, id, bot string) (Skill, error)
	// SwitchAll turns the giving of the skill id to all bots off or on.
	SwitchAll(ctx context.Context, id string, on bool) (Skill, error)
	// Delete forgets the skill id.
	Delete(ctx context.Context, id string) error
	// Removed forgets the deleted bot as a chosen bot.
	Removed(bot string)
	// For answers the skills bot is given now and that are not turned
	// off: those given to it, then those given to all the person's bots. A bot that is not one of the
	// person's own, or that cannot be told to be one, is given none.
	For(ctx context.Context, bot string) ([]Skill, error)
	// Own says whether bot is one of the person's own, which alone is
	// given these skills.
	Own(ctx context.Context, bot string) (bool, error)
	// References answers every skill of an organization turned on by any
	// account, the oldest first.
	References(ctx context.Context) ([]Reference, error)
	// Refer turns one on for r.Account at r.Version for the bots of r
	// besides those it reaches already.
	Refer(ctx context.Context, r Reference) error
	// Retarget changes who the reference reaches.
	Retarget(ctx context.Context, account, org, id string, t Target) error
	// TakeVersion keeps version as the one the person accepted.
	TakeVersion(ctx context.Context, account, org, id string, version int) error
	// Unrefer forgets the reference.
	Unrefer(ctx context.Context, account, org, id string) error
	// Left forgets account's references to the organization org, and no
	// other account's.
	Left(ctx context.Context, account, org string) error
	// Referred answers the references of every account that reach bot, as
	// For orders the skills.
	Referred(ctx context.Context, bot string) ([]Reference, error)
}

type service struct {
	repository Repository
	personal   Personal
	now        func() time.Time
	// writing holds a change from the count it is held to until it is
	// kept.
	writing sync.Mutex
}

// NewService returns the service over repository. now is the clock.
func NewService(repository Repository, personal Personal, now func() time.Time) Service {
	return &service{repository: repository, personal: personal, now: now}
}

func (s *service) List(ctx context.Context) ([]Skill, error) {
	return s.repository.List(ctx)
}

func (s *service) Create(ctx context.Context, d Draft, t Target) (Skill, error) {
	return s.keep(ctx, Content{Draft: d, Kind: KindOwn}, t)
}

func (s *service) Add(ctx context.Context, c Content, t Target) (Skill, error) {
	switch c.Kind {
	case KindFile, KindGitHub, KindPublic:
		return s.keep(ctx, c, t)
	}
	return Skill{}, ErrKind
}

func (s *service) keep(ctx context.Context, c Content, t Target) (Skill, error) {
	d, err := checked(c.Draft)
	if err != nil {
		return Skill{}, err
	}
	s.writing.Lock()
	defer s.writing.Unlock()
	all, err := s.repository.List(ctx)
	if err != nil {
		return Skill{}, err
	}
	if len(all) >= MaxSkills {
		return Skill{}, ErrTooMany
	}
	now := s.now()
	made := Skill{
		ID: IDPrefix + uuid.NewString(), Name: d.Name, Summary: d.Summary, Body: d.Body, SHA256: skilltext.Sum(d.Body),
		Kind: c.Kind, Source: c.Source, CreatedAt: now, ChangedAt: now,
	}
	if made.Target, err = s.give(ctx, all, made.ID, t); err != nil {
		return Skill{}, err
	}
	return made, s.repository.Add(ctx, made)
}

func (s *service) Edit(ctx context.Context, id string, d Draft) (Skill, error) {
	d, err := checked(d)
	if err != nil {
		return Skill{}, err
	}
	s.writing.Lock()
	defer s.writing.Unlock()
	kept, _, err := s.get(ctx, id)
	if err != nil {
		return Skill{}, err
	}
	if kept.Kind != KindOwn {
		return Skill{}, ErrNotOwn
	}
	return s.update(ctx, kept, d, kept.Source)
}

func (s *service) TakeNew(ctx context.Context, id string, c Content, seen string) (Skill, error) {
	d, err := checked(c.Draft)
	if err != nil {
		return Skill{}, err
	}
	if Seen(d, c.Source.Version) != seen {
		return Skill{}, ErrChanged
	}
	s.writing.Lock()
	defer s.writing.Unlock()
	kept, _, err := s.get(ctx, id)
	if err != nil {
		return Skill{}, err
	}
	// A new version is of the same source, never a change of kind.
	if kept.Kind == KindOwn || c.Kind != kept.Kind {
		return Skill{}, ErrKind
	}
	return s.update(ctx, kept, d, c.Source)
}

func (s *service) update(ctx context.Context, kept Skill, d Draft, source Source) (Skill, error) {
	kept.Name, kept.Summary, kept.Body, kept.SHA256 = d.Name, d.Summary, d.Body, skilltext.Sum(d.Body)
	kept.Source, kept.ChangedAt = source, s.now()
	return kept, s.repository.Update(ctx, kept)
}

func (s *service) Give(ctx context.Context, id string, t Target) (Skill, error) {
	s.writing.Lock()
	defer s.writing.Unlock()
	kept, all, err := s.get(ctx, id)
	if err != nil {
		return Skill{}, err
	}
	before := kept.Target
	if kept.Target, err = s.give(ctx, all, id, t); err != nil {
		return Skill{}, err
	}
	// What is given anew is on, whatever was turned off before.
	if kept.AllBots && !before.AllBots {
		kept.AllOff, kept.Off = false, nil
	}
	kept.Off = slices.DeleteFunc(kept.Off, func(bot string) bool {
		return slices.Contains(kept.Bots, bot) && !slices.Contains(before.Bots, bot)
	})
	if err := s.repository.SetTarget(ctx, id, kept.Target); err != nil {
		return Skill{}, err
	}
	return kept, s.repository.SetSwitches(ctx, id, kept.AllOff, kept.Off)
}

func (s *service) Switch(ctx context.Context, id, bot string, on bool) (Skill, error) {
	own, err := s.personal(ctx, bot)
	if err != nil {
		return Skill{}, err
	}
	if !own {
		return Skill{}, ErrNotABot
	}
	return s.switched(ctx, id, func(kept *Skill) {
		kept.Off = slices.DeleteFunc(kept.Off, func(one string) bool { return one == bot })
		if !on {
			kept.Off = slices.Sorted(slices.Values(append(kept.Off, bot)))
		}
	})
}

func (s *service) AddTo(ctx context.Context, id, bot string) (Skill, error) {
	own, err := s.personal(ctx, bot)
	if err != nil {
		return Skill{}, err
	}
	if !own {
		return Skill{}, ErrNotABot
	}
	s.writing.Lock()
	defer s.writing.Unlock()
	kept, all, err := s.get(ctx, id)
	if err != nil {
		return Skill{}, err
	}
	kept.Off = slices.DeleteFunc(kept.Off, func(one string) bool { return one == bot })
	// A giving to all bots that is on reaches it once it is not off.
	if !kept.AllBots || kept.AllOff {
		// A giving to all bots that is off reaches nobody, and turning it
		// on would reach every bot: it makes way for this one.
		bots := append(slices.Clone(kept.Bots), bot)
		if kept.Target, err = s.give(ctx, all, id, Target{Bots: bots}); err != nil {
			return Skill{}, err
		}
		kept.AllOff = false
		if err := s.repository.SetTarget(ctx, id, kept.Target); err != nil {
			return Skill{}, err
		}
	}
	return kept, s.repository.SetSwitches(ctx, id, kept.AllOff, kept.Off)
}

func (s *service) SwitchAll(ctx context.Context, id string, on bool) (Skill, error) {
	return s.switched(ctx, id, func(kept *Skill) { kept.AllOff = !on })
}

// switched keeps what of the skill id is off after turn.
func (s *service) switched(ctx context.Context, id string, turn func(*Skill)) (Skill, error) {
	s.writing.Lock()
	defer s.writing.Unlock()
	kept, _, err := s.get(ctx, id)
	if err != nil {
		return Skill{}, err
	}
	turn(&kept)
	return kept, s.repository.SetSwitches(ctx, id, kept.AllOff, kept.Off)
}

func (s *service) Delete(ctx context.Context, id string) error {
	s.writing.Lock()
	defer s.writing.Unlock()
	return s.repository.Remove(ctx, id)
}

func (s *service) Own(ctx context.Context, bot string) (bool, error) {
	return s.personal(ctx, bot)
}

func (s *service) Removed(bot string) {
	s.writing.Lock()
	defer s.writing.Unlock()
	// The deletion is done, whatever becomes of the call that asked it.
	if err := s.repository.RemoveBot(context.Background(), bot); err != nil {
		slog.Warn("the skills of a deleted bot were not forgotten", "bot", bot, "error", err)
	}
}

func (s *service) For(ctx context.Context, bot string) ([]Skill, error) {
	if !s.own(ctx, bot) {
		return nil, nil
	}
	all, err := s.repository.List(ctx)
	if err != nil {
		return nil, err
	}
	var this, every []Skill
	for _, one := range all {
		switch {
		case slices.Contains(one.Off, bot):
		case slices.Contains(one.Bots, bot):
			this = append(this, one)
		case one.AllBots && !one.AllOff:
			every = append(every, one)
		}
	}
	return append(this, every...), nil
}

// own is Own for what a bot is given: one that cannot be told to be the
// person's is not.
func (s *service) own(ctx context.Context, bot string) bool {
	own, err := s.personal(ctx, bot)
	if err != nil {
		slog.WarnContext(ctx, "whether a bot is one of the person's own was not read, so it is given no skill",
			"bot", bot, "error", err)
		return false
	}
	return own
}

// give is fit for the skill id, all being every skill kept. A bot is
// given one account's references at a time, so each account's are
// counted on their own.
func (s *service) give(ctx context.Context, all []Skill, id string, t Target) (Target, error) {
	own := targets(all, id)
	fitted, err := s.fit(ctx, own, t)
	if err != nil {
		return Target{}, err
	}
	refs, err := s.repository.References(ctx)
	if err != nil {
		return Target{}, err
	}
	accounts := map[string][]Target{}
	for _, one := range refs {
		accounts[one.Account] = append(accounts[one.Account], one.Target)
	}
	for _, referred := range accounts {
		_, err := s.fit(ctx, slices.Concat(own, referred), t)
		if errors.Is(err, ErrBotFull) {
			return Target{}, ErrBotFullReferred
		}
		if err != nil {
			return Target{}, err
		}
	}
	return fitted, nil
}

// targets answers who each of all but the skill id reaches.
func targets(all []Skill, id string) []Target {
	out := make([]Target, 0, len(all))
	for _, one := range all {
		if one.ID != id {
			out = append(out, one.Target)
		}
	}
	return out
}

// get answers the skill id and every skill kept.
func (s *service) get(ctx context.Context, id string) (Skill, []Skill, error) {
	all, err := s.repository.List(ctx)
	if err != nil {
		return Skill{}, nil, err
	}
	i := slices.IndexFunc(all, func(one Skill) bool { return one.ID == id })
	if i < 0 {
		return Skill{}, nil, ErrUnknown
	}
	return all[i], all, nil
}

// fit answers t as it is kept, and refuses a bot that is not the
// person's own or that would be given more than MaxForABot. others is
// who every other skill and reference reaches.
func (s *service) fit(ctx context.Context, others []Target, t Target) (Target, error) {
	if t.AllBots {
		t.Bots = nil
	}
	t.Bots = slices.Compact(slices.Sorted(slices.Values(t.Bots)))
	for _, bot := range t.Bots {
		own, err := s.personal(ctx, bot)
		if err != nil {
			return Target{}, err
		}
		if !own {
			return Target{}, ErrNotABot
		}
	}
	every, chosen := 0, map[string]int{}
	for _, one := range others {
		if one.AllBots {
			every++
		}
		for _, bot := range one.Bots {
			chosen[bot]++
		}
	}
	if t.AllBots {
		most := 0
		for _, n := range chosen {
			most = max(most, n)
		}
		if every+most >= MaxForABot {
			return Target{}, ErrBotFull
		}
	}
	for _, bot := range t.Bots {
		if every+chosen[bot] >= MaxForABot {
			return Target{}, ErrBotFull
		}
	}
	return t, nil
}

// lineEnd is a line feed with the carriage returns before it.
var lineEnd = regexp.MustCompile(`\r+\n`)

// Canonical answers d as it is kept. What a person is shown of a text to
// be added is this, so that nothing is changed after.
func Canonical(d Draft) Draft {
	d.Name, d.Summary = strings.TrimSpace(d.Name), strings.TrimSpace(d.Summary)
	d.Body = lineEnd.ReplaceAllString(d.Body, "\n")
	return d
}

// Seen answers the value that stands for the name, the summary, the text
// and the version a person was shown: an addition is refused where one of
// them is another by then.
func Seen(d Draft, version int) string {
	d = Canonical(d)
	// Strings and a number: there is no error to have.
	raw, _ := json.Marshal([]any{d.Name, d.Summary, d.Body, version})
	return skilltext.Sum(string(raw))
}

// checked answers d as it is kept, held to the rules of a skill's text.
func checked(d Draft) (Draft, error) {
	d = Canonical(d)
	return d, Refused(skilltext.Check(skilltext.Text{Name: d.Name, Summary: d.Summary, Body: d.Body}))
}

// Refused answers err, a refusal of lib/skilltext, with the code the
// page words it by.
func Refused(err error) error {
	var text *skilltext.Error
	switch {
	case !errors.As(err, &text):
		return err
	case text.Line > 0:
		return errorx.WrapWithCode(err, "skill.textLine", "the skill is refused",
			map[string]string{"line": strconv.Itoa(text.Line)})
	}
	return errorx.WrapWithCode(err, "skill.text", "the skill is refused", nil)
}
