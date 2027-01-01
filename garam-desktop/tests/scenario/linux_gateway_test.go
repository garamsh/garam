//go:build unix

package scenario_test

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"os"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/egresssocket"
	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/bridge"
	"github.com/garamsh/garam/garam-desktop/internal/egress"
	"github.com/garamsh/garam/garam-desktop/internal/orgpolicy"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

// macGateway is the gateway of garam's Linux as a Mac's hub reaches it:
// over the bridge, with the gateway itself a control.
type macGateway struct {
	*control
	folder bridge.Folder
	copied string
	// there says whether the Mac has a Linux, and told counts the words
	// that it may hold what was revoked.
	there atomic.Bool
	told  atomic.Int32
}

func newMacGateway(t *testing.T) *macGateway {
	t.Helper()
	g := &macGateway{control: newControl(t), copied: shortDir(t), folder: bridge.Folder(shortDir(t))}
	g.there.Store(true)
	require.NoError(t, os.MkdirAll(egresssocket.Sockets(g.dir), 0o700))
	files := bridge.Files(t.TempDir(), egresssocket.Sockets(g.dir))
	lists := func(ctx context.Context, c net.Conn) error {
		if g.silent.Load() {
			return errors.Join(errors.New("silent"), c.Close())
		}
		return files(ctx, c)
	}
	quiet := slog.New(slog.DiscardHandler)
	pc, there := net.Pipe()
	joined := make(chan *bridge.Bridge, 1)
	go func() {
		b, err := bridge.Join(context.Background(), there, bridge.Linux, map[string]bridge.Target{
			bridge.Egress: bridge.Socket(egresssocket.Control(g.dir)),
			bridge.Lists:  lists,
		}, quiet)
		assert.NoError(t, err)
		joined <- b
	}()
	b, err := bridge.Join(t.Context(), pc, bridge.PC, g.folder.Targets(), quiet)
	require.NoError(t, err)
	end := <-joined
	require.NotNil(t, end)
	offered := make(chan struct{})
	go func() { defer close(offered); assert.NoError(t, b.Offer(context.Background(), g.folder)) }()
	t.Cleanup(func() { _, _ = b.Close(), end.Close(); <-offered })
	require.Eventually(t, func() bool { return g.folder.Remove(t.Context(), "models-listed") == nil }, 5*time.Second, 10*time.Millisecond)
	_, err = egress.NewLinux(g.copied, g.folder, quiet)
	require.NoError(t, err)
	return g
}

func shortDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "lg")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

func (g *macGateway) parts(p *app.HubParts) {
	p.EgressDir = g.copied
	p.EgressLinux = &app.EgressLinux{Folder: g.folder, Holds: g.there.Load, NotTakenBack: func() { g.told.Add(1) }}
}

// hosts are those the gateway's table has a secret go to.
func (c *control) hosts() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	hosts := []string{}
	for _, s := range c.table.Secrets {
		hosts = append(hosts, s.Hosts...)
	}
	slices.Sort(hosts)
	return hosts
}

