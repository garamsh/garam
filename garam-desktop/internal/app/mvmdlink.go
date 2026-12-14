package app

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/garam-desktop/internal/mvmd"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

// mvmdLinkEvery is how often the hub checks that the daemon holds the
// link it would hand: a renewal, a change of a bot's bindings and a
// daemon that restarted are each handed within it.
const mvmdLinkEvery = time.Minute

// Linker is the daemon's side of the mvmd link (interface 12 LINK-1).
type Linker interface {
	LinkMvmd(ctx context.Context, link v1alpha1.MvmdLink) error
	KindStatuses(ctx context.Context) ([]place.KindStatus, error)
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

// MvmdLink hands the daemon's mvmd provider garam's caller and each
// bot's bindings (bot ADR 0086, ADR-0296): at the app's start, after a
// renewal, after a change of the bindings, and whenever the daemon says
// it holds none, as after its restart. It renews the caller certificate
// in its last 30 days, which only the hub does.
type MvmdLink struct {
	host    *mvmd.Service
	secrets secret.Service
	daemon  Linker
	log     *slog.Logger
	// handed is the digest of the link last handed, so an unchanged one
	// is not handed again while the daemon holds it.
	handed [sha256.Size]byte
}

// NewMvmdLink returns the hand-over of host's caller and secrets' bindings to daemon.
func NewMvmdLink(host *mvmd.Service, secrets secret.Service, daemon Linker, log *slog.Logger) *MvmdLink {
	return &MvmdLink{host: host, secrets: secrets, daemon: daemon, log: log}
}

// Run hands the link now and every mvmdLinkEvery until ctx ends.
func (m *MvmdLink) Run(ctx context.Context) {
	for {
		if err := m.Step(ctx); err != nil && ctx.Err() == nil {
			m.log.Warn("hand the daemon mvmd's link", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(mvmdLinkEvery):
		}
	}
}

// Step renews a certificate that is due, brings the gateway in step,
// and hands the link where it differs from the one last handed or the
// daemon says its mvmd provider is not ready. A PC that does not run
// mvmd for garam, or whose daemon links no mvmd provider, is left alone.
func (m *MvmdLink) Step(ctx context.Context) error {
	host, err := m.host.Renew(ctx)
	if err != nil || !host.Ready() {
		return err
	}
	statuses, err := m.daemon.KindStatuses(ctx)
	if err != nil {
		return err
	}
	linked, links := false, false
	for _, s := range statuses {
		if s.Kind == place.KindMvmd {
			linked, links = s.Ready, s.Message != place.NotLinkedMessage
		}
	}
	if !links {
		return nil
	}
	syncErr := m.secrets.SyncGateway(ctx)
	bindings, err := m.secrets.Bindings(ctx)
	if err != nil {
		return errors.Join(syncErr, err)
	}
	link, err := mvmd.Link(host, bindings)
	if err != nil {
		return errors.Join(syncErr, err)
	}
	digest, err := json.Marshal(link)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(digest)
	if linked && sum == m.handed {
		return syncErr
	}
	if err := m.daemon.LinkMvmd(ctx, link); err != nil {
		return errors.Join(syncErr, err)
	}
	m.handed = sum
	m.log.Info("handed the daemon mvmd's link", "not_after", host.NotAfter, "bots_bound", len(link.Bindings))
	return syncErr
}
