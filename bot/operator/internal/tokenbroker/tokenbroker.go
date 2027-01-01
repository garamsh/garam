// Package tokenbroker is the cluster's app connection token broker: the connector serves sluice's
// sluice.token.v1.TokenBroker/IssueToken to its cluster's egress gateway, admits only the gateway's
// ServiceAccount by a TokenReview, names the Bot whose workspace asks from its own objects, and asks
// garam for the token by interface 4's connection token call (garam root ADR-0344, mvmd ADR 0174,
// sluice ADR 0008). A service the Bot's declaration names is answered by the delegation exchange of
// garam-server ADR-0362 under the bot's GRN instead, bound to the key the gateway sent, for the audience,
// scope and host the declaration says (garam ADR 0442 decision 12). It stores no token and logs none. By
// DiscardTokens it has a gateway drop the tokens of a run that ended (garam-bot ADR 0149, sluice ADR 0034).
package tokenbroker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/garamsh/sluice/tokenapi/tokenv1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	connection "github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1"
	"github.com/garamsh/garam/bot/operator/internal/machinetoken"
)

const (
	// PathPrefix begins the path of every call of the service, as gRPC names it over HTTP/2.
	PathPrefix  = "/" + serviceName + "/"
	serviceName = "sluice.token.v1.TokenBroker"
	// DefaultAudience is the audience the gateway's projected ServiceAccount token names for the broker.
	DefaultAudience = "garam-token-broker"
	// maxMessage bounds a request: a connection, a Sandbox with a principal of at most 1024 bytes or a container,
	// and a proof key.
	maxMessage = 16 << 10
)

// Workspace is the Bot a Sandbox of this release runs, as the Sandbox's labels name it, and the
// Sandbox's own uid.
type Workspace struct {
	UID          string
	BotNamespace string
	BotName      string
	BotUID       string
}

// Caller is whom a bearer token authenticates: the user, and the uid and the node of the Pod the token is bound
// to, empty for a token of none.
type Caller struct {
	User, Pod, Node string
}

// Reviewer reviews a bearer token for an audience by a TokenReview, answering the caller it
// authenticates, or false.
type Reviewer interface {
	Review(ctx context.Context, token, audience string) (caller Caller, ok bool, err error)
}

// Garam asks garam for a token (CTOK-1). Its error is a *Refusal where garam answered one.
type Garam interface {
	Issue(ctx context.Context, request connection.ConnectionTokenRequest) (connection.ConnectionToken, error)
}

// Bot is a garam-owned Bot this record applied: the declaration identifier garam knows it by, its GRN, its
// UID, and the services its declaration names, by name.
type Bot struct {
	DeclarationID string
	GRN           string
	UID           string
	Services      map[string]Service
}

// Delegator exchanges the instance's access token and an assertion for a bot's token bound to jwk
// (garam-server ADR-0362). Its error is a *machinetoken.DelegationError.
type Delegator interface {
	Exchange(ctx context.Context, bot, run string, jwk any, jkt, audience string, scope []string) (machinetoken.Delegated, error)
}

// Service is a service a Bot's declaration names: the audience and scope garam's exchange names, and where
// the gateway presents the token.
type Service struct {
	Audience string
	Scope    []string
	Hosts    []string
}

// The header the tokens the broker makes go in: a service's, which is bound to a key, by serviceScheme, and a
// body's by bearerScheme.
const (
	authorizationHeader = "Authorization"
	serviceScheme       = "DPoP"
	bearerScheme        = "Bearer"
)

