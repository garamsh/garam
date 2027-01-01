// Package tokenbroker is the PC's app connection token broker: the
// desktop serves sluice's sluice.token.v1.TokenBroker/IssueToken to the
// PC's egress gateway on a Unix socket of mode 0600 and names the bot
// whose workspace asks from the Sandbox the desktop wrote for that
// workspace in the gateway's table (ADR-0346, sluice ADR 0008). A
// connection the desktop is configured to exchange itself is answered
// by the exchange of garam-server ADR-0372 under the bot's GRN: the
// session's key signs the bot's assertion, which carries the proof key
// the gateway sent, and the token garam answers is bound to that key.
// Any other connection of a registered bot is asked of garam with the
// bot's delegated token for iam:bot.secret-use. The socket's permissions authenticate the
// gateway. It stores no token and logs none.
package tokenbroker

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/garamsh/sluice/tokenapi/tokenv1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	connection "github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1"
	"github.com/garamsh/garam/garam-desktop/internal/botrun"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
)

const (
	// Namespace is the namespace of the Sandbox the desktop names each
	// registered bot's workspace by in the gateway's table: a PC has no
	// Kubernetes, so the name is the desktop's own (ADR-0346 decision 2).
	Namespace = "garam-desktop"
	// maxMessage bounds a request: a connection, a Sandbox and a principal
	// of at most 1024 bytes.
	maxMessage = 16 << 10
	// endWait bounds the end of the broker, within which an app that hands
	// over lets go of its work.
	endWait = 5 * time.Second
	// requestTimeout bounds one call to garam. The gateway waits on it and
	// asks again itself.
	requestTimeout = 10 * time.Second
	// maxLifetime is the longest a delegated token lives (garam-server
	// ADR-0362).
	maxLifetime = 10 * time.Minute
	// runReuse is the longest the gateway keeps a token that names a run.
	// It knows no runs, so within it a bot's next run may be lent one of
	// the run before.
	runReuse = 10 * time.Second
	// maxScope is how many actions an exchange may name.
	maxScope = 32
	// dpop is the token type of a token bound to the proof key.
	dpop = "DPoP"
)

// Token is garam's answer: an access token and where it goes.
type Token struct {
	AccessToken string
	ExpiresAt   time.Time
	Hosts       []string
	Header      Header
	// UserAgentComment is what the gateway appends to the User-Agent of
	// a request it puts the token in, empty for none.
	UserAgentComment string
	// TokenType is how the host reads the token, Bearer, as garam
	// answered it.
	TokenType string
}

// Header is the header a token goes in, and the scheme before it, empty
// for none.
type Header struct {
	Name   string
	Scheme string
}

// Refusal is garam's answer other than a token: its HTTP status and,
// where it named one, its OAuth error.
type Refusal struct {
	Status int
	Code   string
}

func (r *Refusal) Error() string { return fmt.Sprintf("garam answered %d %s", r.Status, r.Code) }

// Service is a connection the desktop exchanges for itself, as garam's
// own API: the audience and scope the exchange names, and where and how
// the gateway presents the token.
type Service struct {
	Audience string
	// Scope names one to 32 actions.
	Scope  []string
	Hosts  []string
	Header Header
}

// Delegated is the token garam issued for one bot.
type Delegated struct {
	AccessToken string
	// TokenType is the token_type garam answered.
	TokenType string
	ExpiresIn time.Duration
}

// Delegator exchanges the session's access token and an assertion the
// session's key signs for a token of the bot bound to proofJWK
// (garam-server ADR-0372). Its error is a *Refusal where garam answered
// one.
type Delegator interface {
	Exchange(ctx context.Context, bot string, proofJWK json.RawMessage, audience string, scope []string) (Delegated, error)
}

// Garam asks garam for the access token of connection for the
// registered bot acting, with its delegated token. Its error is a
// *Refusal where garam answered one.
type Garam interface {
	ConnectionToken(ctx context.Context, acting registeredbot.Acting, connection string) (Token, error)
}

// Principal is the bot a workspace belongs to.
type Principal struct {
	// Bot is the bot's GRN: the sub of its assertion and the act.sub of
	// its token.
	Bot string
	// Acting answers the registration the bot acts as for a connection
	// garam is asked for, and false where this PC holds none. A personal
	// bot has none.
	Acting func(ctx context.Context) (registeredbot.Acting, bool, error)
	// InRun is ctx naming the run the bot is at (botrun.Of), and ctx
	// itself where it is at none. A personal bot has no runs, and nil.
	InRun func(ctx context.Context) (context.Context, error)
}