// What is taken away while the gateway does not answer is told of on a
// Mac, and is gone from the gateway of a Mac and of a Linux PC alike once
// it answers again.
func TestSecret_WhatWasRevokedWhileTheGatewayWasSilentDoesNotStay(t *testing.T) {
	type revoking struct {
		// organization has the secret be a model key of a bot that works
		// for one.
		organization bool
		revoke       func(t *testing.T, s *story, id string)
		held, left   []string
	}
	sites := []string{"a.invalid", "b.invalid"}
	ways := map[string]revoking{
		"the secret is removed": {revoke: func(t *testing.T, s *story, id string) {
			_ = s.hub.Secrets.Remove(t.Context(), id)
		}, held: sites, left: []string{}},
		"a site is taken off": {revoke: func(t *testing.T, s *story, id string) {
			_, _ = s.hub.Secrets.Change(t.Context(), id, secret.Change{Name: "Web", Sites: []string{"a.invalid"}})
		}, held: sites, left: []string{"a.invalid"}},
		"the organization allows it no more": {organization: true, revoke: func(t *testing.T, s *story, _ string) {
			s.clock.advance(orgpolicy.DefaultMaxAge + time.Minute)
			_ = s.hub.Secrets.SyncGateway(t.Context())
		}, held: []string{"api.anthropic.com"}, left: []string{}},
	}
	for name, way := range ways {
		for _, pc := range []string{"a Mac", "a Linux PC"} {
			t.Run(name+", "+pc, func(t *testing.T) {
				var gateway *control
				var mac *macGateway
				away := &atomic.Bool{}
				s, _, r := registeredScout(t, func(p *app.HubParts) {
					p.Account = leaving{away: away}
					if pc == "a Mac" {
						mac = newMacGateway(t)
						mac.parts(p)
						gateway = mac.control
						return
					}
					gateway = newControl(t)
					p.EgressDir = gateway.dir
				})
				ctx := t.Context()
				given := secret.NewSecret{Name: "Web", Value: "v", Sites: []string{"a.invalid", "b.invalid"}}
				bot := r.Bot
				if way.organization {
					given = secret.NewSecret{
						Name: "Claude", Kind: secret.KindModel, Provider: secret.ProviderAnthropic, Value: "sk-ant-1", AllowedModels: []string{"claude-opus-5-6"},
					}
				} else {
					own, err := s.hub.Participants.CreateBot(ctx, participant.NewBot{Name: "own"})
					require.NoError(t, err)
					bot = own.ID
				}
				kept, err := s.hub.Secrets.Add(ctx, given)
				require.NoError(t, err)
				require.NoError(t, s.hub.Secrets.Give(ctx, kept.ID, bot))
				require.NoError(t, s.hub.Secrets.SyncGateway(ctx))
				require.Equal(t, way.held, gateway.hosts())
				away.Store(true)

				gateway.silent.Store(true)
				way.revoke(t, s, kept.ID)
				require.Equal(t, way.held, gateway.hosts(), "control: it holds it still")
				if mac != nil {
					assert.Positive(t, mac.told.Load())
				}
				assert.True(t, s.hub.Secrets.GatewayBehind(), "it is tried again")

				gateway.silent.Store(false)
				require.NoError(t, s.hub.Secrets.SyncGateway(ctx))
				assert.Equal(t, way.left, gateway.hosts())
			})
		}
	}
}

// A Mac with no Linux reaches no gateway by any path, and none is told of:
// what the owner confirms of a site's address reaches for none.
func TestSecret_AMacWithNoLinuxIsToldOfNothing(t *testing.T) {
	names := &nameServer{answers: map[string]string{"nas.example": "10.1.0.5"}}
	var mac *macGateway
	s, _, _ := registeredScout(t, func(p *app.HubParts) {
		mac = newMacGateway(t)
		mac.parts(p)
		p.Addresses = names.options()
	})
	ctx := t.Context()
	page := app.NewSecretService(s.hub.Secrets, s.hub.Addresses)
	kept, err := s.hub.Secrets.Add(ctx, secret.NewSecret{Name: "NAS", Value: "v", Sites: []string{"nas.example"}})
	require.NoError(t, err)
	own, err := s.hub.Participants.CreateBot(ctx, participant.NewBot{Name: "own"})
	require.NoError(t, err)
	require.NoError(t, s.hub.Secrets.Give(ctx, kept.ID, own.ID))
	require.NoError(t, s.hub.Secrets.SyncGateway(ctx))
	s.hub.Addresses.LookUp(ctx)
	require.NotEmpty(t, mac.hosts(), "control: it was given")

	// All of the Linux is removed, and what the app kept of it stays.
	mac.there.Store(false)
	mac.silent.Store(true)
	names.set("nas.example", "10.1.0.6")
	s.hub.Addresses.LookUp(ctx)
	require.NoError(t, page.ConfirmSite(ctx, "nas.example", []string{"10.1.0.6"}))
	assert.Zero(t, mac.told.Load())

	// The same reaches the gateway of a Mac that has one.
	mac.there.Store(true)
	names.set("nas.example", "10.1.0.7")
	s.hub.Addresses.LookUp(ctx)
	require.NoError(t, page.ConfirmSite(ctx, "nas.example", []string{"10.1.0.7"}))
	assert.Positive(t, mac.told.Load())
}
