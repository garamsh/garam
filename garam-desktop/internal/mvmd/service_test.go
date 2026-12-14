package mvmd_test

import (
	"context"
	"database/sql"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/mvmd"
	mvmdsqlite "github.com/garamsh/garam/garam-desktop/internal/mvmd/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

// now is the clock of every setup here.
var now = time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)

// readyLine is mvmctl's answer for a host set up.
const readyLine = `{"state":"ready","machineApi":"https://127.0.0.1:7600","zone":"garam.run","caller":"garam",` +
	`"certificate":"/var/lib/mvmctl/callers/garam/tls.crt","key":"/var/lib/mvmctl/callers/garam/tls.key",` +
	`"ca":"/var/lib/mvmctl/callers/garam/ca.crt","gatewayKey":"/var/lib/mvmctl/callers/garam/gateway-key.pem",` +
	`"notAfter":"2027-03-11T07:00:00Z","proxy":"127.0.0.1:7643","proxyCa":"/var/lib/mvmctl/callers/garam/proxy-ca.crt"}`

// runner is pkexec as a script: it answers out and code, or err where
// the program cannot be run, and records each command line.
type runner struct {
	out  string
	code int
	err  error
	runs [][]string
}

func (r *runner) Run(_ context.Context, name string, args ...string) ([]byte, int, error) {
	r.runs = append(r.runs, append([]string{name}, args...))
	if r.err != nil {
		return nil, -1, r.err
	}
	return []byte(r.out), r.code, nil
}

// openDB opens a hub database of its own for t.
func openDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// installedMvmctl is the path of a setup program that is there.
func installedMvmctl(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "mvmctl")
	require.NoError(t, os.WriteFile(path, nil, 0o755))
	return path
}

// newService is a Service over a database of its own running r for the
// login alice, with mvmctl at path.
func newService(t *testing.T, r mvmd.Runner, path string) (*mvmd.Service, *mvmdsqlite.Repository) {
	t.Helper()
	repository := mvmdsqlite.New(openDB(t))
	return mvmd.NewService(repository, r, path, "alice", func() time.Time { return now }), repository
}

func TestFirstRun_SetsUpOnceAndKeepsTheCallerFiles(t *testing.T) {
	path := installedMvmctl(t)
	r := &runner{out: "mvmctl: writing /etc/mvmd/mvm-hostd.env\n" + readyLine + "\n"}
	service, repository := newService(t, r, path)

	host, err := service.FirstRun(t.Context())
	require.NoError(t, err)

	want := mvmd.Host{
		State: mvmd.StateReady, MachineAPI: "https://127.0.0.1:7600",
		Certificate: "/var/lib/mvmctl/callers/garam/tls.crt", Key: "/var/lib/mvmctl/callers/garam/tls.key",
		CA: "/var/lib/mvmctl/callers/garam/ca.crt", GatewayKey: "/var/lib/mvmctl/callers/garam/gateway-key.pem",
		NotAfter: time.Date(2027, 3, 11, 7, 0, 0, 0, time.UTC), At: now,
		Proxy: "127.0.0.1:7643", ProxyCA: "/var/lib/mvmctl/callers/garam/proxy-ca.crt",
	}
	assert.Equal(t, want, host)
	assert.Equal(t, [][]string{{"pkexec", path, "setup", "single-host", "--user", "alice"}}, r.runs)
	kept, err := repository.Get(t.Context())
	require.NoError(t, err)
	assert.Equal(t, want, kept)

	again, err := service.FirstRun(t.Context())
	require.NoError(t, err)
	assert.Equal(t, want, again)
	assert.Len(t, r.runs, 1, "a PC set up is not asked again on a later start")
}