// Workspaces answers the bot whose workspace the gateway knows by the
// Sandbox name and uid the desktop wrote for it, and false for any
// other.
type Workspaces interface {
	PrincipalFor(ctx context.Context, sandboxName, uid string) (Principal, bool, error)
}

// Config is what a Broker is made from.
type Config struct {
	Workspaces Workspaces
	Garam      Garam
	// Services are the connections, by name, answered by Delegation.
	Services   map[string]Service
	Delegation Delegator
	Log        *slog.Logger
	// Now is time.Now when nil.
	Now func() time.Time
}

// Broker serves TokenBroker.
type Broker struct {
	tokenv1.UnimplementedTokenBrokerServer

	cfg Config
}

// New returns a Broker under cfg.
func New(cfg Config) *Broker {
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	return &Broker{cfg: cfg}
}

// Serve serves the broker on a Unix socket at path, mode 0600, in place
// of any socket left there, until ctx ends. The folder must be the
// owner's alone already: the socket's mode is not all that keeps
// another of the owner's processes out (egresssocket).
func (b *Broker) Serve(ctx context.Context, path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove the token broker's old socket: %w", err)
	}
	if !ownersAlone(filepath.Dir(path)) {
		return fmt.Errorf("the token broker's folder %s is not the owner's alone", filepath.Dir(path))
	}
	l, err := (&net.ListenConfig{}).Listen(ctx, "unix", path)
	if err != nil {
		return fmt.Errorf("listen for the token broker: %w", err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		_ = l.Close()
		return fmt.Errorf("narrow the token broker's socket: %w", err)
	}
	srv := grpc.NewServer(grpc.MaxRecvMsgSize(maxMessage))
	tokenv1.RegisterTokenBrokerServer(srv, b)
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		<-ctx.Done()
		// The questions in hand are answered: the app that follows this
		// one takes the next.
		late := time.AfterFunc(endWait, srv.Stop)
		defer late.Stop()
		srv.GracefulStop()
	}()
	if err := srv.Serve(l); err != nil && ctx.Err() == nil {
		return fmt.Errorf("serve the token broker: %w", err)
	}
	<-ended
	return nil
}

// IssueToken names the registered bot whose workspace asks and answers
// garam's token or its refusal by the gRPC code ADR-0346 decision 3
// names. A Sandbox the desktop did not write for an active registered
// bot is refused without asking. The request's principal is read for
// nothing.
func (b *Broker) IssueToken(ctx context.Context, req *tokenv1.IssueTokenRequest) (*tokenv1.IssueTokenResponse, error) {
	sandbox := req.GetWorkspace().GetSandbox()
	if sandbox == nil || req.GetConnection() == "" {
		return nil, status.Error(codes.InvalidArgument, "the request names no Sandbox or no connection")
	}
	log := b.cfg.Log.With("connection", req.GetConnection(), "workspace", sandbox.GetName())
	notOurs := status.Error(codes.PermissionDenied, "the workspace may not use the connection")
	if sandbox.GetNamespace() != Namespace {
		log.Info("a token request is refused: the Sandbox is not the desktop's")
		return nil, notOurs
	}
	principal, ok, err := b.cfg.Workspaces.PrincipalFor(ctx, sandbox.GetName(), sandbox.GetUid())
	switch {
	case err != nil:
		log.Warn("a token request is refused: the registrations could not be read", "error", err)
		return nil, status.Error(codes.Unavailable, "the registrations could not be read")
	case !ok:
		log.Info("a token request is refused: no bot has the workspace")
		return nil, notOurs
	}
	log = log.With("bot", principal.Bot)
	ask, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	if principal.InRun != nil {
		ask, err = principal.InRun(ask)
		if err != nil {
			log.Warn("a token request is refused: the bot's runs could not be read", "error", err)
			return nil, status.Error(codes.Unavailable, "the bot's runs could not be read")
		}
	}
	if service, ok := b.cfg.Services[req.GetConnection()]; ok {
		return b.delegate(ask, log, principal.Bot, req.GetProofJwk(), service)
	}
	if principal.Acting == nil {
		log.Info("a token request is refused: a personal bot holds no connection garam is asked for")
		return nil, notOurs
	}
	acting, ok, err := principal.Acting(ctx)
	switch {
	case err != nil:
		log.Warn("a token request is refused: the registrations could not be read", "error", err)
		return nil, status.Error(codes.Unavailable, "the registrations could not be read")
	case !ok:
		log.Info("a token request is refused: this PC holds no registration the bot acts as")
		return nil, notOurs
	}
	token, err := b.cfg.Garam.ConnectionToken(ask, acting, req.GetConnection())
	if err == nil {
		err = check(token, b.cfg.Now())
	}
	if err != nil {
		refused := refusalStatus(err)
		log.Info("garam issued no token", "code", status.Code(refused).String(), "error", err)
		return nil, refused
	}
	log.Info("a token is issued", "expiresAt", token.ExpiresAt)
	return &tokenv1.IssueTokenResponse{
		AccessToken: token.AccessToken, ExpiresAt: timestamppb.New(b.reused(ask, token.ExpiresAt)), Hosts: token.Hosts,
		Header: &tokenv1.Header{Name: token.Header.Name, Scheme: token.Header.Scheme}, UserAgentComment: token.UserAgentComment,
		TokenType: token.TokenType,
	}, nil
}

