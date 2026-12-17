// Package connector holds the configuration of garam's connectors.
package connector

import (
	"net/url"
	"path/filepath"
	"strings"

	"k8s.io/apimachinery/pkg/util/validation"

	"github.com/garamsh/garam/lib/errorx"
)

// The environment variables the default cluster's connector reads.
const (
	EnvServerURL = "GARAM_CONNECTOR_SERVER_URL"
	EnvCAFile    = "GARAM_CONNECTOR_SERVER_CA_FILE"
	EnvStateDir  = "GARAM_CONNECTOR_STATE_DIR"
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

// checkServer validates the server URL and the state directory.
func checkServer(serverURL, stateDir string) error {
	server, err := url.Parse(serverURL)
	if err != nil || server.Scheme != "https" || server.Host == "" ||
		server.User != nil || strings.HasSuffix(serverURL, "/") ||
		server.RawQuery != "" || server.Fragment != "" {
		return invalid(EnvServerURL +
			" must be an https URL with no trailing slash")
	}
	if !filepath.IsAbs(stateDir) {
		return invalid(EnvStateDir + " must be an absolute path")
	}
	return nil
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
	// LimitsFile holds what the default cluster admits (LoadLimits
	// reads it).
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
	cfg := DefaultConfig{ServerURL: getenv(EnvServerURL),
		CAFile: getenv(EnvCAFile), StateDir: stateDir}
	if err := checkServer(cfg.ServerURL, cfg.StateDir); err != nil {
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
