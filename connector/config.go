// Package connector holds the configuration of garam's connectors.
package connector

import (
	"net/netip"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/garamsh/garam-bot/api/daemon/v1alpha1"

	"github.com/garamsh/garam/lib/errorx"
)

// The environment variables the host connector reads.
const (
	EnvServerURL = "GARAM_CONNECTOR_SERVER_URL"
	EnvCAFile    = "GARAM_CONNECTOR_SERVER_CA_FILE"
	EnvStateDir  = "GARAM_CONNECTOR_STATE_DIR"
	EnvListen    = "GARAM_CONNECTOR_LISTEN"
	// envSystemdStateDir is set by systemd's StateDirectory=.
	envSystemdStateDir = "STATE_DIRECTORY"
)

// defaultListen is where bot tokens are served, on loopback alone.
const defaultListen = "127.0.0.1:8445"

// HostConfig is what cmd/host runs under.
type HostConfig struct {
	// ServerURL is garam's cluster-connection base URL: https, with
	// no trailing slash, kept as spelled, port included, because garam
	// compares what is signed for it exactly.
	ServerURL string
	// CAFile holds the one root garam's certificate chains to. Empty
	// trusts the system's roots.
	CAFile string
	// StateDir holds the connector's key and record.
	StateDir string
	// DaemonSocket is garam-bot daemon's local API (interface 12 T-2).
	DaemonSocket string
	// Listen is the loopback address bot tokens are served on, which
	// the daemon's `garam` binding names.
	Listen netip.AddrPort
}

// LoadHost reads the host connector's configuration from the
// environment getenv answers.
func LoadHost(getenv func(string) string) (HostConfig, error) {
	cfg := HostConfig{
		ServerURL:    getenv(EnvServerURL),
		CAFile:       getenv(EnvCAFile),
		StateDir:     getenv(EnvStateDir),
		DaemonSocket: getenv(v1alpha1.SocketEnv),
	}
	if cfg.DaemonSocket == "" {
		cfg.DaemonSocket = v1alpha1.DefaultSocket
	}
	if cfg.StateDir == "" {
		cfg.StateDir = getenv(envSystemdStateDir)
	}
	listen := getenv(EnvListen)
	if listen == "" {
		listen = defaultListen
	}
	address, err := netip.ParseAddrPort(listen)
	if err != nil || !address.Addr().IsLoopback() || address.Port() == 0 {
		return HostConfig{}, invalid(EnvListen +
			" must be a loopback IP address and a port")
	}
	cfg.Listen = address
	server, err := url.Parse(cfg.ServerURL)
	if err != nil || server.Scheme != "https" || server.Host == "" ||
		server.User != nil || strings.HasSuffix(cfg.ServerURL, "/") ||
		server.RawQuery != "" || server.Fragment != "" {
		return HostConfig{}, invalid(EnvServerURL +
			" must be an https URL with no trailing slash")
	}
	if !filepath.IsAbs(cfg.StateDir) {
		return HostConfig{}, invalid(EnvStateDir + " must be an absolute path")
	}
	return cfg, nil
}

func invalid(message string) error {
	return errorx.New(errorx.KindInvalidArgument, "config: "+message)
}
