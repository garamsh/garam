package daemon

import (
	"context"
	"crypto/ecdsa"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"net/url"
	"slices"
	"sync"
	"time"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/naruworkspace"
)

// MvmdProvider is the name of the mvmd provider a PC's daemon links (PLACE-1).
const MvmdProvider = "mvmd"

// ErrNotLinked is a call of the mvmd provider before the place owner's client has handed it a caller
// certificate, or after the one handed has expired (LINK-3).
var ErrNotLinked = errors.New("the mvmd provider has no caller certificate that has not expired")

// ErrLinkForbidden is a link from a peer that is admitted but is not the place owner (LINK-1).
var ErrLinkForbidden = errors.New("the mvmd provider's link is the place owner's")

// MvmdLinkOptions configure the mvmd provider of a PC.
type MvmdLinkOptions struct {
	// RootDiskBytes is the root disk of every workspace's Machine.
	RootDiskBytes uint64
	// BoundedRead states that the Machine API's file read follows no link (naruworkspace.Config).
	BoundedRead bool
	// Report receives the provider's readiness whenever a link or an expiry changes it (PLACE-1).
	Report func(v1alpha1.Provider)
	Logger *slog.Logger
	// Now is the clock. Nil is time.Now.
	Now func() time.Time
}

// MvmdLink is the mvmd provider of a PC (LINK-1 to LINK-5, ADR 0086): interface 3's naru Machine
// provider over the single host's Machine API, as the caller whose certificate and key the place
// owner's client hands it. It keeps what it is handed in memory alone, registers and renews nothing,
// and serves no call before a link or after the certificate it holds expires.
type MvmdLink struct {
	opts MvmdLinkOptions
	ctx  context.Context

	mu       sync.Mutex
	provider *naruworkspace.Provider
	endpoint mvmdEndpoint
	notAfter time.Time
	bindings map[string][]v1alpha1.SecretBinding
	stop     context.CancelFunc
	done     chan struct{}
	expiry   *time.Timer
}

var _ workspace.Provider = (*MvmdLink)(nil)

// mvmdEndpoint is what names the Machine API and the proxy a link reaches, a change of which makes
// the provider again.
type mvmdEndpoint struct {
	machineAPI, ca, proxy, proxyCA string
}

// NewMvmdLink returns the provider, not linked, whose runs end with ctx.
func NewMvmdLink(ctx context.Context, opts MvmdLinkOptions) (*MvmdLink, error) {
	if opts.RootDiskBytes == 0 || opts.Report == nil || opts.Logger == nil {
		return nil, errors.New("the mvmd provider needs a root disk size, a report and a logger")
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	l := &MvmdLink{opts: opts, ctx: ctx}
	opts.Report(l.readiness())

	return l, nil
}

// Close ends the provider's run.
func (l *MvmdLink) Close() error {
	l.mu.Lock()
	stop, done := l.stop, l.done
	if l.expiry != nil {
		l.expiry.Stop()
	}
	l.mu.Unlock()
	if stop != nil {
		stop()
		<-done
	}

	return nil
}

// Link takes link in place of the one held (LINK-2): the same Machine API and proxy keep the provider
// and change the pair it presents, and another makes the provider again. A link that does not parse,
// names no loopback address, or whose Machine API does not list the caller's Machines with it, is
// refused and changes nothing.
func (l *MvmdLink) Link(ctx context.Context, link v1alpha1.MvmdLink) error {
	cfg, cred, notAfter, err := l.parse(link)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidRequest, err)
	}
	l.mu.Lock()
	err = l.linkLocked(ctx, link, cfg, cred, notAfter)
	ready := l.readinessLocked()
	l.mu.Unlock()
	if err != nil {
		return err
	}
	l.opts.Report(ready)
	l.opts.Logger.Info("linked the mvmd provider", "machine_api", link.MachineAPI, "not_after", notAfter, "bots_bound", len(link.Bindings))

	return nil
}

// linkLocked takes link, parsed as cfg, cred and notAfter. l.mu is held.
func (l *MvmdLink) linkLocked(ctx context.Context, link v1alpha1.MvmdLink, cfg naruworkspace.Config,
	cred naruworkspace.Credential, notAfter time.Time,
) error {
	endpoint := mvmdEndpoint{machineAPI: link.MachineAPI, ca: link.CA, proxy: link.Proxy, proxyCA: link.ProxyCA}
	if l.provider != nil && l.endpoint == endpoint {
		if err := l.provider.SetCredential(cred); err != nil {
			return fmt.Errorf("%w: %v", ErrInvalidRequest, err)
		}
	} else {
		provider, err := naruworkspace.New(cfg)
		if err != nil {
			return fmt.Errorf("%w: %v", ErrInvalidRequest, err)
		}
		if err := provider.SetCredential(cred); err != nil {
			return fmt.Errorf("%w: %v", ErrInvalidRequest, err)
		}
		if err := provider.Establish(ctx); err != nil {
			return fmt.Errorf("%w: the Machine API did not list the caller's Machines: %v", ErrInvalidRequest, err)
		}
		if l.stop != nil {
			l.stop()
			<-l.done
		}
		run, stop := context.WithCancel(l.ctx)
		done := make(chan struct{})
		go func() {
			defer close(done)
			_ = provider.Run(run)
		}()
		l.provider, l.endpoint, l.stop, l.done = provider, endpoint, stop, done
	}
	l.notAfter, l.bindings = notAfter, cloneBindings(link.Bindings)
	if l.expiry != nil {
		l.expiry.Stop()
	}
	l.expiry = time.AfterFunc(notAfter.Sub(l.opts.Now()), func() { l.opts.Report(l.readiness()) })

	return nil
}

