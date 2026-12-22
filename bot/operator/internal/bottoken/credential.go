package bottoken

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"strings"
	"sync"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"golang.org/x/sync/singleflight"

	"github.com/garamsh/garam/bot/operator/internal/keypins"
	"github.com/garamsh/garam/bot/pkg/placebinding"
)

const (
	// leeway is the clock skew a credential's times are read with.
	leeway = 30 * time.Second
	// keysFresh is how long the API server's keys are used before they are read again, and keysRetry
	// how soon after a read a credential signed by a key not held reads them again.
	keysFresh = 5 * time.Minute
	keysRetry = 10 * time.Second
	// maxCredential bounds the credential read, as a projected ServiceAccount token is a few KiB.
	maxCredential = 16 << 10
	// pinKept is how long past its credential's exp a pin is kept: the leeway, and as much again for the
	// clock of a connector that reads it after a restart.
	pinKept = 2 * leeway
	// maxLifetime bounds a credential's life, exp - iat. The manager projects one of 10 minutes; the
	// bound refuses one a person issued for longer by TokenRequest (CRED-2).
	maxLifetime = time.Hour
)

// serviceAccountPrefix begins the sub of every ServiceAccount token, system:serviceaccount:<ns>:<name>.
const serviceAccountPrefix = "system:serviceaccount:"

// credentials verifies the place credential, a projected ServiceAccount token, and pins each to the key it
// first obtained a token for (CRED-2, CRED-3).
type credentials struct {
	keys     Keys
	audience string
	now      func() time.Time
	// pins holds the key each credential that obtained a token obtained it for, by the credential's digest.
	// It is read for each request, so what another connector pinned is seen (ADR 0131).
	pins keypins.Stores

	// reads makes the credentials that find the keys old or unknown at once wait on one read.
	reads singleflight.Group

	mu     sync.Mutex
	issuer Issuer
	readAt time.Time
}

func newCredentials(keys Keys, audience string, now func() time.Time, pins keypins.Stores) *credentials {
	return &credentials{keys: keys, audience: audience, now: now, pins: pins}
}

// openAll begins every part of the pins that has not begun.
func (c *credentials) openAll(ctx context.Context) error {
	failed := make([]error, len(c.pins))
	var parts sync.WaitGroup
	for i, store := range c.pins {
		parts.Go(func() { _, failed[i] = keypins.Open(ctx, store, c.now) })
	}
	parts.Wait()
	return errors.Join(failed...)
}

// claim is a credential verified for one request.
type claim struct {
	bot Bot
	// bound is the Pod the credential was issued to, which must run the Bot (CRED-2).
	bound placebinding.Object
	// digest is the SHA-256 of the claims verified, so a credential is one however its text is encoded.
	digest string
	issued time.Time
	expiry time.Time
	// pinned is the pin the credential had when it was taken, and nil where it had none.
	pinned *keypins.Pin
}

// take verifies raw and reads its pin. It answers errCredential for one that does not verify, or that was
// issued before every pin made was kept, and errUnavailable where the pins cannot be read.
func (c *credentials) take(ctx context.Context, raw string) (claim, error) {
	if raw == "" || len(raw) > maxCredential {
		return claim{}, errCredential
	}
	verified, err := c.verify(ctx, raw)
	if err != nil {
		return claim{}, fmt.Errorf("%w: %w", errCredential, err)
	}
	kept, err := keypins.Open(ctx, c.pins[c.pins.Part(verified.bot.String())], c.now)
	if err != nil {
		return claim{}, fmt.Errorf("%w: %w", errUnavailable, err)
	}
	if verified.issued.Before(kept.Since) {
		return claim{}, fmt.Errorf("%w: it was issued before its pin was kept", errCredential)
	}
	if pin, ok := kept.Pins[verified.digest]; ok {
		verified.pinned = &pin
	}
	return verified, nil
}

