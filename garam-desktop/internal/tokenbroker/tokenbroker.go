// Package tokenbroker is the PC's app connection token broker: the
// desktop serves sluice's sluice.token.v1.TokenBroker/IssueToken to the
// PC's egress gateway on a Unix socket of mode 0600, names the
// registered bot whose workspace asks from the Sandbox the desktop
// wrote for that workspace in the gateway's table, and asks garam for
// the token with that bot's own credential (ADR-0346, sluice ADR 0008).
// The socket's permissions authenticate the gateway. It stores no token
// and logs none.
package tokenbroker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"time"

	"github.com/garamsh/sluice/tokenapi/tokenv1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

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
	// requestTimeout bounds one call to garam. The gateway waits on it and
	// asks again itself.
	requestTimeout = 10 * time.Second
)

// Token is garam's answer: an access token and where it goes.
type Token struct {
	AccessToken string
	ExpiresAt   time.Time
	Hosts       []string
	Header      Header
}

// Header is the header a token goes in, and the scheme before it, empty
// for none.
type Header struct {
	Name   string
	Scheme string
}

// Refusal is garam's answer other than a token: its HTTP status.
type Refusal struct {
	Status int
}

func (r *Refusal) Error() string { return fmt.Sprintf("garam answered %d", r.Status) }

// Garam asks garam for the access token of connection for the
// registered bot acting, with its own credential. Its error is a
// *Refusal where garam answered one.
type Garam interface {
	ConnectionToken(ctx context.Context, acting registeredbot.Acting, connection string) (Token, error)
}

// Workspaces answers the registered bot whose workspace the gateway
// knows by the Sandbox name and uid the desktop wrote for it, and false
// for any other.
type Workspaces interface {
	ActingFor(ctx context.Context, sandboxName, uid string) (registeredbot.Acting, bool, error)
}

// Config is what a Broker is made from.
type Config struct {
	Workspaces Workspaces
	Garam      Garam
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
	if info, err := os.Stat(filepath.Dir(path)); err != nil || info.Mode().Perm()&0o077 != 0 {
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
	go func() {
		<-ctx.Done()
		srv.Stop()
	}()
	if err := srv.Serve(l); err != nil && ctx.Err() == nil {
		return fmt.Errorf("serve the token broker: %w", err)
	}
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
	acting, ok, err := b.cfg.Workspaces.ActingFor(ctx, sandbox.GetName(), sandbox.GetUid())
	switch {
	case err != nil:
		log.Warn("a token request is refused: the registrations could not be read", "error", err)
		return nil, status.Error(codes.Unavailable, "the registrations could not be read")
	case !ok:
		log.Info("a token request is refused: no active registered bot has the workspace")
		return nil, notOurs
	}
	log = log.With("organization", acting.Organization, "bot", acting.Slug)
	ask, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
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
		AccessToken: token.AccessToken, ExpiresAt: timestamppb.New(token.ExpiresAt), Hosts: token.Hosts,
		Header: &tokenv1.Header{Name: token.Header.Name, Scheme: token.Header.Scheme},
	}, nil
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
