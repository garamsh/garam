// Package bottasks serves the task tools of a cluster's declared bots: it takes each call the place's tool
// surface hands it and makes it at garam's task routes as the bot, with the bot's delegated token bound to
// the connector's own key (bot ADR 0191, garam root ADR-0383).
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
	"sync"
	"time"

	"github.com/garamsh/garam/bot/operator/internal/machinetoken"
	"github.com/garamsh/garam/bot/pkg/toolproxy"
)

// Tool is the name of the controller-mode entry the task tools are served as, the name the desktop
// serves them by. Every declared Bot is served it, whether or not it declares it (garam ADR-0386).
const Tool = "hub"

const (
	// givenPerHour is how many times a bot may give a task, or ask a question, to someone new in an hour,
	// the limit a desktop bot's mail and tasks share by default (ADR-0377).
	givenPerHour = 30
	givenWindow  = time.Hour
)

// Delegator asks garam for a bot's delegated token, as bottoken's does.
type Delegator interface {
	Exchange(ctx context.Context, bot string, jwk any, jkt, audience string, scope []string) (machinetoken.Delegated, error)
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
	// Name is what a person calls the Bot, its declared name where they gave none, and Role its role as
	// it is declared now.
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
	// Garam is garam's issuer identifier: the base of the task routes, the audience of each token, and what
	// each request's proof names.
	Garam string
	HTTP  *http.Client
	// Now is the clock and Random the source of the key and of each proof's jti. Nil is time.Now and
	// crypto/rand.
	Now    func() time.Time
	Random io.Reader
	Log    *slog.Logger
}

// Service is the toolproxy.Sink of the task tools. The limit it holds a bot to is kept in memory, so a
// restart of the connector starts each bot's hour again.
type Service struct {
	cfg Config
	key *signingKey

	mu    sync.Mutex
	given map[string][]time.Time
}

// NewService returns the Service under cfg, with a key made now.
func NewService(cfg Config) (*Service, error) {
	if cfg.Bots == nil || cfg.Delegation == nil || cfg.Garam == "" || cfg.HTTP == nil {
		return nil, errors.New("the task tools need the bots, the delegation, garam's identifier and an HTTP client")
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
		return nil, fmt.Errorf("make the task tools' key: %w", err)
	}
	key, err := newSigningKey(private)
	if err != nil {
		return nil, err
	}
	return &Service{cfg: cfg, key: key, given: map[string][]time.Time{}}, nil
}

// errTooMany is a bot that reached its hour's limit of giving and asking.
var errTooMany = fmt.Errorf("you have given tasks and asked questions of others %d times in the last hour, "+
	"so nothing was done: try again later", givenPerHour)

// reach counts one giving or asking of bot to someone new, or answers errTooMany.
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
