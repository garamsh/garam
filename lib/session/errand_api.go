package session

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"slices"
	"strconv"

	"github.com/go-jose/go-jose/v4"

	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// RunKey is the key of one run of an errand and the tokens given to it
// (garam-server ADR-0395). Only this process holds it, in memory, so a
// run ends with the process that began it.
type RunKey struct {
	key    *ecdsa.PrivateKey
	tokens botTokens
}

// NewRunKey makes the key of a run that is about to be taken.
func NewRunKey() (*RunKey, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, errorx.Wrap(err, "make the run's proof key")
	}
	return &RunKey{key: key}, nil
}

// Thumbprint is the key's RFC 7638 SHA-256 thumbprint, which names the
// run to garam when it is taken.
func (k *RunKey) Thumbprint() (string, error) {
	sum, err := (&jose.JSONWebKey{Key: &k.key.PublicKey}).Thumbprint(crypto.SHA256)
	if err != nil {
		return "", errorx.Wrap(err, "the run key's thumbprint")
	}
	return base64.RawURLEncoding.EncodeToString(sum), nil
}

// ErrandAPI is a client of the platform's API calling as bot, a GRN,
// within the run of errand that k was taken with. It is BotAPI but for
// that: the token opens the errand's task alone, and lives with k.
func (s *Session) ErrandAPI(
	ctx context.Context, bot, errand string, k *RunKey, scope []string,
) (*platformsdk.ClientWithResponses, error) {
	scope = slices.Compact(slices.Sorted(slices.Values(scope)))
	if bot == "" || errand == "" || k == nil || len(scope) == 0 {
		return nil, errorx.New(errorx.KindInvalidArgument, "an errand's call names the bot, the errand, its key and the actions it needs")
	}
	// The session's generation is part of the name, so a token given
	// before a sign-out is never presented after it.
	as := actor{bot: bot, errand: errand}
	id, held := k.tokens.holder(actor{bot: strconv.Itoa(s.bots.current()) + "\x00" + bot, errand: errand}, scope)
	token, err := s.botToken(ctx, as, k.key, scope, held)
	if err != nil {
		return nil, err
	}
	return s.boundAPI(k.key, token, func() { k.tokens.forget(id, held) })
}
