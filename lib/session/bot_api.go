package session

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"

	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// botTokenLead is how long before a delegated token lapses the next
// call asks for another, so a request never leaves with a token that
// lapses on its way.
const botTokenLead = 30 * time.Second

// botTokens keeps, in memory alone, each bot's proof key and the tokens
// the bot was given. A token lives ten minutes and the process is the
// only holder of its key, so nothing is written down.
type botTokens struct {
	mu   sync.Mutex
	keys map[string]*ecdsa.PrivateKey
	held map[string]*heldBotToken
	// generation counts the sessions these tokens were asked for: it
	// moves when the session is signed out or another is signed in, so
	// an exchange begun under an earlier one is never kept.
	generation int
}

// reset forgets every key and token, and makes an exchange still in
// flight answer for a session that is gone.
func (b *botTokens) reset() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.keys, b.held = nil, nil
	b.generation++
}

func (b *botTokens) current() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.generation
}

// heldBotToken is the token given for one bot and one scope, which its
// own lock keeps from being asked for twice at once.
type heldBotToken struct {
	mu      sync.Mutex
	token   string
	expires time.Time
}

func (b *botTokens) keyOf(bot string) (*ecdsa.PrivateKey, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if key, ok := b.keys[bot]; ok {
		return key, nil
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, errorx.Wrap(err, "make the bot's proof key")
	}
	if b.keys == nil {
		b.keys = map[string]*ecdsa.PrivateKey{}
	}
	b.keys[bot] = key
	return key, nil
}

// holder is what holds the token given to as for scope, with the name
// it is held under. A token that acts in a run is no other run's.
func (b *botTokens) holder(as actor, scope []string) (string, *heldBotToken) {
	id := strings.Join([]string{as.bot, as.run, as.errand, strings.Join(scope, " ")}, "\x00")
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.held == nil {
		b.held = map[string]*heldBotToken{}
	}
	if h, ok := b.held[id]; ok {
		return id, h
	}
	h := &heldBotToken{}
	b.held[id] = h
	return id, h
}

// forget drops the token held under id, which garam answered 401 to.
func (b *botTokens) forget(id string, h *heldBotToken) {
	h.mu.Lock()
	h.token, h.expires = "", time.Time{}
	h.mu.Unlock()
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.held[id] == h {
		delete(b.held, id)
	}
}

// forgetRun drops the tokens given to the bot's run.
func (b *botTokens) forgetRun(bot, run string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	maps.DeleteFunc(b.held, func(id string, _ *heldBotToken) bool {
		return strings.HasPrefix(id, bot+"\x00"+run+"\x00")
	})
}

// BotAPI is a client of the platform's API calling as the bot named by
// bot, a GRN, with a delegated token for exactly scope, the actions the
// call needs (garam-server ADR-0374 decision 8). Each request carries
// the token under the DPoP scheme and a proof of the bot's key, which
// this process makes and keeps in memory alone. The token is asked for
// by ExchangeForBot at the first call, kept for its bot, run and scope,
// and asked for again once it lapses within 30 seconds; one garam
// answers 401 to is dropped. run is the run of the bot the calls are
// made in, empty for none, and ForgetBotRun drops what was given to it.
// A session signed out is unauthenticated.
func (s *Session) BotAPI(ctx context.Context, bot, run string, scope []string) (*platformsdk.ClientWithResponses, error) {
	scope = slices.Compact(slices.Sorted(slices.Values(scope)))
	if bot == "" || len(scope) == 0 {
		return nil, errorx.New(errorx.KindInvalidArgument, "a bot's call names the bot and the actions it needs")
	}
	key, err := s.bots.keyOf(bot)
	if err != nil {
		return nil, err
	}
	as := actor{bot: bot, run: run}
	id, held := s.bots.holder(as, scope)
	token, err := s.botToken(ctx, as, key, scope, held)
	if err != nil {
		return nil, err
	}
	return s.boundAPI(key, token, func() { s.bots.forget(id, held) })
}

// ForgetBotRun drops the tokens the bot, a GRN, was given for its run,
// once the run is over and garam takes them no more.
func (s *Session) ForgetBotRun(bot, run string) {
	if run != "" {
		s.bots.forgetRun(bot, run)
	}
}

