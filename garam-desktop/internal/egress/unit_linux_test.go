package egress_test

import (
	"context"
	"crypto/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/egress"
)

// requireUnits skips a test where the person's service manager starts no unit, unless
// GARAM_DESKTOP_REQUIRE_UNITS says it must, as CI does.
func requireUnits(t *testing.T) {
	t.Helper()
	out, err := exec.Command("systemd-run", "--user", "--wait", "--collect", "--quiet", "--", "true").CombinedOutput()
	if err == nil {
		return
	}
	if os.Getenv("GARAM_DESKTOP_REQUIRE_UNITS") != "" {
		t.Fatalf("GARAM_DESKTOP_REQUIRE_UNITS is set but no unit starts: %v: %s", err, out)
	}
	t.Skipf("no unit starts here: %v: %s", err, out)
}

// gatewayProperties are what the package's gateway unit sets of its process.
func gatewayProperties(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "packaging", "garam-egress@.service"))
	require.NoError(t, err)
	_, service, ok := strings.Cut(string(raw), "\n[Service]\n")
	require.True(t, ok)
	var properties []string
	for line := range strings.Lines(service) {
		line = strings.TrimSpace(line)
		name, _, is := strings.Cut(line, "=")
		if is && !strings.HasPrefix(name, "#") && name != "ExecStart" {
			properties = append(properties, "--property="+line)
		}
	}
	return properties
}

// The gateway starts and takes its table in a unit held as the package's is.
func TestUnit_TheGatewayRunsUnderItsUnitsHardening(t *testing.T) {
	requireUnits(t)
	p := newPC(t, soon)
	self, err := os.Executable()
	require.NoError(t, err)
	program, err := os.Open(p.programs[0])
	require.NoError(t, err)
	defer func() { _ = program.Close() }()
	generation, err := egress.GenerationOf(program)
	require.NoError(t, err)
	dir := filepath.Join(p.home, generation)
	unit := "garam-test-egress-" + strings.ToLower(rand.Text()[:8]) + ".service"
	properties := gatewayProperties(t)
	assert.Contains(t, properties, "--property=SystemCallFilter=~io_uring_setup:EPERM io_uring_enter:EPERM io_uring_register:EPERM")

	a := p.app(0, func(ctx context.Context, verb string) error {
		if verb == "stop" {
			return exec.CommandContext(ctx, "systemctl", "--user", "stop", "--", unit).Run() //nolint:gosec // the test's own unit
		}
		if exec.CommandContext(ctx, "systemctl", "--user", "is-active", "--quiet", "--", unit).Run() == nil { //nolint:gosec // the test's own unit
			return nil
		}
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
		args := append([]string{"--user", "--collect", "--quiet", "--unit=" + unit,
			"--setenv=" + egress.KeeperProgramEnv + "=" + p.programs[0], "--setenv=" + egress.KeeperDirEnv + "=" + dir}, properties...)
		return exec.CommandContext(ctx, "systemd-run", append(args, "--", self)...).Run() //nolint:gosec // the test's own
	})
	t.Cleanup(func() { _ = exec.Command("systemctl", "--user", "stop", "--", unit).Run() }) //nolint:gosec // the test's own unit

	a.up()
	a.serves(modelKey("ann"))
	// The unit's own gateway served: it runs on, and no other was started beside it.
	assert.NoError(t, exec.Command("systemctl", "--user", "is-active", "--quiet", "--", unit).Run(), "the unit is not active") //nolint:gosec // the test's own unit
}
