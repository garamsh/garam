// Package bottasks serves a cluster's declared bots their garam tools: the task tools (tasktool), and those
// for messages, the Cowork and what is said about it (hubtool), and in a run those of the connections of its
// organization, which garam-server calls itself. It takes each call the place's tool surface
// hands it and makes it at garam's routes as the bot, with the bot's delegated token bound to the
// connector's own key (bot ADR 0191, garam root ADR-0383 and ADR-0389).
package bottasks

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/bot/operator/internal/machinetoken"
	"github.com/garamsh/garam/bot/pkg/toolproxy"
)

// Tool is the name of the controller-mode entry the tools are served as, the name the desktop serves
// them by. Every declared Bot is served it, whether or not it declares it (garam ADR-0386).
const Tool = "hub"

const (
	// givenPerHour is how many times a bot may reach someone in an hour, by a task, a question, a message or a
	// comment that brings them in: the limit a desktop bot's mail and tasks share by default (ADR-0377).
	givenPerHour = 30
	givenWindow  = time.Hour
)

// Delegator asks garam for a bot's delegated token, as bottoken's does.
type Delegator interface {
	Exchange(ctx context.Context, bot, run string, jwk any, jkt, audience string, scope []string) (machinetoken.Delegated, error)
}

// Bots answers the Bot of a name as this cluster holds it now.
type Bots interface {
	// Bot answers false for a Bot that is gone, or is not one this record applied from a declaration it
	// holds.
	Bot(ctx context.Context, bot toolproxy.Bot) (Bot, bool, error)
}

// Bot is a declared bot the tools act as.
type Bot struct {
	// GRN names the bot at garam, grn:<org>/iam/bot/<id>.
	GRN string
	// Name and Role are the Bot's, as it is declared now.
	Name string
	Role string
	// Organization and Cluster are what garam calls the record's organization and the record, empty where
	// its server names none.
	Organization string
	Cluster      string
}

// Config is what a Service serves under.
type Config struct {
	Bots       Bots
	Delegation Delegator
	// Garam is garam's issuer identifier: the base of the routes, the audience of each token, and what
	// each request's proof names.
	Garam string
	HTTP  *http.Client
	// Stands is whether a run of the bot of uid stands, asked before each use of a connection of the organization's.
	Stands func(ctx context.Context, uid, run string) bool
	// Allow is what a run of the bot of uid may use of these tools, asked before each of them, and nil where nothing
	// bounds it. Its error is garam saying nothing of it, or runstate.ErrOver of a run that stands no more.
	Allow func(ctx context.Context, uid, run string) (*hubtool.Allow, error)
	// Now is the clock and Random the source of the key and of each proof's jti. Nil is time.Now and
	// crypto/rand.
	Now    func() time.Time
	Random io.Reader
	Log    *slog.Logger
}

// Service is the toolproxy.Sink of the tools. The limit it holds a bot to and who wrote the mail it was
// shown are kept in memory, so a restart of the connector starts each bot's hour again, and a bot then answers
// only mail it has not taken, and is given again what it read last.
type Service struct {
	cfg Config
	key *signingKey
	// firstWait is how long a call of a connection with no answer yet waits before it is asked again, and
	// callWithin how long one takes in all.
	firstWait, callWithin time.Duration

	mu    sync.Mutex
	given map[string][]time.Time
	shown map[string]writers
	// connected is the tools of the organization's connections each bot had when it last asked.
	connected map[string]connected
	// emails is whether each bot had email when it last asked.
	emails map[string]known[hubtool.EmailBox]
	// swept is when what is kept of bots that are gone was last dropped.
	swept time.Time
}

// sweepEvery is how often what is kept of bots that are gone is looked for.
const sweepEvery = time.Hour

// maxWriters is how many mails' writers are kept for a bot, the last shown.
const maxWriters = 1000

// writers is who wrote each mail a bot was shown, by its id, and the ids in the order they were first shown.
type writers struct {
	bot toolproxy.Bot
	of  map[string]string
	ids []string
	// read is the mail the bot was given the text of and that is not taken yet.
	read []string
}

