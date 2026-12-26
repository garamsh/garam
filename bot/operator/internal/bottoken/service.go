package bottoken

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/garamsh/garam/bot/operator/internal/keypins"
)

const (
	// DefaultAudience is the audience a Bot's projected ServiceAccount token names for the server.
	DefaultAudience = "garam-connector"
	// defaultValidity is how long a serving certificate is valid, and defaultPropagation how long a new
	// one is published before it is served, so every bot's process trusts it first.
	defaultValidity    = 90 * 24 * time.Hour
	defaultPropagation = 10 * time.Minute
	// readTimeout bounds how long a request's headers take to arrive.
	readTimeout = 10 * time.Second
)

// Config is what a Service is built from.
type Config struct {
	// Record is the cluster record's GRN, grn:<org>/iam/<type>/<id>.
	Record string
	// Namespaces are the watched namespaces. A Bot of any other is unknown (BOT-1).
	Namespaces []string
	// Audience is the audience a credential names for this server, DefaultAudience when empty.
	Audience string
	Keys     Keys
	Bots     Bots
	Pods     Pods
	Trust    TrustStore
	// Pins keeps the key each credential that obtained a token is pinned to, across a restart (ADR 0131).
	// None keeps them in memory, and refuses every credential issued before the Service was made.
	Pins keypins.Stores
	// Certificates keeps the serving certificate across a restart. Nil keeps none: a restart makes a new
	// certificate and publishes it alone.
	Certificates Certificates
	// Delegation makes the delegation exchange with garam for a bot's process, bound to the key of its
	// proof, and GaramAudience is the audience of the token it asks for: garam's issuer identifier, which
	// its mailbox route takes. Delegation nil, garam is off: no Bot holds a garam identity, so every call is
	// answered 403 unknown_bot before its credential is read (ADR 0099 decision 3).
	Delegation    Delegator
	GaramAudience string
	// DNSNames are the names the serving certificate is issued for.
	DNSNames []string
	// Beside answers every request that is not interface 6's, on the same listener and certificate:
	// interface 7's calls (ADR 0099 decision 1). Nil, such a request is answered 404.
	Beside http.Handler
	// Relayed is served on RelayListener, under the same certificate: what the tool proxy relays, apart,
	// so the network admits the proxy to it alone. Both nil, neither is served.
	Relayed       http.Handler
	RelayListener net.Listener
	Log           *slog.Logger
	// Now, Validity and Propagation default to the clock, 90 days and 10 minutes.
	Now         func() time.Time
	Validity    time.Duration
	Propagation time.Duration
}

// Service serves interface 6 to the bots' processes of the watched namespaces.
type Service interface {
	// Serve publishes the serving certificate, then answers on listener until ctx ends, replacing the
	// certificate before it expires.
	Serve(ctx context.Context, listener net.Listener) error
}

type service struct {
	cfg         Config
	namespaces  map[string]bool
	credentials *credentials
	proofs      *proofs
	limits      *limits
}

// NewService returns a Service under cfg.
func NewService(cfg Config) Service {
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
	}
	if cfg.Audience == "" {
		cfg.Audience = DefaultAudience
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Validity <= 0 {
		cfg.Validity = defaultValidity
	}
	if cfg.Propagation <= 0 {
		cfg.Propagation = defaultPropagation
	}
	if len(cfg.Pins) == 0 {
		cfg.Pins = keypins.Stores{keypins.NewMemory(cfg.Now())}
	}
	namespaces := make(map[string]bool, len(cfg.Namespaces))
	for _, namespace := range cfg.Namespaces {
		namespaces[namespace] = true
	}
	return &service{
		cfg:         cfg,
		namespaces:  namespaces,
		credentials: newCredentials(cfg.Keys, cfg.Audience, cfg.Now, cfg.Pins),
		proofs:      newProofs(cfg.Now),
		limits:      newLimits(cfg.Now),
	}
}