// boundAPI is a client whose every request presents token with a proof
// of key, the key token is bound to. A 401 calls drop.
func (s *Session) boundAPI(key *ecdsa.PrivateKey, token string, drop func()) (*platformsdk.ClientWithResponses, error) {
	client, err := platformsdk.NewClientWithResponses(s.APIBase(),
		platformsdk.WithHTTPClient(dropDoer{next: s.HTTP, drop: drop}),
		platformsdk.WithRequestEditorFn(func(_ context.Context, req *http.Request) error {
			signed, err := resourceProof(key, req.Method, req.URL.String(), token, s.Now())
			if err != nil {
				return err
			}
			req.Header.Set("Authorization", "DPoP "+token)
			req.Header.Set("DPoP", signed)
			return nil
		}))
	if err != nil {
		return nil, errorx.Wrap(err, "api client")
	}
	return client, nil
}

// botToken answers the live token held for as and scope, asking for one
// where it holds none or it lapses within botTokenLead.
func (s *Session) botToken(
	ctx context.Context, as actor, key *ecdsa.PrivateKey, scope []string, held *heldBotToken,
) (string, error) {
	held.mu.Lock()
	defer held.mu.Unlock()
	if held.token != "" && s.Now().Add(botTokenLead).Before(held.expires) {
		return held.token, nil
	}
	jwk, err := jose.JSONWebKey{Key: &key.PublicKey}.MarshalJSON()
	if err != nil {
		return "", errorx.Wrap(err, "the bot's proof key")
	}
	started, generation := s.Now(), s.bots.current()
	got, err := s.exchangeForBot(ctx, as, jwk, s.APIBase(), scope)
	if err != nil {
		return "", err
	}
	if s.bots.current() != generation {
		return "", errorx.New(errorx.KindUnauthenticated, "the session changed while the bot's token was asked for; try again")
	}
	if !strings.EqualFold(got.TokenType, "DPoP") {
		return "", errorx.New(errorx.KindUnavailable, "garam answered a bot's token that is not a DPoP token")
	}
	held.token, held.expires = got.AccessToken, started.Add(got.ExpiresIn)
	return held.token, nil
}

// dropDoer sends a request and drops the token it carried where garam
// does not accept it: the session or the bot was cut, and no other call
// of the token will do better.
type dropDoer struct {
	next *http.Client
	drop func()
}

func (d dropDoer) Do(req *http.Request) (*http.Response, error) {
	resp, err := d.next.Do(req)
	if err == nil && resp.StatusCode == http.StatusUnauthorized {
		d.drop()
	}
	return resp, err
}

// Do sends req, which presents bearer, and drops bearer where garam
// refuses it, as a call of a SignedIn client does. It is for a caller
// that writes its own requests; one that presents none passes "".
func (s *Session) Do(req *http.Request, bearer string) (*http.Response, error) {
	if bearer == "" {
		return s.HTTP.Do(req)
	}
	return dropDoer{next: s.HTTP, drop: func() { s.drop(bearer) }}.Do(req)
}

// resourceProof is the DPoP proof (RFC 9449 §4) of key for method at
// target, presenting token: it names the request, the token's hash, a
// jti no other proof shares and the time it was made.
func resourceProof(key *ecdsa.PrivateKey, method, target, token string, now time.Time) (string, error) {
	htu, err := normalizeURL(target)
	if err != nil {
		return "", err
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.ES256, Key: key},
		(&jose.SignerOptions{}).WithType("dpop+jwt").WithHeader("jwk", jose.JSONWebKey{Key: &key.PublicKey}))
	if err != nil {
		return "", errorx.Wrap(err, "dpop proof")
	}
	id, err := randomToken()
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(token))
	signed, err := jwt.Signed(signer).Claims(map[string]any{
		"jti": id, "htm": method, "htu": htu, "iat": now.Unix(), "ath": base64.RawURLEncoding.EncodeToString(sum[:]),
	}).Serialize()
	if err != nil {
		return "", errorx.Wrap(err, "dpop proof")
	}
	return signed, nil
}
