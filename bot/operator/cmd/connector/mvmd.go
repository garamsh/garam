package main

import (
	"context"
	"crypto/x509"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"sync/atomic"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"

	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess"
	"github.com/garamsh/garam/bot/pkg/naruworkspace"
	"github.com/garamsh/garam/bot/pkg/naruworkspace/secret"
)

// mvmdOptions configure interface 3's mvmd Machine provider, which the connector runs where a mvmd
// fleet is reached (garam-bot#1209). With url empty it is off, and every other option must be too.
type mvmdOptions struct {
	url           string
	rootFile      string
	tokenFile     string
	callerSecret  string
	proxyAddress  string
	proxyRootFile string
	rootDiskBytes uint64
	boundedRead   bool
	deployment    string
}

func (o *mvmdOptions) register(fs *flag.FlagSet) {
	fs.StringVar(&o.url, "mvmd-url", "",
		"orch's Machine API base URL, https, without /machines/v1alpha1. Empty, the mvmd Machine provider is off.")
	fs.StringVar(&o.rootFile, "mvmd-root-file", "",
		"PEM file holding the root orch's certificate chains to. Nothing else is trusted for it.")
	fs.StringVar(&o.tokenFile, "mvmd-registration-token-file", "",
		"File holding mvmd's one-time caller registration token, read only while no caller certificate is held. "+
			"It is never logged.")
	fs.StringVar(&o.callerSecret, "mvmd-caller-secret", "",
		"The Secret in the release namespace that holds the mvmd caller's key and certificate. The chart creates it empty.")
	fs.StringVar(&o.proxyAddress, "mvmd-proxy-address", "",
		"mvm-proxy's host:port, which a workspace's port is dialled through.")
	fs.StringVar(&o.proxyRootFile, "mvmd-proxy-root-file", "",
		"PEM file holding the root mvm-proxy's certificate chains to. Empty, the system's roots.")
	fs.Uint64Var(&o.rootDiskBytes, "mvmd-root-disk-bytes", 0, "The root disk of every workspace's Machine, in bytes.")
	fs.BoolVar(&o.boundedRead, "mvmd-bounded-read", false,
		"States that the Machine API's file read (the naru provider's) follows no symbolic link, "+
			"so the provider reports BoundedRead (interface 3 READ-1). "+
			"Off, a Bot's memory is not served over this provider. Set it only on a fleet running garamsh/mvmd#1020.")
	fs.StringVar(&o.deployment, "connector-deployment", "",
		"The connector's Deployment in the release namespace, which a Warning Event the provider raises names.")
}

// set reports whether any option is given.
func (o mvmdOptions) set() bool {
	return o != mvmdOptions{}
}

// mvmdProvider builds the mvmd Machine provider from o, or answers nil where it is off. A partial
// configuration is refused, so the connector does not start on one.
func mvmdProvider(
	o mvmdOptions, kube kubernetes.Interface, namespace string, log *slog.Logger,
) (*naruworkspace.Provider, error) {
	if o.url == "" {
		if o.set() {
			return nil, errors.New("a --mvmd-* option is set without --mvmd-url")
		}
		return nil, nil
	}
	if o.rootFile == "" || o.tokenFile == "" || o.callerSecret == "" || o.proxyAddress == "" || o.rootDiskBytes == 0 ||
		o.deployment == "" {
		return nil, errors.New("with --mvmd-url, --mvmd-root-file, --mvmd-registration-token-file, --mvmd-caller-secret, " +
			"--mvmd-proxy-address, --mvmd-root-disk-bytes and --connector-deployment are all required")
	}
	roots, err := readRoots(o.rootFile)
	if err != nil {
		return nil, err
	}
	var proxyRoots *x509.CertPool
	if o.proxyRootFile != "" {
		if proxyRoots, err = readRoots(o.proxyRootFile); err != nil {
			return nil, err
		}
	}
	events := deploymentEvents{kube: kube, namespace: namespace, deployment: o.deployment, log: log}
	provider, err := naruworkspace.New(naruworkspace.Config{
		URL:           o.url,
		Roots:         roots,
		TokenFile:     o.tokenFile,
		Store:         secret.New(kube, namespace, o.callerSecret),
		ProxyAddress:  o.proxyAddress,
		ProxyRoots:    proxyRoots,
		RootDiskBytes: o.rootDiskBytes,
		BoundedRead:   o.boundedRead,
		Warn:          events.warn,
		Log:           log.With("component", "mvmd-workspace"),
	})
	if err != nil {
		return nil, err
	}
	return provider, nil
}

// The waits between the connector's tries to establish the mvmd Machine provider: the first, doubling to
// the last, which REN-1's 60 seconds bound as the Retry-After an unreached workspace carries.
const (
	reachFirst = time.Second
	reachLast  = time.Minute
)

