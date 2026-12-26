package app

import (
	"context"
	"slices"
	"strings"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/lib/card"
	"github.com/garamsh/garam/lib/skilltext"

	cardask "github.com/garamsh/garam/garam-desktop/internal/ask"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/skill"
	"github.com/garamsh/garam/garam-desktop/internal/skill/catalog"
)

// mostFound is how many skills one look answers.
const mostFound = 5

// skillOffers is what can be added to one of the person's own bots: a
// skill of theirs it is not given, and one of the public list they do
// not keep (ADR-0432).
type skillOffers struct {
	kept skill.Service
	// list is the public list, nil where the app reads none.
	list SkillList
	// tongue is the language a public skill is named in, English where
	// nil.
	tongue func(context.Context) Tongue
}

var _ bottool.SkillFinder = skillOffers{}

func (o skillOffers) language(ctx context.Context) Tongue {
	if o.tongue == nil {
		return ""
	}
	return o.tongue(ctx)
}

// has answers the skills kept and those bot is given.
func (o skillOffers) has(ctx context.Context, bot string) (kept, given []skill.Skill, err error) {
	if kept, err = o.kept.List(ctx); err != nil {
		return nil, nil, err
	}
	given, err = o.kept.For(ctx, bot)
	return kept, given, err
}

// copyOf answers where the public skill id is among kept, -1 where it
// is not.
func copyOf(kept []skill.Skill, id string) int {
	return slices.IndexFunc(kept, func(one skill.Skill) bool {
		return one.Kind == skill.KindPublic && one.Source.ID == id
	})
}

func holding(all []skill.Skill, id string) bool {
	return slices.ContainsFunc(all, func(one skill.Skill) bool { return one.ID == id })
}

// Find implements bottool.SkillFinder. Nothing of a list too old to add
// from is found.
func (o skillOffers) Find(ctx context.Context, bot, work string) ([]hubtool.FoundSkill, error) {
	own, err := o.kept.Own(ctx, bot)
	if err != nil || !own {
		return nil, err
	}
	kept, given, err := o.has(ctx, bot)
	if err != nil {
		return nil, err
	}
	// A public skill is matched by its words in either language, and so
	// may stand twice in texts.
	var texts []string
	var of []hubtool.FoundSkill
	for _, one := range kept {
		if !holding(given, one.ID) {
			texts = append(texts, one.Name+" "+one.Summary)
			of = append(of, hubtool.FoundSkill{ID: one.ID, Name: one.Name, Summary: one.Summary, From: string(one.Kind)})
		}
	}
	if o.list != nil {
		if l := o.list.Get(); l.State == catalog.Current {
			tongue := o.language(ctx)
			for _, item := range l.Items {
				if copyOf(kept, item.ID) >= 0 {
					continue
				}
				words := inTongue(item, tongue)
				found := hubtool.FoundSkill{
					ID: item.ID, Name: words.Name, Summary: words.Summary, From: string(skill.KindPublic),
				}
				texts = append(texts, item.Name.Ko+" "+item.Summary.Ko, item.Name.En+" "+item.Summary.En)
				of = append(of, found, found)
			}
		}
	}
	var out []hubtool.FoundSkill
	for _, m := range skilltext.Fit([]string{work}, texts, len(texts)) {
		if len(out) < mostFound && !slices.Contains(out, of[m.Text]) {
			out = append(out, of[m.Text])
		}
	}
	return out, nil
}

// offer answers the skill id as it can be added to bot now. A list that
// was never read, or cannot be, is an error: nothing is known to be
// gone from it.
func (o skillOffers) offer(ctx context.Context, bot, id string) (cardask.Offer, bool, error) {
	var none cardask.Offer
	own, err := o.kept.Own(ctx, bot)
	if err != nil || !own {
		return none, false, err
	}
	kept, given, err := o.has(ctx, bot)
	if err != nil {
		return none, false, err
	}
	if i := slices.IndexFunc(kept, func(one skill.Skill) bool { return one.ID == id }); i >= 0 {
		s := kept[i]
		return cardask.Offer{
			Pin:  cardask.SkillPin{Source: cardask.SkillOwn, ID: s.ID, Version: s.Source.Version, SHA256: s.SHA256},
			Name: s.Name, Summary: s.Summary, From: string(s.Kind), Body: s.Body, Given: holding(given, s.ID),
		}, true, nil
	}
	if o.list == nil || strings.HasPrefix(id, skill.IDPrefix) {
		return none, false, nil
	}
	l := o.list.Get()
	if l.State == catalog.Unreadable || l.ReadAt.IsZero() {
		return none, false, catalog.ErrOld
	}
	i := slices.IndexFunc(l.Items, func(one catalog.Item) bool { return one.ID == id })
	if i < 0 {
		return none, false, nil
	}
	item := l.Items[i]
	words := inTongue(item, o.language(ctx))
	out := cardask.Offer{
		Pin:  cardask.SkillPin{Source: cardask.SkillPublic, ID: item.ID, Version: item.Version, SHA256: item.SHA256},
		Name: words.Name, Summary: words.Summary, From: string(skill.KindPublic), Body: words.Body,
	}
	if i := copyOf(kept, id); i >= 0 {
		// Another text of it is kept: the person takes a new version
		// where they see what changed, and no card does.
		if kept[i].SHA256 != item.SHA256 {
			return none, false, nil
		}
		out.Given = holding(given, kept[i].ID)
	}
	return out, true, nil
}

// add has bot given the text pin names and answers the ID it reads it
// by.
func (o skillOffers) add(ctx context.Context, bot string, pin cardask.SkillPin) (string, error) {
	kept, err := o.kept.List(ctx)
	if err != nil {
		return "", err
	}
	var i int
	var item catalog.Item
	switch pin.Source {
	case cardask.SkillOwn:
		if i = slices.IndexFunc(kept, func(one skill.Skill) bool { return one.ID == pin.ID }); i < 0 {
			return "", card.ErrChanged
		}
	case cardask.SkillPublic:
		if o.list == nil {
			return "", card.ErrChanged
		}
		// Only a list read lately is added from.
		if item, err = o.list.Addable(pin.ID); err != nil {
			return "", err
		}
		if item.Version != pin.Version || item.SHA256 != pin.SHA256 {
			return "", card.ErrChanged
		}
		i = copyOf(kept, pin.ID)
	default:
		return "", card.ErrChanged
	}
	if i < 0 {
		added, err := o.kept.Add(ctx, inTongue(item, o.language(ctx)), skill.Target{Bots: []string{bot}})
		return added.ID, err
	}
	if kept[i].SHA256 != pin.SHA256 {
		return "", card.ErrChanged
	}
	_, err = o.kept.AddTo(ctx, kept[i].ID, bot)
	return kept[i].ID, err
}