// delegate answers a service's token by the exchange of garam-server
// ADR-0372, bound to proofJWK, the key the gateway sent. It refuses an
// answer that is not what the exchange asks for: a token that lives
// over ten minutes, one that is not DPoP, one not bound to the key, one
// whose actor is not the bot, or one with no owner.
func (b *Broker) delegate(ctx context.Context, log *slog.Logger, bot, proofJWK string, service Service) (*tokenv1.IssueTokenResponse, error) {
	if b.cfg.Delegation == nil || len(service.Scope) == 0 || len(service.Scope) > maxScope {
		log.Error("a service is configured and no exchange can be made for it")
		return nil, status.Error(codes.Unavailable, "garam issued no token now")
	}
	key, err := connection.ParseProofKey([]byte(proofJWK))
	if err != nil {
		log.Info("a token request is refused: the proof key does not check")
		return nil, status.Error(codes.InvalidArgument, "the request carries no proof key that checks")
	}
	started := b.cfg.Now()
	delegated, err := b.cfg.Delegation.Exchange(ctx, bot, json.RawMessage(proofJWK), service.Audience, service.Scope)
	var owner string
	var expiry time.Time
	if err == nil {
		owner, expiry, err = checkDelegated(delegated, bot, key.Thumbprint(), service.Scope, started)
	}
	if err != nil {
		refused := delegationStatus(err)
		log.Info("garam issued no token", "code", status.Code(refused).String(), "error", err)
		return nil, refused
	}
	// The lifetime runs from the request's start: garam began counting
	// after it, so the token never outlives what the broker believes.
	expires := started.Add(delegated.ExpiresIn)
	if expiry.Before(expires) {
		expires = expiry
	}
	log.Info("a token is issued", "expiresAt", expires, "tokenType", delegated.TokenType)
	comment, ok := connection.UserAgentCommentOf(bot, owner)
	if !ok {
		log.Warn("no user-agent comment is sent: the bot's or its owner's GRN holds a character the comment does not allow")
	}
	return &tokenv1.IssueTokenResponse{
		AccessToken: delegated.AccessToken, ExpiresAt: timestamppb.New(b.reused(ctx, expires)), Hosts: slices.Clone(service.Hosts),
		Header:           &tokenv1.Header{Name: service.Header.Name, Scheme: service.Header.Scheme},
		UserAgentComment: comment, TokenType: dpop,
	}, nil
}

// reused is when the gateway is to ask again for a token that expires
// at expires.
func (b *Broker) reused(ctx context.Context, expires time.Time) time.Time {
	if botrun.Of(ctx) == "" {
		return expires
	}
	if again := b.cfg.Now().Add(runReuse); again.Before(expires) {
		return again
	}
	return expires
}