// unreachedReason is what a workspace of the mvmd place is answered while the connector has not reached
// mvmd. It is the answer's own words: orch's address and failure are the log's.
const unreachedReason = "the connector has not reached the mvmd fleet yet"

// reachedProvider is the mvmd Machine provider as the connector serves it. The connector starts whether
// or not orch answers, and the Pod provider serves beside it: orch out of reach is the one provider's
// passing failure, not the connector's (#2981). Until establish succeeds, Create and Get answer
// workspaceaccess.UnreachedError, which interface 7 answers as an unknown workspace naming why, and Run
// tries establish again on a wait that doubles. Once it succeeds every call is the provider's, and Run
// follows it. A configuration mvmdProvider refuses, a malformed URL or a missing root file, still stops
// the connector at its start.
type reachedProvider struct {
	workspace.Provider
	establish   func(context.Context) error
	follow      func(context.Context) error
	first, last time.Duration
	log         *slog.Logger

	reached atomic.Bool
	// wait is how long until the next try, which an unreached answer carries as Retry-After.
	wait atomic.Int64
}

// reaching serves provider as the mvmd place, establishing it on Run.
func reaching(provider *naruworkspace.Provider, first, last time.Duration, log *slog.Logger) *reachedProvider {
	r := &reachedProvider{
		Provider: provider, establish: provider.Establish, follow: provider.Run, first: first, last: last, log: log,
	}
	r.wait.Store(int64(first))
	return r
}

// Run establishes the provider, trying again while it fails, then follows it until ctx ends.
func (r *reachedProvider) Run(ctx context.Context) error {
	wait := r.first
	for {
		r.wait.Store(int64(wait))
		err := r.establish(ctx)
		if err == nil {
			break
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		r.log.Warn("the mvmd Machine provider cannot reach orch; its workspaces are answered unknown until it does",
			"error", err, "retryIn", wait)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
		wait = min(2*wait, r.last)
	}
	r.reached.Store(true)
	r.log.Info("the mvmd Machine provider is established")
	return r.follow(ctx)
}

// unreached is the answer of a call while the provider is not established, and nil once it is.
func (r *reachedProvider) unreached() error {
	if r.reached.Load() {
		return nil
	}
	return workspaceaccess.UnreachedError{Reason: unreachedReason, Wait: time.Duration(r.wait.Load())}
}

// Create is the provider's, or UnreachedError while it is not established.
func (r *reachedProvider) Create(
	ctx context.Context, name workspace.Name, spec workspace.Spec,
) (workspace.Workspace, bool, error) {
	if err := r.unreached(); err != nil {
		return workspace.Workspace{}, false, err
	}
	return r.Provider.Create(ctx, name, spec)
}

// Get is the provider's, or UnreachedError while it is not established: the provider's record is empty
// until then, and would answer every workspace not found.
func (r *reachedProvider) Get(ctx context.Context, name workspace.Name) (workspace.Workspace, error) {
	if err := r.unreached(); err != nil {
		return workspace.Workspace{}, err
	}
	return r.Provider.Get(ctx, name)
}

// readRoots reads a PEM file of root certificates.
func readRoots(path string) (*x509.CertPool, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read the root file: %w", err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(data) {
		return nil, fmt.Errorf("%s holds no PEM certificate", path)
	}
	return roots, nil
}

// mvmdWarningReason is the reason of the Warning Event the mvmd Machine provider raises.
const mvmdWarningReason = "MvmdCallerCertificate"

// deploymentEvents raises the provider's warnings as Warning Events on the connector's Deployment,
// where the cluster's operator sees them.
type deploymentEvents struct {
	kube       kubernetes.Interface
	namespace  string
	deployment string
	log        *slog.Logger
}

func (d deploymentEvents) warn(message string) {
	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	defer cancel()
	now := metav1.NewTime(time.Now())
	_, err := d.kube.CoreV1().Events(d.namespace).Create(ctx, &corev1.Event{
		GenerateName: d.deployment + ".",
		Namespace:    d.namespace,
		InvolvedObject: corev1.ObjectReference{
			APIVersion: "apps/v1", Kind: "Deployment", Namespace: d.namespace, Name: d.deployment,
		},
		Reason:         mvmdWarningReason,
		Message:        message,
		Type:           corev1.EventTypeWarning,
		Source:         corev1.EventSource{Component: "garam-connector"},
		FirstTimestamp: now,
		LastTimestamp:  now,
		Count:          1,
	}, metav1.CreateOptions{})
	if err != nil {
		d.log.Error("raise the mvmd Machine provider's warning as an Event", "error", err)
	}
}
