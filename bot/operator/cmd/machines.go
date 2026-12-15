package main

import (
	"context"
	"crypto/x509"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/netip"
	"net/url"
	"os"
	"strings"

	"github.com/go-logr/logr"
	"k8s.io/client-go/kubernetes"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/operator/internal/machinehost"
	"github.com/garamsh/garam/bot/pkg/naruworkspace"
	"github.com/garamsh/garam/bot/pkg/naruworkspace/secret"
)

// machineOptions configure the default cluster's way of running a Bot: as one Machine of mvmd's
// Machine API, made with the cluster's own credential, in place of a Pod (garam ADR-0246 decision 4).
// With url empty it is off, and every other option must be too.
type machineOptions struct {
	url, rootFile, tokenFile, callerSecret, proxyAddress string
	rootDiskBytes                                        uint64
	cap                                                  int
	memoryBytes                                          uint64
	cpu                                                  uint
	machineMemoryBytes, machineDiskBytes                 uint64
	egress                                               string
	connectorURL                                         string
}

func (o *machineOptions) register(fs *flag.FlagSet) {
	fs.StringVar(&o.url, "machines-url", "",
		"orch's Machine API base URL, https, without /machines/v1alpha1. Set, each Bot runs as one Machine "+
			"and no Pod is built for it. Empty, a Bot runs as a Pod.")
	fs.StringVar(&o.rootFile, "machines-root-file", "", "PEM file holding the root orch's certificate chains to.")
	fs.StringVar(&o.tokenFile, "machines-registration-token-file", "",
		"File holding the manager's own one-time mvmd caller registration token, read only while no caller "+
			"certificate is held. It is never logged.")
	fs.StringVar(&o.callerSecret, "machines-caller-secret", "",
		"The Secret in the release namespace that holds the manager's mvmd caller key and certificate.")
	fs.StringVar(&o.proxyAddress, "machines-proxy-address", "", "mvm-proxy's host:port.")
	fs.Uint64Var(&o.rootDiskBytes, "machines-root-disk-bytes", 0, "The root disk of every Machine, in bytes.")
	fs.IntVar(&o.cap, "machines-cap", 0, "The most Machines the cluster holds at once.")
	fs.Uint64Var(&o.memoryBytes, "machines-memory-bytes", 0,
		"The memory the hosts give the Machines together, in bytes. Memory is not overcommitted.")
	fs.UintVar(&o.cpu, "machine-cpu", 0, "The CPUs of a Bot's Machine where its plan names none.")
	fs.Uint64Var(&o.machineMemoryBytes, "machine-memory-bytes", 0,
		"The memory of a Bot's Machine, in bytes, where its plan names none.")
	fs.Uint64Var(&o.machineDiskBytes, "machine-disk-bytes", 0,
		"The data disk of a Bot's Machine, in bytes, where its plan names none.")
	fs.StringVar(&o.egress, "machines-egress", "",
		"Comma-separated address prefixes a Machine may send to over TCP. Empty, a Machine sends nothing out.")
	fs.StringVar(&o.connectorURL, "machines-connector-url", "",
		"The connector's bot token server as a Machine reaches it, https, at the address the cluster opens to "+
			"the Machines' hosts; its prefix is one of --machines-egress. Set, each garam-owned Bot's Machine is "+
			"given a token of its own for it, bound to the Bot's marker Secret. Empty, a Machine reaches no connector.")
}

// set reports whether any option is given.
func (o machineOptions) set() bool { return o != machineOptions{} }

// machineHost builds the Host from o, and the provider it runs on, or answers nil where machines are
// off. A partial configuration is refused, so the manager does not start on one.
func machineHost(o machineOptions, image string, kube kubernetes.Interface, namespace string,
) (*machinehost.Host, *naruworkspace.Provider, error) {
	if o.url == "" {
		if o.set() {
			return nil, nil, errors.New("a --machine option is set without --machines-url")
		}
		return nil, nil, nil
	}
	if o.rootFile == "" || o.tokenFile == "" || o.callerSecret == "" || o.proxyAddress == "" || o.rootDiskBytes == 0 {
		return nil, nil, errors.New("with --machines-url, --machines-root-file, --machines-registration-token-file, " +
			"--machines-caller-secret, --machines-proxy-address and --machines-root-disk-bytes are all required")
	}
	if o.cpu == 0 || o.cpu > 1<<16 {
		return nil, nil, errors.New("--machine-cpu is required, a whole number of CPUs")
	}
	if err := checkConnectorURL(o.connectorURL); err != nil {
		return nil, nil, err
	}
	data, err := os.ReadFile(o.rootFile)
	if err != nil {
		return nil, nil, fmt.Errorf("read the root file: %w", err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(data) {
		return nil, nil, fmt.Errorf("%s holds no PEM certificate", o.rootFile)
	}
	egress, err := egressOf(o.egress)
	if err != nil {
		return nil, nil, err
	}
	provider, err := naruworkspace.New(naruworkspace.Config{
		URL: o.url, Roots: roots, TokenFile: o.tokenFile, Store: secret.New(kube, namespace, o.callerSecret),
		ProxyAddress: o.proxyAddress, RootDiskBytes: o.rootDiskBytes,
		Warn: func(message string) { setupLog.Info("The mvmd caller certificate needs attention", "message", message) },
		Log:  slog.New(logr.ToSlogHandler(setupLog)),
	})
	if err != nil {
		return nil, nil, err
	}
	host, err := machinehost.New(provider, machinehost.Config{
		Image: image, Command: []string{"/garam-bot", "run"}, Cap: o.cap, MemoryBytes: o.memoryBytes,
		Size:         machinehost.Size{CPU: uint32(o.cpu), MemoryBytes: o.machineMemoryBytes, DiskBytes: o.machineDiskBytes},
		Egress:       egress,
		ConnectorURL: o.connectorURL,
	})
	if err != nil {
		return nil, nil, err
	}
	return host, provider, nil
}

// checkConnectorURL refuses a Machines' connector URL that is not an https URL of a host alone: a
// Machine reaches the connector across the network, by the name its certificate holds.
func checkConnectorURL(raw string) error {
	if raw == "" {
		return nil
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil ||
		(parsed.Path != "" && parsed.Path != "/") || parsed.RawQuery != "" || parsed.Fragment != "" {
		return fmt.Errorf("--machines-connector-url %q is not an https URL of a host alone", raw)
	}
	return nil
}

// egressOf is the rules a list of prefixes gives: each reaches its prefix over TCP on every port.
func egressOf(list string) ([]v1alpha1.EgressRule, error) {
	var rules []v1alpha1.EgressRule
	for item := range strings.SplitSeq(list, ",") {
		if item = strings.TrimSpace(item); item == "" {
			continue
		}
		prefix, err := netip.ParsePrefix(item)
		if err != nil {
			return nil, fmt.Errorf("--machines-egress: %w", err)
		}
		rules = append(rules, v1alpha1.EgressRule{Prefix: prefix, Protocol: v1alpha1.ProtocolTCP})
	}
	return rules, nil
}

// providerRunnable follows the provider's Machines until the manager stops. The provider is
// established before the manager starts, so that no Bot is placed against a list it has not read.
type providerRunnable struct{ provider *naruworkspace.Provider }

func (p providerRunnable) Start(ctx context.Context) error {
	if err := p.provider.Run(ctx); err != nil && ctx.Err() == nil {
		return err
	}
	return nil
}
