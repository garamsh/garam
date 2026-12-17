package app

import (
	"context"
	"errors"

	"github.com/garamsh/garam/garam-desktop/internal/mvmd"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

// MvmdService is whether this PC runs mvmd for garam, and turning it on
// (#2485, ADR-0263). On a PC that does, the owner's HTTP secrets are
// kept in mvmd's egress gateway beside the keyring.
type MvmdService struct {
	host    *mvmd.Service
	secrets secret.Service
}

// NewMvmdService returns the service over host and the hub's secrets.
func NewMvmdService(host *mvmd.Service, secrets secret.Service) *MvmdService {
	return &MvmdService{host: host, secrets: secrets}
}

// Host answers whether this PC runs mvmd for garam.
func (s *MvmdService) Host(ctx context.Context) (mvmd.Host, error) {
	return s.host.Host(ctx)
}

// Enable sets mvmd up now, asking the owner for admin rights once, and
// on a PC it is ready on puts the owner's HTTP secrets in its egress
// gateway. A refusal, no KVM or a failed setup is an answer, and garam
// goes on without mvmd.
func (s *MvmdService) Enable(ctx context.Context) (mvmd.Host, error) {
	host, err := s.host.Enable(ctx)
	if err != nil || !host.Ready() {
		return host, err
	}
	return host, s.secrets.SyncGateway(ctx)
}

// StartMvmd is mvmd's part of the app's start: it sets mvmd up where
// garam never asked on this PC and mvmd is installed, renews a caller
// certificate that is due, and brings the egress gateway in step with
// the hub, so a change the gateway refused earlier, or one made while
// mvmd was down, reaches it. The gateway is brought in step whatever
// the steps before came to, and the failures are answered together.
func StartMvmd(ctx context.Context, host *mvmd.Service, secrets secret.Service) error {
	set, err := host.FirstRun(ctx)
	if err == nil && set.Ready() {
		_, err = host.Renew(ctx)
	}
	return errors.Join(err, secrets.SyncGateway(ctx))
}

// onMvmd reports whether the bot works in a workspace of mvmd, which a
// daemon not reached answers no to: such a bot is given no stand-in it
// could not send through a gateway.
func onMvmd(ctx context.Context, daemon *place.Client, bot string) (bool, error) {
	if daemon == nil {
		return false, nil
	}
	return daemon.OnMvmd(ctx, bot)
}