// parse reads link as the provider's configuration and the caller's pair. It never quotes the key.
func (l *MvmdLink) parse(link v1alpha1.MvmdLink) (naruworkspace.Config, naruworkspace.Credential, time.Time, error) {
	u, err := url.Parse(link.MachineAPI)
	if err != nil || u.Scheme != "https" || !loopback(u.Hostname()) || u.Path != "" {
		return naruworkspace.Config{}, naruworkspace.Credential{}, time.Time{}, errors.New("machineApi is not an https URL of the host's loopback")
	}
	host, _, err := net.SplitHostPort(link.Proxy)
	if err != nil || !loopback(host) {
		return naruworkspace.Config{}, naruworkspace.Credential{}, time.Time{}, errors.New("proxy is not a host:port of the host's loopback")
	}
	roots, proxyRoots := x509.NewCertPool(), x509.NewCertPool()
	if !roots.AppendCertsFromPEM([]byte(link.CA)) || !proxyRoots.AppendCertsFromPEM([]byte(link.ProxyCA)) {
		return naruworkspace.Config{}, naruworkspace.Credential{}, time.Time{}, errors.New("ca and proxyCa each hold a PEM certificate")
	}
	pair, err := tls.X509KeyPair([]byte(link.Certificate), []byte(link.Key))
	if err != nil {
		return naruworkspace.Config{}, naruworkspace.Credential{}, time.Time{}, errors.New("certificate and key are not a PEM pair")
	}
	key, ok := pair.PrivateKey.(*ecdsa.PrivateKey)
	if !ok {
		return naruworkspace.Config{}, naruworkspace.Credential{}, time.Time{}, errors.New("the key is not an ECDSA key")
	}
	for bot, bindings := range link.Bindings {
		for _, b := range bindings {
			if bot == "" || b.Placeholder == "" || b.Secret == "" || len(b.Hosts) == 0 {
				return naruworkspace.Config{}, naruworkspace.Credential{}, time.Time{}, errors.New("a binding names a Bot, a placeholder, a secret and its hosts")
			}
		}
	}
	cfg := naruworkspace.Config{
		URL: link.MachineAPI, Roots: roots, External: true, ProxyAddress: link.Proxy, ProxyRoots: proxyRoots,
		RootDiskBytes: l.opts.RootDiskBytes, BoundedRead: l.opts.BoundedRead, Now: l.opts.Now,
		Warn: func(message string) { l.opts.Logger.Warn(message) },
		Log:  l.opts.Logger.With("component", "mvmd-workspace"),
	}

	return cfg, naruworkspace.Credential{Key: key, Certificate: pair.Leaf.Raw}, pair.Leaf.NotAfter, nil
}

// loopback reports whether host is an address of the host's loopback: a PC's single host serves its
// Machine API and its proxy there alone, so no link sends the caller's pair off the host.
func loopback(host string) bool {
	addr, err := netip.ParseAddr(host)
	return err == nil && addr.IsLoopback()
}

// readiness is the provider as PLACE-1 lists it.
func (l *MvmdLink) readiness() v1alpha1.Provider {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.readinessLocked()
}

func (l *MvmdLink) readinessLocked() v1alpha1.Provider {
	switch {
	case l.provider == nil:
		return v1alpha1.Provider{Name: MvmdProvider, Message: "waiting for the desktop app to hand over mvmd's caller certificate"}
	case !l.opts.Now().Before(l.notAfter):
		return v1alpha1.Provider{Name: MvmdProvider, Message: "mvmd's caller certificate expired at " +
			l.notAfter.UTC().Format(time.RFC3339) + "; the desktop app hands over a renewed one"}
	}

	return v1alpha1.Provider{Name: MvmdProvider, Ready: true}
}

// Readiness is the provider as PLACE-1 lists it, which the daemon reports in place of asking it
// for its workspaces.
func (l *MvmdLink) Readiness() v1alpha1.Provider { return l.readiness() }

// current is the provider while it holds a certificate that has not expired.
func (l *MvmdLink) current() (*naruworkspace.Provider, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.provider == nil || !l.opts.Now().Before(l.notAfter) {
		return nil, ErrNotLinked
	}

	return l.provider, nil
}

// secretBinder is a provider whose workspaces bind secrets a client handed the place (LINK-4).
type secretBinder interface {
	BindingsOf(bot string, hosts []string) ([]string, []workspace.SecretBinding)
}