func TestFirstRun_ReadsEachOutcome(t *testing.T) {
	missing := []mvmd.Missing{{Condition: "/dev/kvm (KVM with VT-x or AMD-V)", Missing: "there is no /dev/kvm"}}
	tests := []struct {
		name string
		r    runner
		want mvmd.Host
	}{
		{
			name: "no KVM",
			r:    runner{code: 3, out: `{"state":"no-kvm","missing":[{"condition":"/dev/kvm (KVM with VT-x or AMD-V)","missing":"there is no /dev/kvm"}]}`},
			want: mvmd.Host{State: mvmd.StateNoKVM, Missing: missing, At: now},
		},
		{
			name: "host unfit",
			r:    runner{code: 4, out: `{"state":"host-unfit","missing":[{"condition":"/dev/kvm (KVM with VT-x or AMD-V)","missing":"there is no /dev/kvm"}]}`},
			want: mvmd.Host{State: mvmd.StateHostUnfit, Missing: missing, At: now},
		},
		{
			name: "a step failed",
			r:    runner{code: 1, out: `{"state":"failed","error":"start mvm-hostd.service: exit status 1"}`},
			want: mvmd.Host{State: mvmd.StateFailed, Error: "start mvm-hostd.service: exit status 1", At: now},
		},
		{
			name: "the owner dismissed the prompt",
			r:    runner{code: 126},
			want: mvmd.Host{State: mvmd.StateRefused, At: now},
		},
		{
			name: "pkexec could not authorise",
			r:    runner{code: 127},
			want: mvmd.Host{State: mvmd.StateRefused, At: now},
		},
		{
			name: "no pkexec",
			r:    runner{err: exec.ErrNotFound},
			want: mvmd.Host{State: mvmd.StateNoPkexec, At: now},
		},
		{
			name: "an exit code with another state's answer",
			r:    runner{code: 0, out: `{"state":"no-kvm","missing":[]}`},
			want: mvmd.Host{State: mvmd.StateFailed, Error: "mvmctl setup single-host exited 0 without the answer garam reads", At: now},
		},
		{
			name: "a command line mvmctl cannot parse",
			r:    runner{code: 1, out: ""},
			want: mvmd.Host{State: mvmd.StateFailed, Error: "mvmctl setup single-host exited 1 without the answer garam reads", At: now},
		},
		{
			name: "ready without https",
			r:    runner{code: 0, out: strings.Replace(readyLine, "https://", "http://", 1)},
			want: mvmd.Host{State: mvmd.StateFailed, Error: "mvmctl setup single-host answered ready without the Machine API's URL and garam's caller files", At: now},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service, repository := newService(t, &tt.r, installedMvmctl(t))

			host, err := service.FirstRun(t.Context())
			require.NoError(t, err)
			assert.Equal(t, tt.want, host)
			kept, err := repository.Get(t.Context())
			require.NoError(t, err)
			assert.Equal(t, tt.want, kept)
		})
	}
}

func TestFirstRun_AsksNothingAgainAfterARefusalButEnableDoes(t *testing.T) {
	r := &runner{code: 126}
	service, _ := newService(t, r, installedMvmctl(t))
	_, err := service.FirstRun(t.Context())
	require.NoError(t, err)

	host, err := service.FirstRun(t.Context())
	require.NoError(t, err)
	assert.Equal(t, mvmd.StateRefused, host.State)
	assert.Len(t, r.runs, 1, "a refusal is not asked again on a later start")

	r.code, r.out = 0, readyLine
	host, err = service.Enable(t.Context())
	require.NoError(t, err)
	assert.Equal(t, mvmd.StateReady, host.State)
	assert.Len(t, r.runs, 2, "the owner turning protection on asks again")
}

func TestFirstRun_AsksNothingWithoutMvmdAndKeepsNothing(t *testing.T) {
	r := &runner{out: readyLine}
	path := filepath.Join(t.TempDir(), "mvmctl")
	service, repository := newService(t, r, path)

	host, err := service.FirstRun(t.Context())
	require.NoError(t, err)
	assert.Equal(t, mvmd.StateNotInstalled, host.State)
	host, err = service.Enable(t.Context())
	require.NoError(t, err)
	assert.Equal(t, mvmd.StateNotInstalled, host.State)
	assert.Empty(t, r.runs)
	kept, err := repository.Get(t.Context())
	require.NoError(t, err)
	assert.Equal(t, mvmd.StateUnasked, kept.State)

	require.NoError(t, os.WriteFile(path, nil, 0o755))
	host, err = service.FirstRun(t.Context())
	require.NoError(t, err)
	assert.Equal(t, mvmd.StateReady, host.State, "mvmd installed later is set up at the next start")
}
