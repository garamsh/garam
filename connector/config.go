// Package connector holds the configuration of garam's connectors.
package connector

import (
	"net/netip"
	"net/url"
	"path/filepath"
	"strings"

	"k8s.io/apimachinery/pkg/util/validation"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"

	"github.com/garamsh/garam/lib/errorx"
)

// The environment variables the host connector reads.
const (
	EnvServerURL = "GARAM_CONNECTOR_SERVER_URL"
	EnvCAFile    = "GARAM_CONNECTOR_SERVER_CA_FILE"
	EnvStateDir  = "GARAM_CONNECTOR_STATE_DIR"
	EnvListen    = "GARAM_CONNECTOR_LISTEN"
	// EnvOperator names the operator the deployment registered as the
	// default cluster's.
	EnvOperator = "GARAM_CONNECTOR_OPERATOR"
	// EnvOperatorKeyFile is the file holding that operator's key.
	EnvOperatorKeyFile = "GARAM_CONNECTOR_OPERATOR_KEY_FILE"
	// EnvOperatorTokenURL is where the operator exchanges its client
	// assertion; it defaults to the server's /oauth/token.
	EnvOperatorTokenURL = "GARAM_CONNECTOR_OPERATOR_TOKEN_URL"
	// EnvManagerRelease is the release of the connector chart whose
	// manager hosts the default cluster's bots, as
	// <release-namespace>/<release-name>: each organization's namespace
	// is claimed for it (garam ADR-0313).
	EnvManagerRelease = "GARAM_CONNECTOR_MANAGER_RELEASE"

	// envSystemdStateDir is set by systemd's StateDirectory=.
	envSystemdStateDir = "STATE_DIRECTORY"
)

// defaultListen is where bot tokens are served, on loopback alone.
const defaultListen = "127.0.0.1:8445"

// The garam deployment this package is built for: the machine endpoint
// connector.env names, and the server root the package ships for it
// (garam#2235 decision 2). The shipped root is the default CA for that
// endpoint alone; GARAM_CONNECTOR_SERVER_CA_FILE overrides it, and a
// deployment other than this one names its own root or trusts the
// system's.
const (
	defaultServerURL    = "https://machine.garam.sh:8443"
	defaultServerCAFile = "/etc/garam/server-root.crt"
)

// HostConfig is what cmd/host runs under.
type HostConfig struct {
	// ServerURL is garam's cluster-connection base URL: https, with
	// no trailing slash, kept as spelled, port included, because garam
	// compares what is signed for it exactly.
	ServerURL string
	// CAFile holds the roots garam's certificate chains to, a bundle a
	// rotation may fill with more than one certificate (ADR-0199).
	// Empty trusts the system's roots.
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
	cfg.ServerURL, cfg.CAFile, cfg.StateDir, err = checkServer(
		cfg.ServerURL, cfg.CAFile, cfg.StateDir)
	if err != nil {
		return HostConfig{}, err
	}
	return cfg, nil
}

// checkServer validates the server URL, the root file and the state
// directory both modes are configured with, and fills in the default
// root for the default endpoint.
func checkServer(serverURL, caFile, stateDir string) (string, string, string, error) {
	server, err := url.Parse(serverURL)
	if err != nil || server.Scheme != "https" || server.Host == "" ||
		server.User != nil || strings.HasSuffix(serverURL, "/") ||
		server.RawQuery != "" || server.Fragment != "" {
		return "", "", "", invalid(EnvServerURL +
			" must be an https URL with no trailing slash")
	}
	if !filepath.IsAbs(stateDir) {
		return "", "", "", invalid(EnvStateDir + " must be an absolute path")
	}
	// The shipped root is the default CA for the default machine
	// endpoint alone; GARAM_CONNECTOR_SERVER_CA_FILE overrides it, and
	// another deployment trusts the system's roots or names its own.
	if caFile == "" && serverURL == defaultServerURL {
		caFile = defaultServerCAFile
	}
	return serverURL, caFile, stateDir, nil
}

func invalid(message string) error {
	return errorx.New(errorx.KindInvalidArgument, "config: "+message)
}

// DefaultConfig is what the default cluster's connector is configured
// with.
type DefaultConfig struct {
	// ServerURL is garam's machine endpoint.
	ServerURL string
	// CAFile is the root garam's certificate chains to, empty for the
	// system's.
	CAFile string
	// StateDir holds the connector's state.
	StateDir string
	// Operator is the GRN of the operator the deployment registered as
	// the default cluster's.
	Operator string
	// OperatorKeyFile holds the operator's private key, PEM.
	OperatorKeyFile string
	// OperatorTokenURL is the endpoint the operator's client assertion
	// is exchanged at.
	OperatorTokenURL string
	// LimitsFile holds the plans (LoadLimits reads it).
	LimitsFile string
	// ManagerRelease is the release each organization's namespace is
	// claimed for, <release-namespace>/<release-name>.
	ManagerRelease string
}

// LoadDefault reads the default cluster connector's configuration from
// the environment getenv answers.
func LoadDefault(getenv func(string) string) (DefaultConfig, error) {
	stateDir := getenv(EnvStateDir)
	if stateDir == "" {
		stateDir = getenv(envSystemdStateDir)
	}
	var cfg DefaultConfig
	var err error
	cfg.ServerURL, cfg.CAFile, cfg.StateDir, err = checkServer(
		getenv(EnvServerURL), getenv(EnvCAFile), stateDir)
	if err != nil {
		return DefaultConfig{}, err
	}
	cfg.Operator = getenv(EnvOperator)
	if cfg.Operator == "" {
		return DefaultConfig{}, invalid(EnvOperator +
			" must name the default cluster's operator")
	}
	cfg.OperatorKeyFile = getenv(EnvOperatorKeyFile)
	if !filepath.IsAbs(cfg.OperatorKeyFile) {
		return DefaultConfig{}, invalid(EnvOperatorKeyFile +
			" must be an absolute path")
	}
	cfg.OperatorTokenURL = getenv(EnvOperatorTokenURL)
	if cfg.OperatorTokenURL == "" {
		cfg.OperatorTokenURL = cfg.ServerURL + "/oauth/token"
	}
	if token, err := url.Parse(cfg.OperatorTokenURL); err != nil ||
		token.Scheme != "https" || token.Host == "" {
		return DefaultConfig{}, invalid(EnvOperatorTokenURL +
			" must be an https URL")
	}
	cfg.LimitsFile = getenv(EnvLimitsFile)
	if !filepath.IsAbs(cfg.LimitsFile) {
		return DefaultConfig{}, invalid(EnvLimitsFile +
			" must be an absolute path")
	}
	cfg.ManagerRelease = getenv(EnvManagerRelease)
	namespace, name, found := strings.Cut(cfg.ManagerRelease, "/")
	if !found || len(validation.IsDNS1123Label(namespace)) > 0 ||
		len(validation.IsDNS1123Subdomain(name)) > 0 {
		return DefaultConfig{}, invalid(EnvManagerRelease +
			" must name the manager's release as <namespace>/<name>")
	}
	return cfg, nil
}
