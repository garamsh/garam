package bottoken

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/garamsh/garam/lib/errorx"
)

// Service answers interface 6's one call.
type Service interface {
	// Obtain answers a token for the bot the request names, and the
	// bot's name where it got that far, for the log.
	Obtain(ctx context.Context, request Request) (Token, string, error)
}

// Config is what a Service is built from. Every field but Now is
// required.
type Config struct {
	Place    Place
	Bots     Bots
	Identity Identity
	Garam    Garam
	Now      func() time.Time
}

type service struct {
	cfg         Config
	credentials *credentials
	limits      *limits

	// mu guards nonce, the one garam last answered (NONCE-1).
	mu    sync.Mutex
	nonce string
}

// NewService answers the Service over cfg.
func NewService(cfg Config) Service {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	return &service{cfg: cfg,
		credentials: newCredentials(cfg.Place, cfg.Now),
		limits:      newLimits(cfg.Now)}
}

func (s *service) Obtain(ctx context.Context,
	request Request) (Token, string, error) {
	// CRED-2: the credential is verified before anything else is read.
	held, err := s.credentials.verify(ctx, request.Credential)
	if err != nil {
		return Token{}, "", err
	}
	name, err := named(held.Holder, request.Bots)
	if err != nil {
		return Token{}, "", err
	}
	spend, err := s.credentials.take(held, name)
	if err != nil {
		return Token{}, name, err
	}
	token, err := s.exchange(ctx, held, name, request.Proofs)
	spend(err == nil)
	return token, name, err
}

// named answers the bot a request is for (BOT-3): a bot's own, which
// Garam-Bot may only repeat, or the one a host names in it.
func named(holder Holder, bots []string) (string, error) {
	switch {
	case holder.Bot != "" && len(bots) == 0:
		return holder.Bot, nil
	case len(bots) == 1 && bots[0] != "" &&
		(holder.Bot == "" || bots[0] == holder.Bot):
		return bots[0], nil
	}
	return "", errorx.Wrap(ErrUnknownBot,
		"Garam-Bot does not name one bot of the credential")
}

// exchange holds the bot to BOT-1 and makes EXCH-1 for it.
func (s *service) exchange(ctx context.Context, held verified,
	name string, proofs []string) (Token, error) {
	namespace := held.Namespace
	id, stamp, applied := s.cfg.Bots.Applied(namespace, name)
	record, _, registered := s.cfg.Identity.Registration()
	if !applied || !registered {
		return Token{}, ErrUnknownBot
	}
	// BOT-1: the Bot the place holds now is the one that was applied,
	// not one another writer put in its place.
	runs, err := s.cfg.Place.Runs(ctx, held.instance, namespace, name,
		stamp)
	if err != nil {
		return Token{}, errorx.Wrap(ErrUnavailable, err.Error())
	}
	if !runs {
		return Token{}, ErrUnknownBot
	}
	subject, err := BotGRN(record.GRN, id)
	if err != nil {
		return Token{}, err
	}
	if len(proofs) == 0 || !carriesNonce(proofs[0]) {
		if nonce := s.heldNonce(); nonce != "" || len(proofs) == 0 {
			return Token{}, &ProofError{Code: CodeUseNonce, Nonce: nonce,
				TokenURL: record.TokenURL}
		}
	}
	if len(proofs) != 1 {
		return Token{}, &ProofError{Code: CodeInvalidProof}
	}
	// LIMIT-1: only a request that asks garam takes from the limit, so
	// the connector's own token is held first.
	actor, err := s.cfg.Identity.Token(ctx)
	if err != nil {
		return Token{}, errorx.Wrap(ErrUnavailable, err.Error())
	}
	if err := s.limits.take(namespace + "/" + name); err != nil {
		return Token{}, err
	}
	return s.send(ctx, Exchange{TokenURL: record.TokenURL,
		Actor: actor, Subject: subject, Proof: proofs[0]})
}

// send makes the exchange, once more with a fresh token of the
// connector's own where garam refuses the first with 401 (BOT-2).
func (s *service) send(ctx context.Context, exchange Exchange) (Token, error) {
	for attempt := 1; ; attempt++ {
		token, nonce, err := s.cfg.Garam.Exchange(ctx, exchange)
		if nonce != "" {
			s.mu.Lock()
			s.nonce = nonce
			s.mu.Unlock()
		}
		var proof *ProofError
		switch {
		case errors.As(err, &proof):
			proof.Nonce, proof.TokenURL = s.heldNonce(), ""
			if proof.Code == CodeUseNonce {
				proof.TokenURL = exchange.TokenURL
			}
			return Token{}, proof
		case !errors.Is(err, ErrActorRefused):
			return token, err
		}
		s.cfg.Identity.Invalidate(exchange.Actor)
		if attempt == 2 {
			return Token{}, errorx.Wrap(ErrUnavailable,
				"garam refused the connector's token twice")
		}
		if exchange.Actor, err = s.cfg.Identity.Token(ctx); err != nil {
			return Token{}, errorx.Wrap(ErrUnavailable, err.Error())
		}
	}
}

func (s *service) heldNonce() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.nonce
}

// carriesNonce reads proof's claims, unverified, for a nonce. A proof
// that cannot be read is left for garam to refuse.
func carriesNonce(proof string) bool {
	parts := strings.Split(proof, ".")
	if len(parts) != 3 {
		return true
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return true
	}
	var claims struct {
		Nonce string `json:"nonce"`
	}
	if json.Unmarshal(payload, &claims) != nil {
		return true
	}
	return claims.Nonce != ""
}