// Config is what a Broker is made from.
type Config struct {
	// Senders are the ServiceAccounts, <namespace>/<name>, whose tokens the broker admits: the gateway's.
	// None admits no one.
	Senders []string
	// Audience is the audience a sender's token names, DefaultAudience when empty.
	Audience string
	Reviews  Reviewer
	// Workspace answers the Bot the Sandbox <namespace>/<name> of this release runs, and false for a
	// Sandbox it does not hold or that is not this release's.
	Workspace func(ctx context.Context, namespace, name string) (Workspace, bool, error)
	// Bot answers the garam-owned Bot this record applied at namespace/name from a declaration it holds,
	// and false for any other.
	Bot   func(namespace, name string) (Bot, bool)
	Garam Garam
	// Delegation answers the services the Bot's declaration names. Every other connection is asked of garam
	// by interface 4's connection token call.
	Delegation Delegator
	// Run is the run the Bot of uid is at, which its tokens are of, and false where it cannot be told, for which
	// no token is asked. Nil, or an empty run, is a token of none.
	Run func(uid string) (run string, ok bool)
	// Stands is whether run of the Bot of uid stands, asked before each token of a run, and Held is told until when
	// a gateway may use one. Both are set with Run.
	Stands func(ctx context.Context, uid, run string) bool
	Held   func(ctx context.Context, uid, run string, until time.Time)
	// OwnAudience answers whether a service of the cluster's own accepts audience, for which no service's
	// token is asked (interface 1 SVC-2).
	OwnAudience func(ctx context.Context, audience string) (bool, error)
	// Bodies answers the containers of the bots' bodies. Nil, no container is given a token.
	Bodies Bodies
	// ReviewEvery is how often the caller of a DiscardTokens stream is reviewed again, reviewEvery when 0.
	ReviewEvery time.Duration
	Log         *slog.Logger
	// Now is time.Now when nil.
	Now func() time.Time
}

// Broker serves TokenBroker.
type Broker struct {
	tokenv1.UnimplementedTokenBrokerServer

	cfg      Config
	senders  map[string]bool
	grpc     *grpc.Server
	discards *discards
	// done is closed by Close.
	done    chan struct{}
	closing sync.Once
}

// New returns a Broker under cfg.
func New(cfg Config) *Broker {
	if cfg.Audience == "" {
		cfg.Audience = DefaultAudience
	}
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.ReviewEvery == 0 {
		cfg.ReviewEvery = reviewEvery
	}
	senders := map[string]bool{}
	for _, s := range cfg.Senders {
		senders["system:serviceaccount:"+strings.Replace(s, "/", ":", 1)] = true
	}
	b := &Broker{cfg: cfg, senders: senders, discards: newDiscards(cfg.Now), done: make(chan struct{})}
	b.grpc = grpc.NewServer(grpc.MaxRecvMsgSize(maxMessage))
	tokenv1.RegisterTokenBrokerServer(b.grpc, b)
	return b
}

// ServeHTTP answers the service's calls over the HTTP/2 the connector's serving listener speaks.
func (b *Broker) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b.grpc.ServeHTTP(w, r)
}

