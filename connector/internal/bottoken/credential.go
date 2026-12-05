package bottoken

import (
	"context"
	"sync"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"

	"github.com/garamsh/garam/lib/errorx"
)

const (
	// leeway is the clock difference allowed on exp and iat.
	leeway        = 30 * time.Second
	maxCredential = 16 << 10
	// maxLifetime is CRED-2's bound on exp - iat.
	maxLifetime = time.Hour
)

// credentials verifies place credentials and holds the spent ones.
type credentials struct {
	place Place
	now   func() time.Time
	// startedAt bounds CRED-3 across a restart: what was spent before
	// it is not held.
	startedAt time.Time

	// mu guards spent.
	mu sync.Mutex
	// spent maps a use to when its entry may be dropped; zero while
	// the use is in flight.
	spent map[use]time.Time
}

// use is a credential spent for one bot (CRED-3). It is named by its
// verified claims: one signed credential has many encodings that
// verify.
type use struct {
	issuer, id, bot string
}

// verified is a credential that verified.
type verified struct {
	Holder
	instance   string
	issuer, id string
	expiry     time.Time
}

func newCredentials(place Place, now func() time.Time) *credentials {
	return &credentials{place: place, now: now,
		startedAt: now().Truncate(time.Second), spent: map[use]time.Time{}}
}

// verify holds raw to CRED-2 and interface 12's CRED-4.
func (c *credentials) verify(ctx context.Context,
	raw string) (verified, error) {
	if raw == "" || len(raw) > maxCredential {
		return verified{}, ErrCredential
	}
	token, err := jwt.ParseSigned(raw, []jose.SignatureAlgorithm{jose.ES256})
	if err != nil || len(token.Headers) != 1 {
		return verified{}, errorx.Wrap(ErrCredential, "not a signed JWT")
	}
	issuer, keys, err := c.place.Keys(ctx)
	if err != nil {
		return verified{}, errorx.Wrap(ErrUnavailable, err.Error())
	}
	matched := keys.Key(token.Headers[0].KeyID)
	var claims jwt.Claims
	if len(matched) != 1 || token.Claims(matched[0].Key, &claims) != nil {
		return verified{}, errorx.Wrap(ErrCredential,
			"its signature does not verify")
	}
	expected := jwt.Expected{Issuer: issuer,
		AnyAudience: jwt.Audience{Audience}, Time: c.now()}
	switch err := claims.ValidateWithLeeway(expected, leeway); {
	case err != nil:
		return verified{}, errorx.Wrap(ErrCredential, err.Error())
	case len(claims.Audience) != 1:
		return verified{}, errorx.Wrap(ErrCredential,
			"it names more than one audience")
	case claims.Expiry == nil || claims.IssuedAt == nil:
		return verified{}, errorx.Wrap(ErrCredential, "no exp or no iat")
	case claims.Expiry.Time().Sub(claims.IssuedAt.Time()) > maxLifetime:
		return verified{}, errorx.Wrap(ErrCredential,
			"it lives longer than an hour")
	case claims.IssuedAt.Time().Before(c.startedAt):
		return verified{}, errorx.Wrap(ErrCredential,
			"it was issued before this server started")
	case claims.ID == "":
		return verified{}, errorx.Wrap(ErrCredential, "no jti")
	}
	holder, current, err := c.place.Holder(ctx, claims.Subject)
	switch {
	case err != nil:
		return verified{}, errorx.Wrap(ErrUnavailable, err.Error())
	case !current:
		return verified{}, errorx.Wrap(ErrCredential,
			"the place does not run its instance")
	}
	return verified{Holder: holder, instance: claims.Subject,
		issuer: claims.Issuer, id: claims.ID,
		expiry: claims.Expiry.Time()}, nil
}

// take reserves held for bot, so that of requests at once one obtains a
// token. The answer settles the reservation: spent where obtained.
func (c *credentials) take(held verified,
	bot string) (func(obtained bool), error) {
	key := use{issuer: held.issuer, id: held.id, bot: bot}
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	for spent, until := range c.spent {
		if !until.IsZero() && now.After(until) {
			delete(c.spent, spent)
		}
	}
	if _, taken := c.spent[key]; taken {
		return nil, errorx.Wrap(ErrCredential, "it was spent")
	}
	c.spent[key] = time.Time{}
	return func(obtained bool) {
		c.mu.Lock()
		defer c.mu.Unlock()
		if obtained {
			c.spent[key] = held.expiry.Add(leeway)
			return
		}
		delete(c.spent, key)
	}, nil
}