// checkDelegated refuses what garam answered unless it is a DPoP token
// of at most ten minutes, bound to jkt, acting for bot, with an owner,
// that expires after started and is scoped to exactly scope, and
// answers the owner's GRN and the token's own expiry. The signature is not checked: garam
// issued the token over the connection the session holds, and the
// broker checks only that it is the token it asked for.
func checkDelegated(d Delegated, bot, jkt string, scope []string, started time.Time) (string, time.Time, error) {
	var claims struct {
		Subject string `json:"sub"`
		Expires *int64 `json:"exp"`
		Scope   string `json:"scope"`
		Actor   struct {
			Subject string `json:"sub"`
		} `json:"act"`
		Confirmation struct {
			JKT string `json:"jkt"`
		} `json:"cnf"`
	}
	parts := strings.Split(d.AccessToken, ".")
	payload, decoded := []byte(nil), error(nil)
	if len(parts) == 3 {
		payload, decoded = base64.RawURLEncoding.DecodeString(parts[1])
	}
	switch {
	case d.ExpiresIn <= 0 || d.ExpiresIn > maxLifetime:
		return "", time.Time{}, fmt.Errorf("%w: the token lives %s, over the %s the exchange allows", errAnswer, d.ExpiresIn, maxLifetime)
	case !strings.EqualFold(d.TokenType, dpop):
		return "", time.Time{}, fmt.Errorf("%w: the token is not a DPoP token", errAnswer)
	case len(parts) != 3 || decoded != nil || json.Unmarshal(payload, &claims) != nil:
		return "", time.Time{}, fmt.Errorf("%w: the token is not a JWT", errAnswer)
	case claims.Subject == "":
		return "", time.Time{}, fmt.Errorf("%w: the token names no owner", errAnswer)
	case claims.Confirmation.JKT != jkt:
		return "", time.Time{}, fmt.Errorf("%w: the token is not bound to the key the request carried", errAnswer)
	case claims.Actor.Subject != bot:
		return "", time.Time{}, fmt.Errorf("%w: the token does not act for the bot asked", errAnswer)
	case claims.Expires == nil || !time.Unix(*claims.Expires, 0).After(started):
		return "", time.Time{}, fmt.Errorf("%w: the token carries no expiry after the request", errAnswer)
	case !sameScope(claims.Scope, scope):
		return "", time.Time{}, fmt.Errorf("%w: the token is not scoped to what was asked", errAnswer)
	}
	for i := 0; i < len(d.AccessToken); i++ {
		if c := d.AccessToken[i]; c < 0x21 || c > 0x7e {
			return "", time.Time{}, fmt.Errorf("%w: the token is not visible ASCII", errAnswer)
		}
	}
	return claims.Subject, time.Unix(*claims.Expires, 0), nil
}

// sameScope reports whether the scope claim names exactly the actions
// asked, in any order.
func sameScope(claim string, asked []string) bool {
	got := strings.Fields(claim)
	slices.Sort(got)
	want := slices.Sorted(slices.Values(asked))
	return slices.Equal(got, want)
}

// delegationStatus is the answer to the gateway for a failed exchange:
// a refusal garam decided, a 4xx other than a rejected session or a
// throttle, is permission denied, and every other failure, an answer
// that does not check among them, is unavailable. It carries none of
// garam's message.
func delegationStatus(err error) error {
	if refused, ok := errors.AsType[*Refusal](err); ok && refused.Status >= 400 && refused.Status < 500 &&
		refused.Status != 401 && refused.Status != 429 {
		if refused.Code == "invalid_request" {
			// The exchange the desktop made is malformed: no workspace's doing, and no retry mends it.
			return status.Error(codes.Internal, "the desktop's exchange is refused as malformed")
		}
		return status.Error(codes.PermissionDenied, "the workspace may not use the connection")
	}
	return status.Error(codes.Unavailable, "garam issued no token now")
}

// errAnswer is an answer of garam's the broker takes as no answer.
var errAnswer = errors.New("garam's answer does not check")

// check refuses an answer as cluster-connection CTOK-4 refuses one: a
// token that is not visible ASCII, an expiry not after now, or no host.
// The gateway checks the hosts and the header again itself.
func check(t Token, now time.Time) error {
	if t.AccessToken == "" || !t.ExpiresAt.After(now) || len(t.Hosts) == 0 || t.Header.Name == "" {
		return errAnswer
	}
	for i := 0; i < len(t.AccessToken); i++ {
		if c := t.AccessToken[i]; c < 0x21 || c > 0x7e {
			return errAnswer
		}
	}
	return nil
}

// refusalStatus is ADR-0346 decision 3's answer to the gateway for
// garam's err: 403, 404 and 409 by their codes, and every other answer,
// an answer that does not check and no answer, as unavailable. It
// carries none of garam's message.
func refusalStatus(err error) error {
	if refused, ok := errors.AsType[*Refusal](err); ok {
		switch refused.Status {
		case 403:
			return status.Error(codes.PermissionDenied, "the workspace may not use the connection")
		case 404:
			return status.Error(codes.NotFound, "no connection of the name")
		case 409:
			return status.Error(codes.FailedPrecondition, "the connection must be connected again")
		}
	}
	return status.Error(codes.Unavailable, "garam issued no token now")
}
