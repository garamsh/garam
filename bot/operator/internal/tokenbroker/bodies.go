package tokenbroker

import (
	"context"
	"errors"
	"time"

	"github.com/garamsh/sluice/tokenapi/tokenv1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// Box is a container of a bot's body as the gateway names it (mica ADR 0261 item 11). PodUID and Container
// are the box. Namespace and Pod help to find it and decide nothing.
type Box struct {
	PodUID, Container string
	Namespace, Pod    string
}

// Bodies answers what the boxes of the bots' bodies may have a token for (bot ADR 0153).
type Bodies interface {
	// Grant answers the one token box may have by the name connection: ErrNotGranted for a box that is no
	// body's now, or has none by that name.
	Grant(ctx context.Context, box Box, connection string) (Grant, error)
}

// Grant is a token a box may have.
type Grant struct {
	// Bot is the uid of the box's Bot, and OfRun whether the token is of the run the Bot is at, and so is to
	// be dropped as that ends.
	Bot   string
	OfRun bool
	// Hosts are where the gateway may send the token, as a bearer token.
	Hosts []string
	// Issue makes the token and answers how long it lives: ErrNotGranted where the Bot lost the right to it,
	// and ErrNoRun where it is of a run and the Bot is at none.
	Issue func(ctx context.Context) (token string, life time.Duration, err error)
}

var (
	// ErrNotGranted is a box that may not have the token it asks for.
	ErrNotGranted = errors.New("the box may not have the token")
	// ErrNoRun is a run's token asked for while the Bot is at no run.
	ErrNoRun = errors.New("the bot is at no run")
)

// issueToBox answers the token box may have by the name connection, which the gateway then holds at. Its
// caller has admitted the gateway.
//
// sluice's IssueTokenRequest names no container yet, so IssueToken has no box to hand it (mica ADR 0261 §What
// sluice lacks).
func (b *Broker) issueToBox(ctx context.Context, box Box, connection string, at place) (*tokenv1.IssueTokenResponse, error) {
	log := b.cfg.Log.With("connection", connection, "namespace", box.Namespace, "pod", box.Pod, "container", box.Container)
	refuse := func(err error) error {
		refused := boxStatus(err)
		log.Info("a container's token request is refused", "code", status.Code(refused).String(), "error", err)
		return refused
	}
	if b.cfg.Bodies == nil {
		return nil, refuse(ErrNotGranted)
	}
	grant, err := b.cfg.Bodies.Grant(ctx, box, connection)
	if err != nil {
		return nil, refuse(err)
	}
	var held time.Time
	if grant.OfRun {
		answered := b.discards.asking(grant.Bot, at)
		defer func() { answered(held) }()
	}
	token, life, err := grant.Issue(ctx)
	if err != nil {
		return nil, refuse(err)
	}
	if grant.OfRun {
		life = b.runTokenLife(life, at)
	}
	expires := b.cfg.Now().Add(life)
	if grant.OfRun {
		held = expires
	}
	log.Info("a container's token is issued", "botUID", grant.Bot, "expiresAt", expires)

	return &tokenv1.IssueTokenResponse{
		AccessToken: token, ExpiresAt: timestamppb.New(expires), Hosts: grant.Hosts,
		Header: &tokenv1.Header{Name: authorizationHeader, Scheme: bearerScheme}, TokenType: bearerScheme,
	}, nil
}

// boxStatus is the answer to the gateway for err.
func boxStatus(err error) error {
	switch {
	case errors.Is(err, ErrNotGranted):
		return status.Error(codes.PermissionDenied, "the workspace may not use the connection")
	case errors.Is(err, ErrNoRun):
		return errNoRunNow
	}

	return status.Error(codes.Unavailable, "no token can be issued now")
}