// IssueToken admits the gateway, names the Bot whose workspace asks, and answers garam's token or its
// refusal by the gRPC code CTOK-6 names. A Sandbox this release did not make for a Bot it applied is
// refused without asking (CTOK-2). A container's request is answered of Bodies alone.
func (b *Broker) IssueToken(ctx context.Context, req *tokenv1.IssueTokenRequest) (*tokenv1.IssueTokenResponse, error) {
	caller, err := b.admit(ctx)
	if err != nil {
		b.cfg.Log.Warn("a token request is refused: the caller is not admitted", "error", err)
		return nil, errNotAdmitted
	}
	if req.GetWorkspace().GetContainer() != nil {
		return b.containerToken(ctx, req, caller)
	}
	sandbox := req.GetWorkspace().GetSandbox()
	if sandbox == nil {
		return nil, status.Error(codes.InvalidArgument, "the request names no Sandbox")
	}
	log := b.cfg.Log.With("connection", req.GetConnection(), "namespace", sandbox.GetNamespace(),
		"sandbox", sandbox.GetName())
	ask, bot, err := b.request(ctx, req, sandbox)
	if err != nil {
		code := status.Code(err)
		log.Info("a token request is refused", "code", code.String(), "error", err)
		return nil, err
	}
	log = log.With("bot", ask.Bot)
	if service, ok := bot.Services[req.GetConnection()]; ok {
		return b.delegate(ctx, log, ask, bot.UID, service, place{gateway: caller.Pod, workspace: req.GetWorkspace().GetId()})
	}
	var held time.Time
	at := place{gateway: caller.Pod, workspace: req.GetWorkspace().GetId()}
	answered := b.discards.asking(bot.UID, at)
	defer func() { answered(held) }()
	run, err := b.runOf(ctx, log, bot.UID)
	if err != nil {
		return nil, err
	}
	token, err := b.cfg.Garam.Issue(ctx, ask)
	if err == nil {
		err = connection.CheckConnectionToken(token, b.cfg.Now())
	}
	if err != nil {
		refused := refusalStatus(err)
		log.Info("garam issued no token", "code", status.Code(refused).String(), "error", err)
		return nil, refused
	}
	expires := token.ExpiresAt
	if b.cfg.Run != nil {
		// Of a run whose name is not known too: a gateway would use it for the next one, which garam is asked about.
		expires = b.runTokenExpiry(ctx, bot.UID, run, expires, at)
		held = expires
	}
	log.Info("a token is issued", "expiresAt", expires, "tokenType", token.TokenType)
	return &tokenv1.IssueTokenResponse{
		AccessToken: token.AccessToken, ExpiresAt: timestamppb.New(expires), Hosts: token.Hosts,
		Header:           &tokenv1.Header{Name: token.Header.Name, Scheme: token.Header.Scheme},
		UserAgentComment: token.UserAgentComment, TokenType: token.TokenType,
	}, nil
}

// refuseService answers why no token is asked for service: a declaration that names no scope or no host a
// token could go to, or an audience of the cluster's own.
func (b *Broker) refuseService(ctx context.Context, log *slog.Logger, service Service) error {
	refused := status.Error(codes.PermissionDenied, "the workspace may not use the connection")
	if service.Audience == "" || len(service.Scope) == 0 || len(service.Hosts) == 0 {
		log.Warn("a token request is refused: the service's declaration names no audience, no scope or no host")
		return refused
	}
	own, err := b.cfg.OwnAudience(ctx, service.Audience)
	switch {
	case err != nil:
		log.Warn("a token request is refused: the cluster's own audiences could not be read", "error", err)
		return status.Error(codes.Unavailable, "garam issued no token now")
	case own:
		log.Warn("a token request is refused: the service's audience is one of the cluster's own", "audience", service.Audience)
		return refused
	}
	return nil
}

const (
	// runTokenReuse is the longest life answered of a token of a run, which a gateway keeps it for. A run that
	// ends without its bot's process saying so is asked about meanwhile (Config.Held).
	runTokenReuse = time.Minute
	// runTokenReuseUntold is the same for a gateway that cannot be told to drop it. The gateway knows no run, so
	// it would send what it kept for the next one too, where garam takes it no more.
	runTokenReuseUntold = 10 * time.Second
)

// runTokenExpiry is until when a token of run of the Bot of uid that lives until expires is given, and then held at. Of
// an unnamed run nothing is asked on.
func (b *Broker) runTokenExpiry(ctx context.Context, uid, run string, expires time.Time, at place) time.Time {
	reuse := runTokenReuseUntold
	if b.discards.reaches(at) {
		reuse = runTokenReuse
	}
	if soon := b.cfg.Now().Add(reuse); soon.Before(expires) {
		expires = soon
	}
	if run != "" {
		b.cfg.Held(ctx, uid, run, expires)
	}

	return expires
}

// runOf is the run a token of the Bot of uid is of now, none's name where it is of none, and errNoRunNow where it
// cannot be told or does not stand.
func (b *Broker) runOf(ctx context.Context, log *slog.Logger, uid string) (string, error) {
	if b.cfg.Run == nil {
		return "", nil
	}
	refused := ""
	run, ok := b.cfg.Run(uid)
	switch {
	case !ok:
		refused = "the Bot's open ways do not tell one run the token could be of"
	case run != "" && !b.cfg.Stands(ctx, uid, run):
		refused = "the run does not stand"
	default:
		return run, nil
	}
	log.Info("a token request is refused", "code", codes.Unavailable.String(), "error", refused)
	return "", errNoRunNow
}

