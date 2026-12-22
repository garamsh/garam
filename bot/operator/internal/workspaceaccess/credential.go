package workspaceaccess

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"golang.org/x/sync/singleflight"

	"github.com/garamsh/garam/bot/pkg/placebinding"

	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
)

const (
	// leeway is the clock skew a credential's iat and nbf are read with. Its exp is read with none:
	// CRED-2 takes no credential past it.
	leeway = 30 * time.Second
	// keysFresh is how long the API server's keys are used before they are read again, and keysRetry
	// how soon after a read a credential signed by a key not held reads them again.
	keysFresh = 5 * time.Minute
	keysRetry = 10 * time.Second
	// maxCredential bounds the credential read, as a projected ServiceAccount token is a few KiB.
	maxCredential = 16 << 10
)

// serviceAccountPrefix begins the sub of every ServiceAccount token, system:serviceaccount:<ns>:<name>.
const serviceAccountPrefix = "system:serviceaccount:"

// credentials verifies the place credential, a projected ServiceAccount token of the workspace audience.
// Unlike interface 6's, it is reused while it lives (CRED-2).
type credentials struct {
	keys     Keys
	audience string
	now      func() time.Time
	// since answers when the Bot's pins began to be kept. A credential issued before it is refused, as its
	// instance may have been pinned to a key that is not held (PIN-1).
	since func(ctx context.Context, bot Bot) (time.Time, error)

	reads singleflight.Group

	mu     sync.Mutex
	issuer Issuer
	readAt time.Time
}

func newCredentials(keys Keys, audience string, now func() time.Time,
	since func(ctx context.Context, bot Bot) (time.Time, error),
) *credentials {
	return &credentials{keys: keys, audience: audience, now: now, since: since}
}

// bound is what a verified credential names: the Bot whose ServiceAccount it is, and the Pod it was
// issued to.
type bound struct {
	bot    Bot
	object placebinding.Object
	issued time.Time
	// since is when the Bot's pins began to be kept, and zero for a subject, which pins nothing.
	since time.Time
}

// verify answers what raw names, or errCredential where it does not verify against the API server's
// keys, has expired, names another audience, lives longer than an hour, carries no iat, was issued
// before the pins were kept, or is bound to no Pod of its ServiceAccount (CRED-2). It answers another
// error where the pins cannot be read.
func (c *credentials) verify(ctx context.Context, raw string) (bound, error) {
	if raw == "" || len(raw) > maxCredential {
		return bound{}, fmt.Errorf("%w: it is missing or too long", errCredential)
	}
	verified, err := c.check(ctx, raw, c.audience)
	if err != nil {
		return bound{}, fmt.Errorf("%w: %w", errCredential, err)
	}
	since, err := c.since(ctx, verified.bot)
	if err != nil {
		return bound{}, err
	}
	if verified.issued.Before(since) {
		return bound{}, fmt.Errorf("%w: it was issued before its instance's pin was kept", errCredential)
	}
	verified.since = since
	return verified, nil
}

// subject answers what raw, a Bot's own token for a federated tool, names, or an error where it does
// not verify against the API server's keys, names an audience other than audience alone, carries no
// exp or no iat, has expired, lives longer than an hour, or is bound to no Pod of its Bot, as
// the credential is checked (TOK-1). A subject issued before the pins were kept is taken: it pins
// nothing.
func (c *credentials) subject(ctx context.Context, raw, audience string) (bound, error) {
	if raw == "" || len(raw) > access.MaxSubjectBytes {
		return bound{}, fmt.Errorf("it is missing or above %d bytes", access.MaxSubjectBytes)
	}
	return c.check(ctx, raw, audience)
}

// issuerURL answers the iss the API server's ServiceAccount tokens carry, as last read.
func (c *credentials) issuerURL(ctx context.Context) (string, error) {
	c.mu.Lock()
	url := c.issuer.URL
	c.mu.Unlock()
	if url != "" {
		return url, nil
	}
	issuer, err := c.issuerFor(ctx, "")
	return issuer.URL, err
}

// check answers what raw names, where it verifies as a token of audience alone.
func (c *credentials) check(ctx context.Context, raw, audience string) (bound, error) {
	token, err := jwt.ParseSigned(raw, []jose.SignatureAlgorithm{jose.RS256, jose.ES256})
	if err != nil {
		return bound{}, errors.New("not a signed JWT")
	}
	if len(token.Headers) != 1 {
		return bound{}, errors.New("not one signature")
	}
	issuer, err := c.issuerFor(ctx, token.Headers[0].KeyID)
	if err != nil {
		return bound{}, err
	}
	var claims jwt.Claims
	var private placebinding.Claims
	if err := token.Claims(issuer.Keys, &claims, &private); err != nil {
		return bound{}, errors.New("its signature does not verify")
	}
	now := c.now()
	expected := jwt.Expected{Issuer: issuer.URL, AnyAudience: jwt.Audience{audience}, Time: now}
	if err := claims.ValidateWithLeeway(expected, leeway); err != nil {
		return bound{}, err
	}
	if len(claims.Audience) != 1 {
		return bound{}, errors.New("it names more than one audience")
	}
	switch {
	case claims.Expiry == nil || claims.IssuedAt == nil:
		return bound{}, errors.New("it carries no exp or no iat")
	case !now.Before(claims.Expiry.Time()):
		return bound{}, errors.New("it has expired")
	case claims.Expiry.Time().Sub(claims.IssuedAt.Time()) > access.MaxCredentialLife:
		return bound{}, fmt.Errorf("it lives longer than %v", access.MaxCredentialLife)
	}
	bot, err := botOf(claims.Subject)
	if err != nil {
		return bound{}, err
	}
	object, err := private.Bound(bot.Namespace, bot.Name)
	if err != nil {
		return bound{}, err
	}
	return bound{bot: bot, object: object, issued: claims.IssuedAt.Time()}, nil
}

// issuerFor answers the issuer, read again where kid names no key held and the last read is old enough.
func (c *credentials) issuerFor(ctx context.Context, kid string) (Issuer, error) {
	c.mu.Lock()
	issuer, readAt := c.issuer, c.readAt
	c.mu.Unlock()
	now := c.now()
	stale := now.Sub(readAt) > keysFresh
	unknown := len(issuer.Keys.Key(kid)) == 0 && now.Sub(readAt) > keysRetry
	if issuer.URL != "" && !stale && !unknown {
		return issuer, nil
	}
	read, err, _ := c.reads.Do("keys", func() (any, error) {
		read, err := c.keys.Keys(ctx)
		if err != nil {
			return Issuer{}, err
		}
		c.mu.Lock()
		c.issuer, c.readAt = read, c.now()
		c.mu.Unlock()
		return read, nil
	})
	if err != nil {
		if issuer.URL != "" {
			return issuer, nil
		}
		return Issuer{}, fmt.Errorf("read the API server's keys: %w", err)
	}
	return read.(Issuer), nil
}

// botOf is the Bot a ServiceAccount's sub names: the ServiceAccount of a Bot has the Bot's name.
func botOf(subject string) (Bot, error) {
	rest, ok := strings.CutPrefix(subject, serviceAccountPrefix)
	namespace, name, found := strings.Cut(rest, ":")
	if !ok || !found || namespace == "" || name == "" || strings.Contains(name, ":") {
		return Bot{}, errors.New("its sub names no ServiceAccount")
	}
	return Bot{Namespace: namespace, Name: name}, nil
}
