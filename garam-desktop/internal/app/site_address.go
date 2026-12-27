package app

import (
	"context"
	"log/slog"
	"net/netip"
	"sync/atomic"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/egress"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
	"github.com/garamsh/garam/garam-desktop/internal/siteaddress"
	"github.com/garamsh/garam/garam-desktop/internal/tokenbroker"
)

// SiteAddresses are the addresses inside a network that the owner
// confirmed for the names the bots' secrets and services go to, which
// the egress gateway follows (ADR-0449).
type SiteAddresses struct {
	siteaddress.Service
	// gateway is nil where the hub runs none.
	gateway *egress.Gateway
	// behind says that the gateway did not take the last change, or was
	// given a table without a site whose addresses could not be read.
	behind atomic.Bool
}

func newSiteAddresses(kept siteaddress.Repository, sites func(context.Context) ([]string, error), opts []siteaddress.Option) *SiteAddresses {
	s := &SiteAddresses{}
	s.Service = siteaddress.NewService(kept, sites, append([]siteaddress.Option{siteaddress.WithChanged(s.follow)}, opts...)...)
	return s
}

// follow has the gateway follow what the owner confirmed. A request that
// ended keeps no change from it.
func (s *SiteAddresses) follow(ctx context.Context) {
	if s.gateway == nil {
		return
	}
	// Inside sets it again where a site cannot be read.
	s.behind.Store(false)
	if err := s.gateway.Again(context.WithoutCancel(ctx)); err != nil {
		s.behind.Store(true)
		slog.WarnContext(ctx, "the egress gateway does not follow the sites' addresses yet", "error", err)
	}
}

// Inside implements siteaddress.Service. The gateway asks it as its table
// is made, which is made again where it could not answer.
func (s *SiteAddresses) Inside(ctx context.Context, host string) (bool, error) {
	ok, err := s.Service.Inside(ctx, host)
	if err != nil {
		s.behind.Store(true)
	}
	return ok, err
}

// LookUp looks every name up once.
func (s *SiteAddresses) LookUp(ctx context.Context) {
	if err := s.Look(ctx); err != nil && ctx.Err() == nil {
		slog.WarnContext(ctx, "the sites' addresses could not be looked up", "error", err)
	}
	if s.behind.Load() {
		s.follow(ctx)
	}
}

// Watch looks every name up at each tick until ctx ends.
func (s *SiteAddresses) Watch(ctx context.Context, tick <-chan time.Time) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick:
			s.LookUp(ctx)
		}
	}
}

// sitesInUse are the sites of the owner's HTTP secrets and the hosts of
// the services this PC's settings name.
func sitesInUse(ctx context.Context, secrets secret.Repository, services map[string]tokenbroker.Service) ([]string, error) {
	kept, err := secrets.List(ctx)
	if err != nil {
		return nil, err
	}
	var sites []string
	for _, k := range kept {
		if k.Kind == secret.KindHTTP {
			sites = append(sites, k.Sites...)
		}
	}
	for _, s := range services {
		sites = append(sites, s.Hosts...)
	}
	return sites, nil
}

// SiteAddress is a name the bots' secrets or services go to, with its
// addresses inside a network.
type SiteAddress struct {
	Host string `json:"host"`
	// Confirmed are the addresses the owner confirmed.
	Confirmed []string `json:"confirmed"`
	// Found are the addresses the name answers now, where the owner has
	// yet to confirm one: nothing is sent to one that is not confirmed.
	Found []string `json:"found"`
	// Barred are the addresses the name answers now, where nothing may be
	// sent to any of them and none can be confirmed.
	Barred []string `json:"barred"`
	// Taken says that Confirmed is what the name answered when garam first
	// kept addresses, and that the owner has yet to be told.
	Taken bool `json:"taken"`
}

// SiteAddresses lists the names with an address inside a network.
func (s *SecretService) SiteAddresses(ctx context.Context) ([]SiteAddress, error) {
	return siteAddresses(s.addresses.List(ctx))
}

// CheckSites looks up the names of sites, and answers those with an
// address the owner has yet to confirm, or none that can be.
func (s *SecretService) CheckSites(ctx context.Context, sites []string) ([]SiteAddress, error) {
	return siteAddresses(s.addresses.Check(ctx, sites))
}

// ConfirmSite has the name host go to addresses, which the owner read,
// and to no other inside a network.
func (s *SecretService) ConfirmSite(ctx context.Context, host string, addresses []string) error {
	read := make([]netip.Addr, 0, len(addresses))
	for _, a := range addresses {
		at, err := netip.ParseAddr(a)
		if err != nil {
			return siteaddress.ErrAddress
		}
		read = append(read, at)
	}
	return s.addresses.Confirm(ctx, host, read)
}

// SiteTold keeps that the owner read what was taken as confirmed for the
// name host.
func (s *SecretService) SiteTold(ctx context.Context, host string) error {
	return s.addresses.Told(ctx, host)
}

func siteAddresses(names []siteaddress.Name, err error) ([]SiteAddress, error) {
	if err != nil {
		return nil, err
	}
	all := make([]SiteAddress, 0, len(names))
	for _, n := range names {
		all = append(all, SiteAddress{
			Host: n.Host, Confirmed: addressTexts(n.Confirmed), Found: addressTexts(n.Found), Barred: addressTexts(n.Barred), Taken: n.Taken,
		})
	}
	return all, nil
}

func addressTexts(addresses []netip.Addr) []string {
	texts := make([]string, 0, len(addresses))
	for _, a := range addresses {
		texts = append(texts, a.String())
	}
	return texts
}