// called keeps that bot, whom garam names grn, is the one calling: a Bot made again under the name of one before
// is told nothing that one was shown. Now and then it drops what is kept of the bots that are gone.
func (s *Service) called(ctx context.Context, bot toolproxy.Bot, grn string) {
	now := s.cfg.Now()
	s.mu.Lock()
	if s.shown[grn].bot != bot {
		s.shown[grn] = writers{bot: bot}
	}
	var look map[string]toolproxy.Bot
	if now.Sub(s.swept) >= sweepEvery {
		s.swept = now
		look = make(map[string]toolproxy.Bot, len(s.shown))
		for of, kept := range s.shown {
			look[of] = kept.bot
		}
	}
	s.mu.Unlock()
	for of, kept := range look {
		if _, ok, err := s.cfg.Bots.Bot(ctx, kept); ok || err != nil {
			continue
		}
		s.mu.Lock()
		if s.shown[of].bot == kept {
			delete(s.shown, of)
			delete(s.given, of)
			delete(s.connected, of)
			delete(s.emails, of)
		}
		s.mu.Unlock()
	}
}

// wrote keeps who wrote each mail of listed, which bot was shown.
func (s *Service) wrote(bot string, listed []hubtool.Mail) {
	s.mu.Lock()
	defer s.mu.Unlock()
	kept := s.shown[bot]
	if kept.of == nil {
		kept.of = map[string]string{}
	}
	for _, one := range listed {
		if _, ok := kept.of[one.ID]; !ok {
			kept.ids = append(kept.ids, one.ID)
		}
		kept.of[one.ID] = one.Writer()
	}
	for len(kept.ids) > maxWriters {
		delete(kept.of, kept.ids[0])
		kept.ids = kept.ids[1:]
	}
	s.shown[bot] = kept
}

// writer is who wrote the mail id that bot was shown, empty where that is not kept.
func (s *Service) writer(bot, id string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.shown[bot].of[id]
}

// gave keeps that bot is given the text of the mail id, which is to be taken once it has it.
func (s *Service) gave(bot, id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	kept := s.shown[bot]
	if !slices.Contains(kept.read, id) {
		kept.read = append(kept.read, id)
		s.shown[bot] = kept
	}
}

// toTake is the mail bot was given the text of and that is not taken yet.
func (s *Service) toTake(bot string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.shown[bot].read)
}

// took keeps that the mail id of bot is taken.
func (s *Service) took(bot, id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	kept := s.shown[bot]
	kept.read = slices.DeleteFunc(kept.read, func(one string) bool { return one == id })
	s.shown[bot] = kept
}

// NewService returns the Service under cfg, with a key made now.
func NewService(cfg Config) (*Service, error) {
	if cfg.Bots == nil || cfg.Delegation == nil || cfg.Garam == "" || cfg.HTTP == nil || cfg.Stands == nil || cfg.Allow == nil {
		return nil, errors.New("the garam tools need the bots, the delegation, garam's identifier, an HTTP client and " +
			"what says whether a run stands and what it may use")
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Random == nil {
		cfg.Random = rand.Reader
	}
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
	}
	private, err := ecdsa.GenerateKey(elliptic.P256(), cfg.Random)
	if err != nil {
		return nil, fmt.Errorf("make the garam tools' key: %w", err)
	}
	key, err := newSigningKey(private)
	if err != nil {
		return nil, err
	}
	return &Service{
		cfg: cfg, key: key, firstWait: firstWait, callWithin: callWithin,
		given: map[string][]time.Time{}, shown: map[string]writers{}, connected: map[string]connected{},
		emails: map[string]known[hubtool.EmailBox]{},
	}, nil
}

// errTooMany is a bot that reached its hour's limit.
var errTooMany = fmt.Errorf("you have reached others %d times in the last hour, by tasks, questions, messages and "+
	"comments, so nothing was done: try again later", givenPerHour)

// reach counts one reaching of someone by bot, or answers errTooMany.
func (s *Service) reach(bot string) error {
	now := s.cfg.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	kept := s.given[bot][:0]
	for _, at := range s.given[bot] {
		if now.Sub(at) < givenWindow {
			kept = append(kept, at)
		}
	}
	if len(kept) >= givenPerHour {
		s.given[bot] = kept
		return errTooMany
	}
	s.given[bot] = append(kept, now)
	return nil
}