var _ secretBinder = (*MvmdLink)(nil)

// BindingsOf is what the Bot bot's workspace is made with (LINK-4): hosts, the gateway hosts its
// bindings add to those given, none repeated, and the bindings.
func (l *MvmdLink) BindingsOf(bot string, hosts []string) ([]string, []workspace.SecretBinding) {
	l.mu.Lock()
	defer l.mu.Unlock()
	var bound []workspace.SecretBinding
	hosts = slices.Clone(hosts)
	for _, b := range l.bindings[bot] {
		bound = append(bound, workspace.SecretBinding{Placeholder: b.Placeholder, Secret: b.Secret})
		for _, h := range b.Hosts {
			if !slices.Contains(hosts, h) {
				hosts = append(hosts, h)
			}
		}
	}

	return hosts, bound
}

func cloneBindings(in map[string][]v1alpha1.SecretBinding) map[string][]v1alpha1.SecretBinding {
	out := make(map[string][]v1alpha1.SecretBinding, len(in))
	for bot, bindings := range in {
		for _, b := range bindings {
			b.Hosts = slices.Clone(b.Hosts)
			out[bot] = append(out[bot], b)
		}
	}

	return out
}

// Capabilities are the naru provider's, which hold before a link.
func (l *MvmdLink) Capabilities(context.Context) (workspace.Capabilities, error) {
	return naruworkspace.CapabilitiesOf(l.opts.BoundedRead), nil
}

func (l *MvmdLink) Create(ctx context.Context, name workspace.Name, spec workspace.Spec) (workspace.Workspace, bool, error) {
	p, err := l.current()
	if err != nil {
		return workspace.Workspace{}, false, err
	}
	return p.Create(ctx, name, spec)
}

func (l *MvmdLink) Get(ctx context.Context, name workspace.Name) (workspace.Workspace, error) {
	p, err := l.current()
	if err != nil {
		return workspace.Workspace{}, err
	}
	return p.Get(ctx, name)
}

func (l *MvmdLink) List(ctx context.Context) ([]workspace.Workspace, error) {
	p, err := l.current()
	if err != nil {
		return nil, err
	}
	return p.List(ctx)
}

func (l *MvmdLink) Start(ctx context.Context, name workspace.Name) (workspace.Workspace, error) {
	p, err := l.current()
	if err != nil {
		return workspace.Workspace{}, err
	}
	return p.Start(ctx, name)
}

func (l *MvmdLink) Stop(ctx context.Context, name workspace.Name, grace time.Duration) (workspace.Workspace, error) {
	p, err := l.current()
	if err != nil {
		return workspace.Workspace{}, err
	}
	return p.Stop(ctx, name, grace)
}

func (l *MvmdLink) Delete(ctx context.Context, name workspace.Name) error {
	p, err := l.current()
	if err != nil {
		return err
	}
	return p.Delete(ctx, name)
}

func (l *MvmdLink) Exec(ctx context.Context, name workspace.Name, req workspace.ExecRequest) (workspace.ExecResult, error) {
	p, err := l.current()
	if err != nil {
		return workspace.ExecResult{}, err
	}
	return p.Exec(ctx, name, req)
}

func (l *MvmdLink) ReadFile(ctx context.Context, name workspace.Name, path string) ([]byte, error) {
	p, err := l.current()
	if err != nil {
		return nil, err
	}
	return p.ReadFile(ctx, name, path)
}

func (l *MvmdLink) ReadFileBounded(ctx context.Context, name workspace.Name, path string, limit int64) ([]byte, error) {
	p, err := l.current()
	if err != nil {
		return nil, err
	}
	return p.ReadFileBounded(ctx, name, path, limit)
}

func (l *MvmdLink) WriteFile(ctx context.Context, name workspace.Name, path string, content []byte) error {
	p, err := l.current()
	if err != nil {
		return err
	}
	return p.WriteFile(ctx, name, path, content)
}

func (l *MvmdLink) Dial(ctx context.Context, name workspace.Name, port uint16) (net.Conn, error) {
	p, err := l.current()
	if err != nil {
		return nil, err
	}
	return p.Dial(ctx, name, port)
}

func (l *MvmdLink) Snapshot(ctx context.Context, name, of workspace.Name) (workspace.Snapshot, bool, error) {
	p, err := l.current()
	if err != nil {
		return workspace.Snapshot{}, false, err
	}
	return p.Snapshot(ctx, name, of)
}

func (l *MvmdLink) GetSnapshot(ctx context.Context, name workspace.Name) (workspace.Snapshot, error) {
	p, err := l.current()
	if err != nil {
		return workspace.Snapshot{}, err
	}
	return p.GetSnapshot(ctx, name)
}

func (l *MvmdLink) DeleteSnapshot(ctx context.Context, name workspace.Name) error {
	p, err := l.current()
	if err != nil {
		return err
	}
	return p.DeleteSnapshot(ctx, name)
}