// delegate answers a service's token by the delegation exchange: the principal is the bot's GRN, and the
// token is bound to the key the gateway sent, which a service needs (garam-server ADR-0362). at is where the
// token is then held.
func (b *Broker) delegate(ctx context.Context, log *slog.Logger, ask connection.ConnectionTokenRequest, uid string, service Service, at place) (*tokenv1.IssueTokenResponse, error) {
	if err := b.refuseService(ctx, log, service); err != nil {
		return nil, err
	}
	if ask.ProofKey == nil {
		log.Info("a token request is refused", "code", codes.InvalidArgument.String(), "error", "the service's token is bound to a key the request does not carry")
		return nil, status.Error(codes.InvalidArgument, "the request carries no proof key")
	}
	var held time.Time
	answered := b.discards.asking(uid, at)
	defer func() { answered(held) }()
	run, err := b.runOf(ctx, log, uid)
	if err != nil {
		return nil, err
	}
	delegated, err := b.cfg.Delegation.Exchange(ctx, ask.Principal, run, ask.ProofKey, ask.ProofKey.Thumbprint(),
		service.Audience, service.Scope)
	if err != nil {
		refused := delegationStatus(err)
		log.Info("garam issued no token", "code", status.Code(refused).String(), "error", err)
		return nil, refused
	}
	expires := b.cfg.Now().Add(delegated.ExpiresIn)
	if run != "" {
		expires = b.runTokenExpiry(ctx, uid, run, expires, at)
		held = expires
	}
	log.Info("a token is issued", "expiresAt", expires, "tokenType", delegated.TokenType)
	comment, ok := connection.UserAgentCommentOf(ask.Principal, delegated.Owner)
	if !ok {
		log.Warn("no user-agent comment is sent: the bot's or its owner's GRN holds a character the comment does not allow")
	}
	return &tokenv1.IssueTokenResponse{
		AccessToken: delegated.AccessToken, ExpiresAt: timestamppb.New(expires), Hosts: service.Hosts,
		Header:           &tokenv1.Header{Name: authorizationHeader, Scheme: serviceScheme},
		UserAgentComment: comment, TokenType: delegated.TokenType,
	}, nil
}

// errNoRunNow is the answer where the run is what a token is refused for. The Bot's right stands and its next
// run is given one, so the gateway must not say that the workspace may not use the connection.
var errNoRunNow = status.Error(codes.Unavailable, "the bot is at no run a token can be had for now")

// delegationStatus is the answer to the gateway for a failed exchange: a refusal garam decided is
// permission denied, but for one of the run, and every other failure is unavailable. It carries none of
// garam's message.
func delegationStatus(err error) error {
	if failed, ok := errors.AsType[*machinetoken.DelegationError](err); ok && failed.Refused() {
		switch {
		case failed.Reason == machinetoken.ReasonRunOver || failed.Reason == machinetoken.ReasonNoRun:
			return errNoRunNow
		case failed.Code == "invalid_request":
			// The exchange the connector made is malformed: no workspace's doing, and no answer a retry mends.
			return status.Error(codes.Internal, "the connector's exchange is refused as malformed")
		}
		return status.Error(codes.PermissionDenied, "the workspace may not use the connection")
	}
	return status.Error(codes.Unavailable, "garam issued no token now")
}

// errNotAdmitted is the answer to a caller that is not a gateway's, or could not be reviewed.
var errNotAdmitted = status.Error(codes.Unauthenticated, "the caller is not admitted")

// errUnauthenticated is a token the review does not authenticate.
var errUnauthenticated = errors.New("the token does not authenticate for the broker's audience")