// serves answers errCredential where cl has obtained a token for a key other than thumbprint, in the
// runtime container named or a later one (CRED-3). A credential no key has obtained a token for serves any,
// and so does one pinned in an earlier container, whose process is gone. A container that is not known is no
// later one: a Pod's runtime container is unknown while it restarts, and a credential read out of the
// workspace would otherwise find the pin gone.
func (cl claim) serves(thumbprint string, in keypins.Container) error {
	if cl.pinned == nil {
		return nil
	}
	if _, served := cl.pinned.Take(thumbprint, in); !served {
		return errPinned
	}
	return nil
}

// errPinned is a credential another key obtained a token for.
var errPinned = fmt.Errorf("%w: it obtained a token for another key", errCredential)

// commit pins cl to thumbprint where a token was obtained for it, or answers errCredential where another
// key obtained one first: of two keys that present one credential at once, only the first keeps its token,
// whichever connectors they reach. It answers errUnavailable where the pin is not kept, and the token is
// then not answered.
func (c *credentials) commit(ctx context.Context, cl claim, thumbprint string, in keypins.Container) error {
	err := c.pins[c.pins.Part(cl.bot.String())].Change(ctx, func(kept *keypins.Entry) (bool, error) {
		if kept.Since.IsZero() || cl.issued.Before(kept.Since) {
			return false, fmt.Errorf("%w: its pins began again since it was taken", errCredential)
		}
		pin, served := keypins.Pin{Key: thumbprint, Container: in, Until: cl.expiry.Add(pinKept).UTC()}, true
		held, ok := kept.Pins[cl.digest]
		if ok {
			pin, served = held.Take(thumbprint, in)
		}
		if !served {
			return false, errPinned
		}
		if ok && pin == held {
			return false, nil
		}
		now := c.now()
		maps.DeleteFunc(kept.Pins, func(_ string, held keypins.Pin) bool { return now.After(held.Until) })
		kept.Pins[cl.digest] = pin
		return true, nil
	})
	if errors.Is(err, keypins.ErrUnavailable) {
		return fmt.Errorf("%w: %w", errUnavailable, err)
	}
	return err
}

// verify answers the ServiceAccount raw names, the Bot of the same namespace and name, the Pod it was
// issued to, and when it expires.
func (c *credentials) verify(ctx context.Context, raw string) (claim, error) {
	token, err := jwt.ParseSigned(raw, []jose.SignatureAlgorithm{jose.RS256, jose.ES256})
	if err != nil {
		return claim{}, errors.New("not a signed JWT")
	}
	if len(token.Headers) != 1 {
		return claim{}, errors.New("not one signature")
	}
	issuer, err := c.issuerFor(ctx, token.Headers[0].KeyID)
	if err != nil {
		return claim{}, err
	}
	var claims jwt.Claims
	var private placebinding.Claims
	var verified json.RawMessage
	if err := token.Claims(issuer.Keys, &claims, &private, &verified); err != nil {
		return claim{}, errors.New("its signature does not verify")
	}
	expected := jwt.Expected{Issuer: issuer.URL, AnyAudience: jwt.Audience{c.audience}, Time: c.now()}
	if err := claims.ValidateWithLeeway(expected, leeway); err != nil {
		return claim{}, err
	}
	if len(claims.Audience) != 1 {
		return claim{}, errors.New("it names more than one audience")
	}
	switch {
	case claims.Expiry == nil || claims.IssuedAt == nil:
		return claim{}, errors.New("it carries no exp or no iat")
	case claims.Expiry.Time().Sub(claims.IssuedAt.Time()) > maxLifetime:
		return claim{}, fmt.Errorf("it lives longer than %v", maxLifetime)
	}
	bot, err := botOf(claims.Subject)
	if err != nil {
		return claim{}, err
	}
	bound, err := private.Bound(bot.Namespace, bot.Name)
	if err != nil {
		return claim{}, err
	}
	digest := sha256.Sum256(verified)
	return claim{
		bot: bot, bound: bound, digest: hex.EncodeToString(digest[:]),
		issued: claims.IssuedAt.Time(), expiry: claims.Expiry.Time(),
	}, nil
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
