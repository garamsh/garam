package bottoken_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// suite is interface 6's server conformance suite.
const suite = "github.com/garamsh/garam/bot/api/bot-token/v1alpha1/" +
	"conformance/server"

// envFixture, where set, makes this test binary the suite's fixture
// command: it forwards its arguments to the test that runs the suite.
const envFixture = "BOTTOKEN_FIXTURE_URL"

func TestMain(m *testing.M) {
	control := os.Getenv(envFixture)
	if control == "" {
		os.Exit(m.Run())
	}
	response, err := http.PostForm(control, url.Values{"arg": os.Args[1:]})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if _, err := io.Copy(os.Stdout, response.Body); err != nil ||
		response.StatusCode != http.StatusOK {
		os.Exit(1)
	}
	os.Exit(0)
}

// The suite runs against the real server, with the daemon and garam
// stood in for.
func TestConformance(t *testing.T) {
	s := newServer(t)
	// "Before start" is told apart by the second.
	started := time.Now()
	fixture := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			require := assert.New(t)
			require.NoError(r.ParseForm())
			printed, err := s.fixture(r.PostForm["arg"], started)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			require.NoError(json.NewEncoder(w).Encode(printed))
		}))
	t.Cleanup(fixture.Close)
	trust := filepath.Join(t.TempDir(), "ca.pem")
	require.NoError(t, os.WriteFile(trust, []byte(s.trust), 0o600))

	run := exec.CommandContext(t.Context(), "go", "test", "-count=1", "-v",
		"-tags=conformance", suite)
	run.Env = append(os.Environ(),
		"CONFORMANCE_BASE_URL="+s.url,
		"CONFORMANCE_TRUST_FILE="+trust,
		"CONFORMANCE_FIXTURE="+os.Args[0],
		envFixture+"="+fixture.URL)
	out, err := run.CombinedOutput()

	require.NoError(t, err, string(out))
	t.Log(string(out))
	assert.Contains(t, string(out), "--- PASS: TestServer")
	assert.NotContains(t, string(out), "--- SKIP", "every case runs")
}

// fixture answers one of the suite's fixture subcommands.
func (s *server) fixture(args []string, started time.Time) (any, error) {
	if len(args) < 2 {
		return nil, fmt.Errorf("unknown fixture command %v", args)
	}
	switch args[0] {
	case "bot": // <ns> <name> --owner <owner>
		s.place.bot(args[1], args[2], args[4])
		return map[string]string{"namespace": args[1], "name": args[2],
			"owner": args[4]}, nil
	case "host": // <host> <ns> [--bot n]...
		var names []string
		for i := 4; i < len(args); i += 2 {
			names = append(names, args[i])
		}
		s.place.host(args[1], args[2], names...)
		return map[string]any{"host": args[1], "namespace": args[2],
			"bots": names}, nil
	case "binding":
		s.garam.mu.Lock()
		defer s.garam.mu.Unlock()
		return map[string]string{"jkt": s.garam.bound[args[1]]}, nil
	case "credential":
		return s.fixtureCredential(args[1:], started)
	}
	return nil, fmt.Errorf("unknown fixture command %v", args)
}

// fixtureCredential answers `<ns> <name>` or `--host <host>`, each
// with its options.
func (s *server) fixtureCredential(args []string,
	started time.Time) (any, error) {
	var instance string
	if args[0] == "--host" {
		instance = args[1]
	} else {
		instance = s.place.single(args[0], args[1])
	}
	var as issued
	for i := 2; i < len(args); i++ {
		value := ""
		if i+1 < len(args) && !strings.HasPrefix(args[i+1], "--") {
			value = args[i+1]
		}
		switch args[i] {
		case "--audience":
			as.audiences = []string{value}
		case "--also-audience":
			as.audiences = []string{"garam-connector", value}
		case "--expired":
			as.issuedAt = time.Now().Add(-2 * time.Hour)
		case "--before-start":
			as.issuedAt = started.Add(-time.Minute)
		case "--lifetime":
			lifetime, err := time.ParseDuration(value)
			if err != nil {
				return nil, err
			}
			as.lifetime = lifetime
		}
		if value != "" {
			i++
		}
	}
	credential, err := s.place.credential(instance, as)
	return map[string]string{"credential": credential}, err
}
