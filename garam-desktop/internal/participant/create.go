package participant

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/garamsh/garam/garam-desktop/internal/engine"
	"github.com/garamsh/garam/lib/errorx"
)

// IDMax is the most characters of an identifier, so that a bot's is
// also its Bot object's name (ADR-0219 decision 4).
const IDMax = 63

// suffixes bounds the search for a free identifier.
const suffixes = 1000

// DefaultRole is the role a bot gets when it is given none, which makes
// it the owner's assistant. The daemon refuses a Bot with no role, and
// the page asks for none.
const DefaultRole = "assistant"

func (s *service) EnsureOwner(ctx context.Context, name string) error {
	err := s.repository.Add(ctx, Participant{ID: OwnerID, Kind: KindPerson, Name: name})
	if errors.Is(err, ErrTaken) {
		return nil
	}
	return err
}

// EnsureCorrespondent keeps id as a person standing for people outside
// this PC.
func (s *service) EnsureCorrespondent(ctx context.Context, id, name string) error {
	if id == OwnerID {
		return ErrTaken
	}
	err := s.repository.Add(ctx, Participant{ID: id, Kind: KindPerson, Name: name, Role: "organization"})
	if errors.Is(err, ErrTaken) {
		return nil
	}
	return err
}

// CreateBot takes the first identifier made from the display name that
// neither the hub nor the daemon holds.
func (s *service) CreateBot(ctx context.Context, bot NewBot) (_ Participant, err error) {
	unlock, err := s.repository.Lock(ctx)
	if err != nil {
		return Participant{}, err
	}
	defer func() { err = errors.Join(err, unlock()) }()
	return s.create(ctx, bot)
}

// create is CreateBot under the lock the caller holds.
func (s *service) create(ctx context.Context, bot NewBot) (Participant, error) {
	name := strings.TrimSpace(bot.Name)
	if name == "" {
		return Participant{}, ErrNoName
	}
	if len(bot.Look) > LookMax {
		return Participant{}, ErrLongLook
	}
	bot.Role = strings.TrimSpace(bot.Role)
	if bot.Role == "" {
		bot.Role = DefaultRole
	}
	if bot.Harness == "" {
		bot.Harness = engine.Default
	}
	runsOn, err := engine.Lookup(bot.Harness)
	if err != nil {
		return Participant{}, err
	}
	if !runsOn.HasModel(bot.Model) {
		return Participant{}, errorx.Wrap(engine.ErrUnknownModel,
			fmt.Sprintf("engine %q, model %q", bot.Harness, bot.Model))
	}
	if !runsOn.HasModel(bot.WorkerModel) {
		return Participant{}, errorx.Wrap(engine.ErrUnknownModel,
			fmt.Sprintf("engine %q, worker model %q", bot.Harness, bot.WorkerModel))
	}
	// A bot of this PC reaches its model with the user's own login, so
	// the model's hosts are what it may reach.
	if len(bot.Internet) == 0 {
		bot.Internet = runsOn.Hosts
	}
	if len(bot.Internet) == 0 {
		return Participant{}, errorx.Wrap(ErrNoHosts, fmt.Sprintf("engine %q", bot.Harness))
	}
	if err := s.placeIn(ctx, &bot); err != nil {
		return Participant{}, err
	}
	base, tries := Slug(name, "bot"), suffixes
	if bot.ID != "" {
		base, tries = bot.ID, 1
	}
	for n := 1; n <= tries; n++ {
		p := Participant{
			ID: Suffixed(base, n), Kind: KindBot, Name: name, Role: bot.Role, Harness: bot.Harness,
			Look: bot.Look, WorkspaceKind: bot.WorkspaceKind,
		}
		if p.ID == OwnerID {
			continue
		}
		err := s.declare(ctx, p, bot)
		switch {
		case errors.Is(err, ErrTaken):
		case err != nil:
			return Participant{}, err
		default:
			return p, nil
		}
	}
	return Participant{}, fmt.Errorf("no identifier is free for %q: %w", name, ErrTaken)
}

// declare keeps p, which holds its identifier, with the Bot it is to
// be, and then declares that Bot. A Bot that was not declared leaves no
// participant, and one that could not be removed ends the search.
func (s *service) declare(ctx context.Context, p Participant, bot NewBot) error {
	d := Declaration{
		Name:         p.ID,
		ID:           rand.Text(),
		Role:         p.Role,
		Soul:         strings.TrimSpace(bot.SOUL),
		Instructions: MemoryNote,
		Harness:      bot.Harness,
		Model:        bot.Model,
		WorkerModel:  bot.WorkerModel,
		Internet:     bot.Internet,
		Size:         bot.Size,
		SessionFiles: bot.SessionFiles,
		Sandboxed:    bot.Sandboxed,
		Kind:         bot.kind,
	}
	if err := s.repository.AddBot(ctx, p, d); err != nil {
		return err
	}
	err := s.bots.Declare(ctx, d)
	if err == nil {
		return s.repository.Declared(context.WithoutCancel(ctx), p.ID)
	}
	if removeErr := s.repository.Remove(context.WithoutCancel(ctx), p.ID); removeErr != nil {
		// err is not wrapped: an ErrTaken left in the chain would
		// move on to the next suffix and drop this failure.
		return errorx.Wrap(removeErr, fmt.Sprintf("remove %q after its Bot was not declared (%v)", p.ID, err))
	}
	return err
}

// placeIn names where the bot works: the kind it asks for, or the PC's
// default, which this PC must be able to run.
func (s *service) placeIn(ctx context.Context, bot *NewBot) error {
	bot.kind = bot.WorkspaceKind
	if bot.kind == "" {
		now, err := s.repository.WorkspaceDefault(ctx)
		if err != nil {
			return err
		}
		bot.kind = now
	}
	if bot.kind == KindHostSandbox && bot.WorkspaceKind == "" {
		// The default every PC runs, which the daemon's own class holds.
		return nil
	}
	return s.ready(ctx, bot.kind)
}

// Slug makes an identifier of a display name: lowercase ASCII letters,
// digits and '-', starting with a letter. A name without one of those
// is fallback, which also starts one that would start with a digit.
func Slug(name, fallback string) string {
	var b strings.Builder
	gap := false
	for _, r := range strings.ToLower(name) {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') {
			gap = true
			continue
		}
		if gap && b.Len() > 0 {
			b.WriteByte('-')
		}
		gap = false
		b.WriteRune(r)
	}
	id := b.String()
	switch {
	case id == "":
		return fallback
	case id[0] >= '0' && id[0] <= '9':
		id = fallback + "-" + id
	}
	return cut(id, IDMax)
}

// Suffixed is the nth candidate of base: base itself, then base-2.
func Suffixed(base string, n int) string {
	if n == 1 {
		return base
	}
	suffix := "-" + strconv.Itoa(n)
	return cut(base, IDMax-len(suffix)) + suffix
}

// cut shortens an identifier to limit characters, not ending in '-',
// which a Bot's name may not.
func cut(id string, limit int) string {
	if len(id) > limit {
		id = id[:limit]
	}
	return strings.TrimRight(id, "-")
}