// admit reviews the call's bearer token, and answers its caller: it must authenticate one of the senders for
// the broker's audience.
func (b *Broker) admit(ctx context.Context) (Caller, error) {
	md, _ := metadata.FromIncomingContext(ctx)
	values := md.Get("authorization")
	if len(values) != 1 {
		return Caller{}, errors.New("the call carries no single authorization")
	}
	token, ok := strings.CutPrefix(values[0], "Bearer ")
	if !ok || token == "" {
		return Caller{}, errors.New("the authorization is not a bearer token")
	}
	caller, ok, err := b.cfg.Reviews.Review(ctx, token, b.cfg.Audience)
	switch {
	case err != nil:
		return Caller{}, fmt.Errorf("review the token: %w", err)
	case !ok:
		return Caller{}, errUnauthenticated
	case !b.senders[caller.User]:
		return Caller{}, fmt.Errorf("%s is not a sender the broker admits", caller.User)
	}
	return caller, nil
}

// request is CTOK-1's request for the call: the Bot the Sandbox runs, where the Sandbox is one this
// release made, with the uid named, for a garam-owned Bot this record applied (CTOK-2). It answers that Bot
// beside it.
func (b *Broker) request(ctx context.Context, req *tokenv1.IssueTokenRequest, sandbox *tokenv1.Sandbox) (connection.ConnectionTokenRequest, Bot, error) {
	notOurs := status.Error(codes.PermissionDenied, "the workspace may not use the connection")
	ask := connection.ConnectionTokenRequest{
		Connection: req.GetConnection(), Principal: req.GetPrincipal(),
		Sandbox: connection.Sandbox{Namespace: sandbox.GetNamespace(), Name: sandbox.GetName(), UID: sandbox.GetUid()},
		// A stand-in until the Bot is named, so the request's own members are checked first.
		Bot: "-",
	}
	if err := connection.CheckConnectionTokenRequest(ask); err != nil {
		return ask, Bot{}, status.Error(codes.InvalidArgument, "the request does not check")
	}
	ws, ok, err := b.cfg.Workspace(ctx, ask.Sandbox.Namespace, ask.Sandbox.Name)
	switch {
	case err != nil:
		return ask, Bot{}, status.Error(codes.Unavailable, "the Sandbox could not be read")
	case !ok || ws.UID != ask.Sandbox.UID:
		return ask, Bot{}, notOurs
	}
	bot, ok := b.cfg.Bot(ws.BotNamespace, ws.BotName)
	if !ok || bot.UID != ws.BotUID {
		return ask, Bot{}, notOurs
	}
	ask.Bot = bot.DeclarationID
	if bot.GRN == "" || ask.Principal != bot.GRN {
		// The principal is the bot's GRN (CTOK-3): a Bot with none, or a workspace asking for another
		// principal's token, is refused.
		return ask, Bot{}, notOurs
	}
	if key := req.GetProofJwk(); key != "" {
		parsed, err := connection.ParseProofKey([]byte(key))
		if err != nil {
			return ask, Bot{}, status.Error(codes.InvalidArgument, "the proof key does not check")
		}
		ask.ProofKey = &parsed
	}
	if connection.CheckConnectionTokenRequest(ask) != nil {
		return ask, Bot{}, notOurs
	}
	return ask, bot, nil
}

// Refusal is garam's answer other than a token: its status and T-5 code.
type Refusal struct {
	Status int
	Code   string
}

func (r *Refusal) Error() string { return fmt.Sprintf("garam answered %d %s", r.Status, r.Code) }

// refusalStatus is CTOK-6's answer to the gateway for garam's err: 403, 404 and 409 by their codes, and
// every other answer, an answer that does not check and no answer, as unavailable. It carries none of
// garam's message.
func refusalStatus(err error) error {
	if refused, ok := errors.AsType[*Refusal](err); ok {
		switch refused.Status {
		case http.StatusForbidden:
			return status.Error(codes.PermissionDenied, "the workspace may not use the connection")
		case http.StatusNotFound:
			return status.Error(codes.NotFound, "no connection of the name")
		case http.StatusConflict:
			return status.Error(codes.FailedPrecondition, "the connection must be connected again")
		}
	}
	return status.Error(codes.Unavailable, "garam issued no token now")
}
