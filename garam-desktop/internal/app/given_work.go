package app

import (
	"context"
	"errors"

	"github.com/garamsh/garam/garam-desktop/internal/givenwork"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/lib/errorx"
)

// givenBots is the givenwork.Bots over this PC's registrations.
type givenBots struct {
	registered registeredbot.Service
	ai         func(ctx context.Context, bot string) (registeredbot.AI, error)
	givenKey   func(ctx context.Context, bot string) (bool, error)
	isolated   func(ctx context.Context, bot string) (on, known bool)
}

var _ givenwork.Bots = givenBots{}

// Working implements givenwork.Bots.
func (b givenBots) Working(ctx context.Context) ([]givenwork.Bot, error) {
	all, err := b.registered.List(ctx)
	if err != nil {
		return nil, err
	}
	var bots []givenwork.Bot
	for _, r := range all {
		if r.Bot == "" || r.Paused != "" {
			continue
		}
		acting, err := b.registered.Acting(ctx, r.Bot)
		if errors.Is(err, registeredbot.ErrNotRegistered) {
			continue
		}
		if err != nil {
			return nil, err
		}
		bots = append(bots, givenwork.Bot{ID: r.Bot, Organization: acting.Organization, Slug: acting.Slug})
	}
	return bots, nil
}

// errEngineUnknown is a bot whose engine cannot be told now, as of one
// the daemon has not made yet.
var errEngineUnknown = errorx.New(errorx.KindUnavailable, "what the bot runs on is not known now")

// Basis implements givenwork.Bots.
func (b givenBots) Basis(ctx context.Context, bot string) (string, error) {
	on, err := b.ai(ctx, bot)
	if err != nil {
		return "", err
	}
	if on.Engine == "" {
		return "", errEngineUnknown
	}
	keyed, err := b.givenKey(ctx, bot)
	if err != nil {
		return "", err
	}
	by := "sign-in"
	if keyed {
		by = "key"
	}
	return on.Engine + " " + on.Company + " " + by, nil
}

// Isolated implements givenwork.Bots.
func (b givenBots) Isolated(ctx context.Context, bot string) bool {
	on, known := b.isolated(ctx, bot)
	return on && known
}

// GivenWorkService is the owner's choice of whose work starts a bot,
// which no tool of a bot reaches.
type GivenWorkService struct {
	given *givenwork.Service
}

// NewGivenWorkService returns the service over given.
func NewGivenWorkService(given *givenwork.Service) *GivenWorkService {
	return &GivenWorkService{given: given}
}

// BotGivenWork is what a bot's settings show of whose work starts it.
type BotGivenWork struct {
	givenwork.Setting

	// Isolated says the bot runs isolated, without which nobody's work
	// starts it.
	Isolated bool `json:"isolated"`
}

// Setting answers what bot's settings show.
func (s *GivenWorkService) Setting(ctx context.Context, bot string) (BotGivenWork, error) {
	setting, err := s.given.Setting(ctx, bot)
	if setting.Chosen == nil {
		setting.Chosen = []givenwork.Chosen{}
	}
	return BotGivenWork{Setting: setting, Isolated: s.given.Isolated(ctx, bot)}, err
}

// Set keeps whose work starts bot.
func (s *GivenWorkService) Set(ctx context.Context, bot string, to givenwork.Setting) error {
	return s.given.Set(ctx, bot, to)
}

// GivenNotifier tells the owner once that work others gave a bot of
// theirs waits, as they let none start it (ADR-0481 decision 11).
type GivenNotifier struct {
	given  *givenwork.Service
	names  Named
	send   func(Notification) error
	sleep  place.Sleep
	speech *Speech
}

// NewGivenNotifier returns a GivenNotifier over given that tells by send
// in the language speech picks.
func NewGivenNotifier(
	given *givenwork.Service, names Named, send func(Notification) error, sleep place.Sleep, speech *Speech,
) *GivenNotifier {
	return &GivenNotifier{given: given, names: names, send: send, sleep: sleep, speech: speech}
}

// Run tells again and again until ctx ends, and reports each failure to
// failed.
func (n *GivenNotifier) Run(ctx context.Context, failed func(error)) {
	tell := func(bot string) error {
		name := bot
		if p, err := n.names.Resolve(ctx, bot); err == nil && p.Name != "" {
			name = message.OneLine(p.Name)
		}
		title, body := wantedWords(n.speech.Tongue(ctx), name)
		return n.send(Notification{Bot: bot, Title: title, Body: body})
	}
	for ctx.Err() == nil {
		if err := n.given.TellWanted(ctx, tell); err != nil && ctx.Err() == nil {
			failed(err)
		}
		if n.sleep(ctx, deliverEvery) != nil {
			return
		}
	}
}
