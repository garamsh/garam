package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/garamsh/garam/bot/api/egresssocket"
	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/egress"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
	"github.com/garamsh/garam/garam-desktop/internal/tokenbroker"
)

// gatewayWait bounds how long the app's start waits for the gateway's
// first answer before it goes on.
const gatewayWait = 30 * time.Second

// gatewayRetry is how often a gateway that was not brought in step is
// tried again.
const gatewayRetry = time.Minute

// gatewayRecheck is how often what each bot may use is asked again where
// nothing is due: its organization may have taken it back.
const gatewayRecheck = 10 * time.Minute

// cloudRenew is how often the key of the cloud the bots run on is looked
// at, which is made anew ten minutes before it ends.
const cloudRenew = 4 * time.Minute

// addressLook is how often the names whose addresses wait for the
// owner, or did not answer yet, are looked up again.
const addressLook = time.Minute

// gatewayKeeper has an egress gateway run for the app (egress.Runner),
// or follows the one of garam's Linux.
type gatewayKeeper interface {
	Keep(ctx context.Context, up func(ctx context.Context, again bool))
	TokenBroker() string
	Synced(ok bool) error
	End() error
	Leave() error
}

// laterKeeper is a gatewayKeeper of a gateway that may never run in this
// run of the app.
type laterKeeper interface {
	gatewayKeeper
	// Await returns once the gateway may answer, or ctx ended, which it
	// answers.
	Await(ctx context.Context) error
}

// gatewayStart is the gateway's part of the app's start, once the
// window is up: the egress gateway started as the owner's process (bot
// ADR 0096) with the token broker it asks served beside it
// (ADR-0346), the gateway brought in step, then the gateway's records
// of model usage read, and the addresses of the bots' sites looked up,
// for as long as the app runs. It binds nothing to the page. The app
// asks the owner for no admin rights when it starts.
type gatewayStart struct {
	secrets secret.Service
	// addresses are looked up before the gateway is first brought in step,
	// and then for as long as the app runs (ADR-0449, ADR-0454).
	addresses *app.SiteAddresses
	// gateway runs the egress gateway until the app ends; nil runs none.
	gateway gatewayKeeper
	// broker answers the gateway's requests for app connection tokens
	// once it runs (ADR-0346); nil answers none, and the gateway's asks
	// fail.
	broker *tokenbroker.Broker
	// usage reads the gateway's records of model usage once the start
	// has run, until the app ends.
	usage *app.LLMUsage
	// account holds a word that the person signed in or out since the last
	// try, which changes whose organizations' decisions can be asked for;
	// nil never does.
	account chan struct{}
	// cloud keeps the key of the cloud the bots run on from ending until
	// the app ends; nil keeps none.
	cloud app.CloudKeys
	// done closes when the start has ended.
	done chan struct{}
}

// ServiceStartup runs the start apart from the app's own, since the
// gateway's first answer is waited on; ctx ends it with the app.
func (m *gatewayStart) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	m.done = make(chan struct{})
	go func() {
		defer close(m.done)
		m.addresses.LookUp(ctx)
		looked := make(chan struct{})
		go func() {
			defer close(looked)
			m.addresses.Watch(ctx, time.Tick(addressLook))
		}()
		defer func() { <-looked }()
		first := make(chan struct{})
		kept := make(chan struct{})
		served := make(chan struct{})
		if m.gateway == nil || m.broker == nil {
			close(served)
		}
		if m.gateway != nil {
			wait := time.After(gatewayWait)
			// One that may never run holds nothing else up.
			_, may := m.gateway.(laterKeeper)
			if may {
				wait = time.After(0)
			}
			go func() {
				defer close(kept)
				m.gateway.Keep(ctx, func(ctx context.Context, again bool) {
					if !again {
						if m.broker != nil {
							go func() {
								defer close(served)
								if err := m.broker.Serve(ctx, m.gateway.TokenBroker()); err != nil {
									slog.Error("serve the egress gateway's token broker", "error", err)
								}
							}()
						}
						close(first)
					}
					// A gateway holds its table in memory: one started again, or
					// one that answered after the set-up went on without it, gets
					// the hub's copies.
					m.sync(ctx)
				})
				select {
				case <-first:
				default:
					// It never ran, so the broker was served to nobody.
					if m.broker != nil {
						close(served)
					}
				}
			}()
			select {
			case <-first:
			case <-kept:
			case <-ctx.Done():
			case <-wait:
				// The set-up goes on without the gateway, which Keep goes on
				// trying to start; its first answer brings it in step below.
				if !may {
					slog.Warn("the egress gateway did not answer in time; the set-up goes on without it")
				}
			}
			defer func() { <-kept; <-served }()
		}
		m.sync(ctx)
		retried := make(chan struct{})
		go func() {
			defer close(retried)
			m.retry(ctx, time.Tick(gatewayRetry), time.Tick(gatewayRecheck))
		}()
		defer func() { <-retried }()
		if m.cloud != nil {
			followed := make(chan struct{})
			go func() {
				defer close(followed)
				app.FollowCloud(ctx, m.secrets, m.cloud, time.Tick(cloudRenew))
			}()
			defer func() { <-followed }()
		}
		// A gateway that never ran has no records, and that they are not read
		// is not held against the limits.
		if later, may := m.gateway.(laterKeeper); may && later.Await(ctx) != nil {
			return
		}
		if m.usage != nil {
			m.usage.Run(ctx)
		}
	}()
	return nil
}

