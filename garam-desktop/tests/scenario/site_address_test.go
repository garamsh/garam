package scenario_test

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"slices"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
	"github.com/garamsh/garam/garam-desktop/internal/siteaddress"
	"github.com/garamsh/garam/garam-desktop/internal/tokenbroker"
)

// inside are the destinations the gateway may reach inside a network.
func (c *control) inside() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	all := []string{}
	for _, w := range c.table.Workspaces {
		all = append(all, w.Internal...)
	}
	return all
}

// nameServer answers each name with the one address it has.
type nameServer struct {
	mu      sync.Mutex
	answers map[string]string
	dialed  []string
}

func (n *nameServer) set(host, address string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.answers[host] = address
}

func (n *nameServer) options() []siteaddress.Option {
	return []siteaddress.Option{
		siteaddress.WithNetwork(netip.MustParsePrefix("127.0.0.1/8")),
		siteaddress.WithResolver(func(_ context.Context, _, host string) ([]netip.Addr, error) {
			n.mu.Lock()
			defer n.mu.Unlock()
			at, err := netip.ParseAddr(n.answers[host])
			return []netip.Addr{at}, err
		}),
		siteaddress.WithDial(func(_ context.Context, _, address string) (net.Conn, error) {
			n.mu.Lock()
			defer n.mu.Unlock()
			n.dialed = append(n.dialed, address)
			return nil, errors.New("nothing listens")
		}),
	}
}

// What a bot sends with a secret goes to the addresses the owner
// confirmed, over the hub and the gateway alike.
func TestSecret_GoesToTheAddressTheOwnerConfirmedAlone(t *testing.T) {
	c, names := newControl(t), &nameServer{answers: map[string]string{"nas.example": "10.1.0.5", "service.example": "10.1.0.9"}}
	s, _, _ := registeredScout(t, func(p *app.HubParts) {
		p.EgressDir, p.Addresses = c.dir, names.options()
		p.TokenServices = map[string]tokenbroker.Service{"service": {Hosts: []string{"service.example:8443"}}}
	})
	ctx := t.Context()
	_, err := s.hub.Participants.CreateBot(ctx, participant.NewBot{Name: "own"})
	require.NoError(t, err)
	kept, err := s.hub.Secrets.Add(ctx, secret.NewSecret{Name: "NAS", Value: "v", Sites: []string{"nas.example"}})
	require.NoError(t, err)
	require.NoError(t, s.hub.Secrets.Give(ctx, kept.ID, "own"))
	page := app.NewSecretService(s.hub.Secrets, s.hub.Addresses)
	waiting := func() []string {
		all, err := page.SiteAddresses(ctx)
		require.NoError(t, err)
		var hosts []string
		for _, one := range all {
			if len(one.Found) > 0 {
				hosts = append(hosts, one.Host)
			}
		}
		return hosts
	}
	sent := func() ([]string, error) {
		names.mu.Lock()
		names.dialed = nil
		names.mu.Unlock()
		_, err := s.hub.Secrets.Send(ctx, "own", secret.Request{Secret: kept.ID, URL: "https://nas.example/?key=" + secret.Placeholder})
		names.mu.Lock()
		defer names.mu.Unlock()
		return slices.Clone(names.dialed), err
	}

	// The first start takes what the names of before answer.
	s.hub.Addresses.LookUp(ctx)
	assert.Empty(t, waiting())
	assert.Contains(t, c.inside(), "nas.example:443")
	dialed, err := sent()
	require.ErrorIs(t, err, secret.ErrUnreachable)
	assert.Equal(t, []string{"10.1.0.5:443"}, dialed)

	// The request that meets the change closes the gateway too.
	names.set("nas.example", "10.1.0.6")
	names.set("service.example", "10.1.0.10")
	dialed, err = sent()
	require.ErrorIs(t, err, secret.ErrUnreachable)
	require.ErrorContains(t, err, siteaddress.ErrWaiting.Error())
	assert.Empty(t, dialed)
	assert.Equal(t, []string{"nas.example"}, waiting())
	assert.NotContains(t, c.inside(), "nas.example:443")
	s.hub.Addresses.LookUp(ctx)
	assert.Equal(t, []string{"nas.example", "service.example"}, waiting())

	require.NoError(t, page.ConfirmSite(ctx, "nas.example", []string{"10.1.0.6"}))
	assert.Equal(t, []string{"service.example"}, waiting())
	assert.Contains(t, c.inside(), "nas.example:443")
	dialed, _ = sent()
	assert.Equal(t, []string{"10.1.0.6:443"}, dialed)
	require.ErrorIs(t, page.ConfirmSite(ctx, "nas.example", []string{"127.0.0.1"}), siteaddress.ErrAddress)
	require.ErrorIs(t, page.ConfirmSite(ctx, "nas.example", []string{"nas.example"}), siteaddress.ErrAddress)
}

// A site whose addresses could not be read as the gateway's table was
// made is in it again after the next look-up, though no name changed.
func TestSiteAddresses_SetTheTableAgainThatCouldNotBeRead(t *testing.T) {
	c, names := newControl(t), &nameServer{answers: map[string]string{"nas.example": "10.1.0.5"}}
	s, _, _ := registeredScout(t, func(p *app.HubParts) { p.EgressDir, p.Addresses = c.dir, names.options() })
	ctx := t.Context()
	_, err := s.hub.Participants.CreateBot(ctx, participant.NewBot{Name: "own"})
	require.NoError(t, err)
	give := func(name, site string) {
		kept, err := s.hub.Secrets.Add(ctx, secret.NewSecret{Name: name, Value: "v", Sites: []string{site}})
		require.NoError(t, err)
		require.NoError(t, s.hub.Secrets.Give(ctx, kept.ID, "own"))
	}
	give("NAS", "nas.example")
	s.hub.Addresses.LookUp(ctx)
	require.Contains(t, c.inside(), "nas.example:443")

	_, err = s.db.ExecContext(ctx, "ALTER TABLE site_addresses RENAME TO away")
	require.NoError(t, err)
	give("Other", "nas.example:8443")
	require.Empty(t, c.inside())
	_, err = s.db.ExecContext(ctx, "ALTER TABLE away RENAME TO site_addresses")
	require.NoError(t, err)
	s.hub.Addresses.LookUp(ctx)
	assert.ElementsMatch(t, []string{"nas.example:443", "nas.example:8443"}, c.inside())
}
