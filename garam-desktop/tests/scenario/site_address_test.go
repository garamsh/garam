package scenario_test

import (
	"context"
	"errors"
	"maps"
	"net"
	"net/netip"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/garamsh/sluice/egressapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
	"github.com/garamsh/garam/garam-desktop/internal/siteaddress"
	"github.com/garamsh/garam/garam-desktop/internal/tokenbroker"
)

// inside are the addresses inside a network that the gateway may reach,
// by the destination, or the host of a model key.
func (c *control) inside() map[string][]string {
	c.mu.Lock()
	defer c.mu.Unlock()
	all := map[string][]string{}
	for _, w := range c.table.Workspaces {
		maps.Copy(all, w.InternalAddresses)
	}
	for _, s := range c.table.Secrets {
		if s.LLM != nil {
			all[s.Hosts[0]] = s.Addresses
		}
	}
	return all
}

// refuses has the gateway record that it refused host's address.
func (c *control) refuses(host, address string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.records = append(c.records, egressapi.Record{Seq: int64(len(c.records) + 1),
		RefusedAddress: &egressapi.RefusedAddress{Host: host, Port: 443, Address: netip.MustParseAddr(address)}})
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
	c, names := newControl(t), &nameServer{answers: map[string]string{"nas.example": "10.1.0.5", "service.example": "10.1.0.9", "api.anthropic.com": "10.1.0.12"}}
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
	key, err := s.hub.Secrets.Add(ctx, secret.NewSecret{Name: "Claude", Value: "v", Kind: secret.KindModel,
		Provider: secret.ProviderAnthropic, AllowedModels: []string{"m"}})
	require.NoError(t, err)
	require.NoError(t, s.hub.Secrets.Give(ctx, key.ID, "own"))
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
	at := func(nas, model string) map[string][]string {
		return map[string][]string{"nas.example:443": {nas}, "api.anthropic.com": {model}}
	}
	assert.Equal(t, at("10.1.0.5", "10.1.0.12"), c.inside())
	dialed, err := sent()
	require.ErrorIs(t, err, secret.ErrUnreachable)
	assert.Equal(t, []string{"10.1.0.5:443"}, dialed)

	// The request that meets the change asks the owner, and the gateway
	// goes on with the address of before.
	names.set("nas.example", "10.1.0.6")
	names.set("service.example", "10.1.0.10")
	dialed, err = sent()
	require.ErrorIs(t, err, secret.ErrUnreachable)
	require.ErrorContains(t, err, siteaddress.ErrWaiting.Error())
	assert.Empty(t, dialed)
	assert.Equal(t, []string{"nas.example"}, waiting())
	assert.Equal(t, at("10.1.0.5", "10.1.0.12"), c.inside())
	s.hub.Addresses.LookUp(ctx)
	assert.Equal(t, []string{"nas.example", "service.example"}, waiting())

	require.NoError(t, page.ConfirmSite(ctx, "nas.example", []string{"10.1.0.6"}))
	assert.Equal(t, []string{"service.example"}, waiting())
	assert.Equal(t, at("10.1.0.6", "10.1.0.12"), c.inside())
	dialed, _ = sent()
	assert.Equal(t, []string{"10.1.0.6:443"}, dialed)

	// What the gateway refused asks the owner too.
	names.set("api.anthropic.com", "10.1.0.13")
	s.hub.Addresses.Refused(ctx, nil)
	assert.Equal(t, []string{"service.example"}, waiting())
	c.refuses("api.anthropic.com", "10.1.0.13")
	reading, end := context.WithCancel(ctx)
	read := make(chan struct{})
	go func() { defer close(read); s.hub.LLMUsage.Run(reading) }()
	assert.Eventually(t, func() bool { return slices.Contains(waiting(), "api.anthropic.com") }, 10*time.Second, 10*time.Millisecond)
	end()
	<-read
	assert.Equal(t, at("10.1.0.6", "10.1.0.12"), c.inside())
	require.NoError(t, page.ConfirmSite(ctx, "api.anthropic.com", []string{"10.1.0.13"}))
	assert.Equal(t, at("10.1.0.6", "10.1.0.13"), c.inside())
	require.ErrorIs(t, page.ConfirmSite(ctx, "nas.example", []string{"127.0.0.1"}), siteaddress.ErrAddress)
	require.ErrorIs(t, page.ConfirmSite(ctx, "nas.example", []string{"nas.example"}), siteaddress.ErrAddress)
}

// A site whose addresses could not be read as the gateway's table was
// made has them in it again after the next look-up, though no name
// changed.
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
	require.Equal(t, map[string][]string{"nas.example:443": {"10.1.0.5"}}, c.inside())

	_, err = s.db.ExecContext(ctx, "ALTER TABLE site_addresses RENAME TO away")
	require.NoError(t, err)
	give("Other", "nas.example:8443")
	require.Equal(t, map[string][]string{"nas.example:443": {}, "nas.example:8443": {}}, c.inside())
	_, err = s.db.ExecContext(ctx, "ALTER TABLE away RENAME TO site_addresses")
	require.NoError(t, err)
	s.hub.Addresses.Refused(ctx, nil)
	assert.Equal(t, map[string][]string{"nas.example:443": {"10.1.0.5"}, "nas.example:8443": {"10.1.0.5"}}, c.inside())
}

// The owner's model keys of before keep the address they go to, though
// the sites were taken by a version that knew no model's address.
func TestSiteAddresses_TakeTheAddressOfAModelKeyThereWas(t *testing.T) {
	c, names := newControl(t), &nameServer{answers: map[string]string{"api.anthropic.com": "10.1.0.12", "nas.example": "10.1.0.5"}}
	s, _, _ := registeredScout(t, func(p *app.HubParts) { p.EgressDir, p.Addresses = c.dir, names.options() })
	ctx := t.Context()
	_, err := s.db.ExecContext(ctx, "INSERT INTO site_addresses_begun (id) VALUES (1)")
	require.NoError(t, err)
	_, err = s.hub.Participants.CreateBot(ctx, participant.NewBot{Name: "own"})
	require.NoError(t, err)
	for _, n := range []secret.NewSecret{
		{Name: "NAS", Value: "v", Sites: []string{"nas.example"}},
		{Name: "Claude", Value: "v", Kind: secret.KindModel, Provider: secret.ProviderAnthropic, AllowedModels: []string{"m"}},
	} {
		kept, err := s.hub.Secrets.Add(ctx, n)
		require.NoError(t, err)
		require.NoError(t, s.hub.Secrets.Give(ctx, kept.ID, "own"))
	}
	s.hub.Addresses.LookUp(ctx)
	assert.Equal(t, map[string][]string{"api.anthropic.com": {"10.1.0.12"}, "nas.example:443": {}}, c.inside())
	all, err := app.NewSecretService(s.hub.Secrets, s.hub.Addresses).SiteAddresses(ctx)
	require.NoError(t, err)
	require.Len(t, all, 2)
	assert.True(t, all[0].Taken, "the owner is told")
	assert.Equal(t, []string{"10.1.0.5"}, all[1].Found)
}
