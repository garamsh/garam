package app

import (
	"context"
	"errors"

	"github.com/garamsh/garam/garam-desktop/internal/mvmd"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

// MvmdService is whether this PC runs mvmd for garam, and turning it on
// (#2485, ADR-0263). The owner's HTTP secrets are kept in the egress
// gateway the app runs on its own, whether or not the PC runs mvmd (bot
// ADR 0096).
type MvmdService struct {
	host *mvmd.Service
}

// NewMvmdService returns the service over host.
func NewMvmdService(host *mvmd.Service) *MvmdService {
	return &MvmdService{host: host}
}

// Host answers whether this PC runs mvmd for garam.
func (s *MvmdService) Host(ctx context.Context) (mvmd.Host, error) {
	return s.host.Host(ctx)
}

// Enable sets mvmd up now, asking the owner for admin rights once. A
// refusal, no KVM or a failed setup is an answer, and garam goes on
// without mvmd.
func (s *MvmdService) Enable(ctx context.Context) (mvmd.Host, error) {
	return s.host.Enable(ctx)
}

// StartMvmd is mvmd's part of the app's start: it sets mvmd up where
// garam never asked on this PC and mvmd is installed, and brings the
// egress gateway in step with the hub, so a change the gateway refused
// earlier, or one made while it was down, reaches it. The gateway is
// brought in step whatever the setup came to, and the failures are
// answered together.
func StartMvmd(ctx context.Context, host *mvmd.Service, secrets secret.Service) error {
	_, err := host.FirstRun(ctx)
	return errors.Join(err, secrets.SyncGateway(ctx))
}

// throughGateway reports whether the bot's requests go through a
// gateway that puts its secrets in, which a daemon not reached answers
// no to: such a bot is given no stand-in it could not send through one.
func throughGateway(ctx context.Context, daemon *place.Client, bot string) (bool, error) {
	if daemon == nil {
		return false, nil
	}
	return daemon.ThroughGateway(ctx, bot)
}
