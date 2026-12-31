package bottoken

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/garamsh/garam/bot/operator/internal/machinetoken"
)

const (
	tokenTypeDPoP = "DPoP"
	// headerProof, headerBot and headerNonce are interface 6's header names, which the pinned api module
	// does not name.
	headerProof      = "DPoP"
	headerBot        = "Garam-Bot"
	headerNonce      = "DPoP-Nonce"
	headerRetryAfter = "Retry-After"
	// scopeMessage is the one scope the process's token asks for: the action of garam's chat,
	// room and presence routes (garam-server ADR 0374 decision 8).
	scopeMessage = "iam:message.send"
)

// Token is garam's delegated token for the bot, bound to the key that signed the proof it was exchanged
// with.
type Token struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	ExpiresIn   int64  `json:"expires_in"`
}

// Delegator is the delegation exchange of garam-server ADR 0362 as the connector makes it: the instance's
// access token is the subject, an assertion for the bot carrying jwk is the actor. It checks the answer's
// lifetime, DPoP type, cnf.jkt and act.sub (machinetoken.Delegation is the one implementation).
type Delegator interface {
	Exchange(ctx context.Context, bot, run string, jwk any, jkt, audience string, scope []string) (machinetoken.Delegated, error)
}

// exchange asks garam for bot's delegated token, bound to the key of the verified proof (EXCH-1). It is of
// no run: the bot's process asks garam for its next one with it.
func (s *service) exchange(ctx context.Context, bot GRN, key proofKey) (Token, error) {
	delegated, err := s.cfg.Delegation.Exchange(ctx, string(bot), "", key.jwk, key.thumbprint, s.cfg.GaramAudience,
		[]string{scopeMessage})
	if err != nil {
		return Token{}, mapDelegation(err)
	}
	return Token{
		AccessToken: delegated.AccessToken,
		TokenType:   tokenTypeDPoP,
		ExpiresIn:   int64(delegated.ExpiresIn / time.Second),
	}, nil
}

// mapDelegation reads garam's refusal of the exchange (BOT-2): a refusal of the bot is the bot's to see,
// a throttle is relayed, and anything else is garam's or the connector's to cure.
func mapDelegation(err error) error {
	var failed *machinetoken.DelegationError
	switch {
	case !errors.As(err, &failed):
		return fmt.Errorf("%w: %w", errUnavailable, err)
	case failed.Refused():
		return fmt.Errorf("%w: garam answered %d %q", errRefused, failed.Status, failed.Code)
	case failed.Status == http.StatusTooManyRequests:
		// garam's own wait, as it sent it: the connector does not make one up.
		return limitedError{retryAfter: failed.RetryAfter}
	}
	return fmt.Errorf("%w: %w", errUnavailable, err)
}
