package ask

import (
	"context"
	"slices"
	"strconv"

	"github.com/garamsh/garam/lib/card"
)

// SkillSource says where a card's skill is read from.
type SkillSource string

// The sources of a card's skill: the owner's own skills and garam's
// public list.
const (
	SkillOwn    SkillSource = "own"
	SkillPublic SkillSource = "public"
)

// SkillPin names one text of a skill: a press adds that one and no
// other.
type SkillPin struct {
	Source  SkillSource `json:"source"`
	ID      string      `json:"id"`
	Version int         `json:"version"`
	SHA256  string      `json:"sha256"`
	// Added is the ID the bot reads it by, set once it is added.
	Added string `json:"added,omitempty"`
}

// Offer is a skill that can be added to a bot, as it is now.
type Offer struct {
	Pin           SkillPin
	Name, Summary string
	// From is where the card says it comes from: public, github, file or
	// own.
	From string
	// Body is the text a press would add.
	Body string
	// Given is set where the bot is given it already.
	Given bool
}

// The facts of a skill card's choice besides card.FactName.
const (
	FactSource  = "source"
	FactSummary = "summary"
	FactVersion = "version"
	FactSHA256  = "sha256"
)

// skillFacts is what garam says of the skills still to be had. A choice
// whose skill is gone has none, and a card of none is gone itself.
func skillFacts(_ *Service, ctx context.Context, w World, r Row, e effect) ([]card.Fact, error) {
	var facts []card.Fact
	for i, pin := range e.Skills {
		offer, ok, err := w.Skill(ctx, r.Bot, pin.ID)
		if err != nil {
			return nil, err
		}
		if !ok || offer.Pin.Source != pin.Source {
			continue
		}
		of := strconv.Itoa(i)
		for _, f := range []card.Fact{
			{Name: card.FactName, Value: offer.Name},
			{Name: FactSummary, Value: offer.Summary},
			{Name: FactSource, Value: offer.From},
			{Name: FactVersion, Value: strconv.Itoa(offer.Pin.Version)},
			{Name: FactSHA256, Value: offer.Pin.SHA256},
		} {
			if f.Value != "" {
				f.Of = of
				facts = append(facts, f)
			}
		}
	}
	if len(facts) == 0 {
		return nil, errGone
	}
	return facts, nil
}

// skillCurrent pins each skill at the text it now has. A card whose
// digest so changes refuses the press that saw the text before.
func skillCurrent(ctx context.Context, w World, bot string, e effect) (effect, error) {
	pins := slices.Clone(e.Skills)
	for i, pin := range pins {
		offer, ok, err := w.Skill(ctx, bot, pin.ID)
		if err != nil {
			return e, err
		}
		if ok && offer.Pin.Source == pin.Source {
			pins[i] = offer.Pin
		}
	}
	e.Skills = pins
	return e, nil
}

// skillPress adds the skill pressed to the bot that asked, and to no
// other.
func skillPress(s *Service, ctx context.Context, r Row, e effect, a card.Answer, w *Writes) error {
	if a.Action != card.Accept || a.Pick == "" {
		return nil
	}
	i, err := strconv.Atoi(a.Pick)
	if err != nil || i < 0 || i >= len(e.Skills) || e.Bot != r.Bot {
		return card.ErrAnswer
	}
	id, err := s.world.AddSkill(ctx, e.Bot, e.Skills[i])
	if err != nil {
		return err
	}
	e.Skills = slices.Clone(e.Skills)
	e.Skills[i].Added = id
	w.Effect, err = encoded(e)
	return err
}

// SkillText answers the text the skill in place pick of the card id
// would add, which the owner reads before adding it.
func (s *Service) SkillText(ctx context.Context, id, pick string) (string, error) {
	r, err := s.repository.Get(ctx, id)
	if err != nil {
		return "", err
	}
	e, err := decoded(r.Effect)
	if err != nil {
		return "", err
	}
	i, err := strconv.Atoi(pick)
	if r.Kind != card.KindSkill || err != nil || i < 0 || i >= len(e.Skills) {
		return "", ErrUnknown
	}
	offer, ok, err := s.world.Skill(ctx, r.Bot, e.Skills[i].ID)
	if err != nil {
		return "", err
	}
	// Another text than the one the card is of is not shown as it.
	if !ok || offer.Pin.Source != e.Skills[i].Source || offer.Pin.SHA256 != e.Skills[i].SHA256 {
		return "", card.ErrChanged
	}
	return offer.Body, nil
}