// sync brings the gateway in step, and the bots to it.
func (m *gatewayStart) sync(ctx context.Context) {
	err := m.secrets.SyncGateway(ctx)
	if err != nil && ctx.Err() == nil {
		slog.Warn("the egress gateway is not in step yet", "error", err)
	}
	if m.gateway == nil || ctx.Err() != nil {
		return
	}
	if err := m.gateway.Synced(err == nil); err != nil {
		slog.Error("bring the bots to the egress gateway", "error", err)
	}
}

// retry brings the gateway in step again at each tick where another try
// may give a bot what the last did not, at each recheck and after each
// sign-in and sign-out, until ctx ends.
func (m *gatewayStart) retry(ctx context.Context, tick, recheck <-chan time.Time) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-m.account:
		case <-recheck:
		case <-tick:
			if !m.secrets.GatewayBehind() {
				continue
			}
		}
		m.sync(ctx)
	}
}

// ServiceShutdown waits for the start to end, and the gateway with it,
// so that nothing writes to the hub's database once main closes it.
func (m *gatewayStart) ServiceShutdown() error { return m.end(gatewayKeeper.End) }

// HandOver is ServiceShutdown for the app that follows this one, which
// the gateway is left to.
func (m *gatewayStart) HandOver() {
	if err := m.end(gatewayKeeper.Leave); err != nil {
		slog.Error("leave the egress gateway to the app that follows", "error", err)
	}
}

func (m *gatewayStart) end(gateway func(gatewayKeeper) error) error {
	if m.done != nil {
		<-m.done
	}
	if m.gateway == nil {
		return nil
	}
	return gateway(m.gateway)
}

// keepEgress is the keeper of the gateway's generation that args name,
// which goes on while the app is replaced.
func keepEgress(args []string) error {
	flags := flag.NewFlagSet(egress.KeeperCommand, flag.ContinueOnError)
	dir := flags.String("dir", "", "the folder of the gateway's generation")
	if err := flags.Parse(args); err != nil {
		return err
	}
	binary, err := egress.FindBinary()
	if err != nil {
		return err
	}
	keeper, err := egress.NewKeeper(binary, *dir, slog.Default())
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return keeper.Run(ctx)
}

// gatewayRunner has the egress gateway run for the app, in
// egresssocket.DefaultDir(), and is nil where there is no such folder
// or no gateway program: the app then keeps no secret in a gateway.
// unit says that a keeper may run it: the package's launcher, which
// starts the keeper's program, started this app.
func gatewayRunner(unit bool) *egress.Runner {
	dir := egresssocket.DefaultDir()
	if dir == "" {
		slog.Warn("no folder for the egress gateway: neither XDG_STATE_HOME nor HOME names one")
		return nil
	}
	binary, err := egress.FindBinary()
	if err != nil {
		slog.Warn("no egress gateway program beside the app or on PATH", "program", egress.Binary, "error", err)
		return nil
	}
	runner, err := egress.NewRunner(binary, dir, app.Version, unit, slog.Default().With("component", "egress-gateway"))
	if err != nil {
		slog.Error("the egress gateway does not run", "error", err)
		return nil
	}
	return runner
}
