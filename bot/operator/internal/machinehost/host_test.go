package machinehost_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/types"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/operator/internal/machinehost"
	"github.com/garamsh/garam/bot/pkg/diskusage"
	"github.com/garamsh/garam/bot/pkg/naruworkspace"
)

const gib = 1 << 30

// provider is the workspace provider in memory: Machines that run at once, and a process each.
type provider struct {
	mu           sync.Mutex
	capabilities v1alpha1.Capabilities
	machines     map[v1alpha1.Name]v1alpha1.Spec
	files        map[v1alpha1.Name][]byte
	// written is every file written off the Bot file, by Machine and path, and commands each Machine's
	// last process command.
	written  map[string][]byte
	commands map[v1alpha1.Name][]string
	// statuses is the runtime's status file of each Machine.
	statuses  map[v1alpha1.Name][]byte
	sessions  map[string]naruworkspace.Process
	status    map[v1alpha1.Name]v1alpha1.Status
	full      map[v1alpha1.Name]bool
	measured  [][]string
	created   []v1alpha1.Name
	deleted   []v1alpha1.Name
	stopped   []v1alpha1.Name
	createErr error
	execErr   error
	// replaces is a provider that replaces a workload under a spec whose data volume is the same
	// (interface 3 LIFE-7); without it, as a naru Machine, a name under another spec is a conflict.
	replaces bool
	// lingers makes the Create after a Delete answer ErrDeleting once, as the backend lets go of the
	// deleted Machine (LIFE-4).
	lingers  bool
	deleting map[v1alpha1.Name]bool
	// data is what the Bot keeps on each Machine's data volume, which a snapshot carries into the
	// Machine made from it (SNAP-1, SNAP-2).
	data      map[v1alpha1.Name]string
	snapshots map[v1alpha1.Name]snapshot
	// snapshotPhase is the phase a snapshot is taken into, ready where empty, and snapshotErr what a
	// Snapshot answers.
	snapshotPhase v1alpha1.SnapshotPhase
	snapshotErr   error
	// strictRestore makes a Create name a snapshot the provider has even for the Machine it holds
	// under the same spec.
	strictRestore    bool
	started          []v1alpha1.Name
	snapshotsDeleted []v1alpha1.Name
}

// botMemory is what a Bot keeps on its Machine's data volume.
const botMemory = "the bot's memory"

// snapshot is a snapshot the provider holds, with the data it took.
type snapshot struct {
	taken v1alpha1.Snapshot
	data  string
}

func newProvider() *provider {
	return &provider{
		capabilities: v1alpha1.Capabilities{Egress: true, Snapshot: true},
		machines:     map[v1alpha1.Name]v1alpha1.Spec{},
		files:        map[v1alpha1.Name][]byte{},
		written:      map[string][]byte{},
		commands:     map[v1alpha1.Name][]string{},
		statuses:     map[v1alpha1.Name][]byte{},
		sessions:     map[string]naruworkspace.Process{},
		status:       map[v1alpha1.Name]v1alpha1.Status{},
		full:         map[v1alpha1.Name]bool{},
		data:         map[v1alpha1.Name]string{},
		snapshots:    map[v1alpha1.Name]snapshot{},
	}
}

func (p *provider) Capabilities(context.Context) (v1alpha1.Capabilities, error) {
	return p.capabilities, nil
}

func (p *provider) Create(_ context.Context, name v1alpha1.Name, spec v1alpha1.Spec) (v1alpha1.Workspace, bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.createErr != nil {
		return v1alpha1.Workspace{}, false, p.createErr
	}
	if p.deleting[name] {
		delete(p.deleting, name)
		return v1alpha1.Workspace{}, false, fmt.Errorf("%w: %s", v1alpha1.ErrDeleting, name)
	}
	held, had := p.machines[name]
	from, kept := p.snapshots[spec.FromSnapshot]
	switch {
	case spec.FromSnapshot != "" && !kept && (!had || p.strictRestore):
		return v1alpha1.Workspace{}, false, fmt.Errorf("%w: %s", v1alpha1.ErrSnapshotNotFound, spec.FromSnapshot)
	case had && v1alpha1.SameSpec(held, spec):
	case had && (!p.replaces || !v1alpha1.SameData(held, spec) &&
		(!p.capabilities.GrowDisk || !v1alpha1.GrowsData(held, spec))):
		return v1alpha1.Workspace{}, false, fmt.Errorf("%w: %s holds another spec", v1alpha1.ErrConflict, name)
	case had:
		p.machines[name] = spec
	case spec.FromSnapshot != "" && spec.Resources.DiskBytes != from.taken.DiskBytes:
		return v1alpha1.Workspace{}, false, fmt.Errorf("%w: the disk is not the snapshot's", v1alpha1.ErrInvalid)
	default:
		p.machines[name] = spec
		p.status[name] = v1alpha1.Status{Phase: v1alpha1.PhaseRunning}
		p.data[name] = from.data
		p.created = append(p.created, name)
	}
	return v1alpha1.Workspace{Name: name, Spec: p.machines[name], Status: p.status[name]}, !had, nil
}

func (p *provider) Start(_ context.Context, name v1alpha1.Name) (v1alpha1.Workspace, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.status[name] = v1alpha1.Status{Phase: v1alpha1.PhaseRunning}
	p.started = append(p.started, name)
	return v1alpha1.Workspace{Name: name, Spec: p.machines[name], Status: p.status[name]}, nil
}

func (p *provider) Snapshot(_ context.Context, name, of v1alpha1.Name) (v1alpha1.Snapshot, bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.snapshotErr != nil {
		return v1alpha1.Snapshot{}, false, p.snapshotErr
	}
	if held, ok := p.snapshots[name]; ok {
		return held.taken, false, nil
	}
	phase := p.snapshotPhase
	if phase == "" {
		phase = v1alpha1.SnapshotReady
	}
	taken := v1alpha1.Snapshot{Name: name, Workspace: of, DiskBytes: p.machines[of].Resources.DiskBytes, Phase: phase}
	if phase == v1alpha1.SnapshotFailed {
		taken.Reason = "the volume could not be read"
	}
	p.snapshots[name] = snapshot{taken: taken, data: p.data[of]}
	return taken, true, nil
}

func (p *provider) GetSnapshot(_ context.Context, name v1alpha1.Name) (v1alpha1.Snapshot, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	held, ok := p.snapshots[name]
	if !ok {
		return v1alpha1.Snapshot{}, fmt.Errorf("%w: %s", v1alpha1.ErrNotFound, name)
	}
	return held.taken, nil
}

func (p *provider) DeleteSnapshot(_ context.Context, name v1alpha1.Name) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, ok := p.snapshots[name]; ok {
		p.snapshotsDeleted = append(p.snapshotsDeleted, name)
	}
	delete(p.snapshots, name)
	return nil
}

// ready makes every snapshot ready.
func (p *provider) ready() {
	p.mu.Lock()
	defer p.mu.Unlock()
	for name, held := range p.snapshots {
		held.taken.Phase = v1alpha1.SnapshotReady
		p.snapshots[name] = held
	}
}

func (p *provider) List(context.Context) ([]v1alpha1.Workspace, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := []v1alpha1.Workspace{{Name: "workspace-of-someone", Spec: v1alpha1.Spec{
		Resources: v1alpha1.Resources{CPU: 1, MemoryBytes: 64 * gib, DiskBytes: gib}}}}
	for name, spec := range p.machines {
		out = append(out, v1alpha1.Workspace{Name: name, Spec: spec, Status: p.status[name]})
	}
	return out, nil
}

// Stop stops the Machine as its caller does, so its status names no reason of its place.
func (p *provider) Stop(_ context.Context, name v1alpha1.Name, _ time.Duration) (v1alpha1.Workspace, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.status[name] = v1alpha1.Status{Phase: v1alpha1.PhaseStopped}
	p.stopped = append(p.stopped, name)
	return v1alpha1.Workspace{Name: name, Spec: p.machines[name], Status: p.status[name]}, nil
}

// Exec answers the runtime's disk verb: the data volume is full where full says so.
func (p *provider) Exec(_ context.Context, name v1alpha1.Name, req v1alpha1.ExecRequest) (v1alpha1.ExecResult, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.execErr != nil {
		return v1alpha1.ExecResult{}, p.execErr
	}
	p.measured = append(p.measured, req.Command)
	usage := diskusage.Usage{SizeBytes: 10 * gib, AvailableBytes: 4 * gib}
	if p.full[name] {
		usage.AvailableBytes = 0
	}
	out, err := json.Marshal(usage)
	if err != nil {
		return v1alpha1.ExecResult{}, err
	}
	return v1alpha1.ExecResult{Stdout: out}, nil
}

func (p *provider) Delete(_ context.Context, name v1alpha1.Name) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.machines, name)
	delete(p.status, name)
	delete(p.data, name)
	p.deleted = append(p.deleted, name)
	for key := range p.sessions {
		if strings.HasPrefix(key, string(name)+"/") {
			delete(p.sessions, key)
		}
	}
	if p.lingers {
		if p.deleting == nil {
			p.deleting = map[v1alpha1.Name]bool{}
		}
		p.deleting[name] = true
	}
	return nil
}

func (p *provider) WriteFile(_ context.Context, name v1alpha1.Name, path string, content []byte) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if path == v1alpha1.DataPath+"/bot.yaml" {
		p.files[name] = content
		return nil
	}
	p.written[string(name)+path] = content
	return nil
}

func (p *provider) ReadFileBounded(_ context.Context, name v1alpha1.Name, path string, limit int64) ([]byte, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	status, ok := p.statuses[name]
	switch {
	case path != "/run/garam-bot/status.json" || !ok:
		return nil, fmt.Errorf("%w: %s", v1alpha1.ErrNotFound, path)
	case int64(len(status)) > limit:
		return nil, fmt.Errorf("%w: %s", v1alpha1.ErrFileTooLarge, path)
	}
	return status, nil
}

func (p *provider) StartProcess(
	_ context.Context, name v1alpha1.Name, id string, command []string, _ time.Duration,
) (naruworkspace.Process, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.commands[name] = command
	key := string(name) + "/" + id
	if process, ok := p.sessions[key]; ok {
		return process, nil
	}
	process := naruworkspace.Process{Running: true}
	p.sessions[key] = process
	return process, nil
}

func (p *provider) end(name v1alpha1.Name, id string, exit int32) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.sessions[string(name)+"/"+id] = naruworkspace.Process{ExitCode: exit}
}

func config() machinehost.Config {
	return machinehost.Config{
		Image: "registry.example/garam-bot@sha256:" + fmt.Sprintf("%064d", 1), Command: []string{"/garam-bot", "run"},
		Cap: 6, MemoryBytes: 12 * gib, Size: machinehost.Size{CPU: 1, MemoryBytes: 2 * gib, DiskBytes: 10 * gib},
	}
}

func host(t *testing.T, p *provider, cfg machinehost.Config) *machinehost.Host {
	t.Helper()
	h, err := machinehost.New(p, cfg)
	require.NoError(t, err)
	return h
}

var epoch = time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)

// bots is n requests that came a second apart, the first uid-0.
func bots(h *machinehost.Host, n int) []machinehost.Request {
	out := make([]machinehost.Request, n)
	for i := range out {
		out[i] = machinehost.Request{
			UID: types.UID(fmt.Sprintf("uid-%02d", i)), Created: epoch.Add(time.Duration(i) * time.Second),
			Size: h.SizeOf(nil), BotFile: []byte("bot"),
		}
	}
	return out
}

func TestPlace_WritesTheBotsCredentialAndTrustOffItsDataVolumeEachPassAndNamesThemToTheRuntime(t *testing.T) {
	p := newProvider()
	cfg := config()
	cfg.ConnectorURL = connectorURL
	h := host(t, p, cfg)
	req := bots(h, 1)[0]
	req.Credentials = &machinehost.Credentials{Token: []byte("token-1"), Trust: []byte("trust-1")}
	name := machinehost.NameOf(req.UID)

	_, err := h.Place(t.Context(), req, []machinehost.Request{req})
	require.NoError(t, err)
	placement, err := h.Place(t.Context(), req, []machinehost.Request{req})
	require.NoError(t, err)
	require.Equal(t, machinehost.Running, placement.State)
	assert.Equal(t, []byte("token-1"), p.written[string(name)+"/run/garam-bot/credentials/credential"])
	assert.Equal(t, []byte("trust-1"), p.written[string(name)+"/run/garam-bot/credentials/connector-trust.pem"])
	for path := range p.written {
		assert.False(t, strings.HasPrefix(strings.TrimPrefix(path, string(name)), v1alpha1.DataPath),
			"%s is on the data volume", path)
	}
	assert.Equal(t, []string{"/garam-bot", "run", "--bot-file", "/workspace/bot.yaml", "--inbox-dir", "/workspace/inbox",
		"--connector-url", connectorURL, "--connector-trust-file", "/run/garam-bot/credentials/connector-trust.pem",
		"--credential-file", "/run/garam-bot/credentials/credential"}, p.commands[name])

	req.Credentials.Token = []byte("token-2")
	_, err = h.Place(t.Context(), req, []machinehost.Request{req})
	require.NoError(t, err)
	assert.Equal(t, []byte("token-2"), p.written[string(name)+"/run/garam-bot/credentials/credential"],
		"the next pass writes the renewed credential")
}

func TestPlace_GivesTheRuntimeNoConnectorWhereTheBotHasNoCredentials(t *testing.T) {
	p := newProvider()
	cfg := config()
	cfg.ConnectorURL = connectorURL
	h := host(t, p, cfg)
	req := bots(h, 1)[0]
	name := machinehost.NameOf(req.UID)

	for range 2 {
		_, err := h.Place(t.Context(), req, []machinehost.Request{req})
		require.NoError(t, err)
	}

	assert.Empty(t, p.written)
	assert.Equal(t, []string{"/garam-bot", "run", "--bot-file", "/workspace/bot.yaml", "--inbox-dir", "/workspace/inbox"},
		p.commands[name])
}

func TestPlace_ReadsTheRuntimesAvailabilityWhereTheProviderReadsAFileBounded(t *testing.T) {
	now := epoch.Add(time.Hour)
	status := func(heartbeat time.Time, available bool, reason string) []byte {
		read, err := json.Marshal(map[string]any{
			"state": "Running", "heartbeat": heartbeat, "availability": map[string]any{"available": available, "reason": reason},
		})
		require.NoError(t, err)
		return read
	}
	tests := []struct {
		name    string
		bounded bool
		status  []byte
		want    *machinehost.Availability
	}{
		{"fresh and available", true, status(now, true, "Available"), &machinehost.Availability{Available: true, Reason: "Available"}},
		{"fresh and waiting", true, status(now, false, "NoWorkspace"), &machinehost.Availability{Reason: "NoWorkspace"}},
		{"a heartbeat past its freshness", true, status(now.Add(-time.Minute), true, "Available"), nil},
		{"no status yet", true, nil, nil},
		{"past its bound", true, []byte(strings.Repeat(" ", 64<<10+1)), nil},
		{"a provider that reads no file bounded", false, status(now, true, "Available"), nil},
		{"a reason not in the form of a condition's", true, status(now, false, "no workspace"), nil},
		{"a reason past a condition's bound", true, status(now, false, strings.Repeat("A", 1025)), nil},
		{"a reason of the operator's own", true, status(now, false, "DiskFull"), nil},
		{"no reason", true, status(now, false, ""), nil},
		{"available with a reason it cannot take a message for", true, status(now, true, "Stopped"), nil},
		{"not available with the reason of one that can", true, status(now, false, "Available"), nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newProvider()
			p.capabilities.BoundedRead = tt.bounded
			cfg := config()
			cfg.Now = func() time.Time { return now }
			h := host(t, p, cfg)
			req := bots(h, 1)[0]
			if tt.status != nil {
				p.statuses[machinehost.NameOf(req.UID)] = tt.status
			}
			_, err := h.Place(t.Context(), req, []machinehost.Request{req})
			require.NoError(t, err)

			placement, err := h.Place(t.Context(), req, []machinehost.Request{req})

			require.NoError(t, err)
			require.Equal(t, machinehost.Running, placement.State)
			assert.Equal(t, tt.want, placement.Availability)
		})
	}
}

func TestPlace_RunsEachBotInAMachineOfItsOwnWithItsBotFile(t *testing.T) {
	p := newProvider()
	h := host(t, p, config())
	all := bots(h, 2)

	for _, req := range all {
		placement, err := h.Place(t.Context(), req, all)
		require.NoError(t, err)
		assert.Equal(t, machinehost.Running, placement.State)
	}

	assert.ElementsMatch(t, []v1alpha1.Name{"bot-uid-00", "bot-uid-01"}, p.created, "one Machine for each Bot, none shared")
	assert.Equal(t, []byte("bot"), p.files["bot-uid-00"])
	assert.Equal(t, v1alpha1.Resources{CPU: 1, MemoryBytes: 2 * gib, DiskBytes: 10 * gib}, p.machines["bot-uid-01"].Resources)
}

func TestPlace_HoldsTheCapAndQueuesTheBotsPastItInTheOrderTheyCame(t *testing.T) {
	p := newProvider()
	cfg := config()
	cfg.MemoryBytes = 64 * gib // memory for more than the cap, so the cap alone holds the seventh back
	h := host(t, p, cfg)
	all := bots(h, 9)

	// The bots ask newest first, so the order they are admitted in is the order they came.
	for i := len(all) - 1; i >= 0; i-- {
		placement, err := h.Place(t.Context(), all[i], all)
		require.NoError(t, err)
		if i < 6 {
			continue
		}
		assert.Equal(t, machinehost.Queued, placement.State, "uid-%02d", i)
		assert.Equal(t, i-5, placement.Position, "uid-%02d", i)
		assert.Equal(t, 3, placement.Waiting)
	}
	for i := range 6 {
		placement, err := h.Place(t.Context(), all[i], all)
		require.NoError(t, err)
		assert.Equal(t, machinehost.Running, placement.State, "uid-%02d", i)
	}

	assert.Len(t, p.machines, 6, "the cluster holds 6 Machines at once")
}

func TestPlace_AdmitsTheNextBotWhenAMachineIsFreed(t *testing.T) {
	p := newProvider()
	h := host(t, p, config())
	all := bots(h, 7)
	for _, req := range all {
		_, err := h.Place(t.Context(), req, all)
		require.NoError(t, err)
	}
	queued, err := h.Place(t.Context(), all[6], all)
	require.NoError(t, err)
	require.Equal(t, machinehost.Queued, queued.State)
	require.Equal(t, 1, queued.Position)

	freed, err := h.Sweep(t.Context(), map[types.UID]bool{"uid-01": true, "uid-02": true, "uid-03": true,
		"uid-04": true, "uid-05": true, "uid-06": true})
	require.NoError(t, err)
	assert.True(t, freed, "the sweep says it freed a place, so the queue is woken")
	again, err := h.Sweep(t.Context(), map[types.UID]bool{"uid-01": true, "uid-02": true, "uid-03": true,
		"uid-04": true, "uid-05": true, "uid-06": true})
	require.NoError(t, err)
	assert.False(t, again, "a sweep that deletes nothing frees nothing")
	placement, err := h.Place(t.Context(), all[6], all[1:])

	require.NoError(t, err)
	assert.Equal(t, machinehost.Running, placement.State)
	assert.Equal(t, []v1alpha1.Name{"bot-uid-00"}, p.deleted, "the Machine of a Bot that is gone is deleted, and no other")
}

func TestPlace_DoesNotOvercommitMemoryAndDoesNotLetALaterBotPassOneThatWaits(t *testing.T) {
	p := newProvider()
	cfg := config()
	cfg.MemoryBytes = 6 * gib
	h := host(t, p, cfg)
	all := bots(h, 3)
	all[0].Size.MemoryBytes = 4 * gib
	all[1].Size.MemoryBytes = 4 * gib
	all[2].Size.MemoryBytes = 2 * gib // would fit in the 2 GiB left, but the second waits before it

	states := map[string]machinehost.Placement{}
	for _, req := range all {
		placement, err := h.Place(t.Context(), req, all)
		require.NoError(t, err)
		states[string(req.UID)] = placement
	}

	assert.Equal(t, machinehost.Running, states["uid-00"].State)
	assert.Equal(t, machinehost.Queued, states["uid-01"].State)
	assert.Equal(t, machinehost.Queued, states["uid-02"].State, "no Bot jumps one that came before it")
	assert.Equal(t, 2, states["uid-02"].Position)
	assert.Len(t, p.machines, 1)
}

func TestPlace_RefusesWhereTheProviderCannotHostTheBotAndMakesNoMachine(t *testing.T) {
	for name, change := range map[string]func(*provider, *machinehost.Request){
		"no egress rules enforced": func(p *provider, _ *machinehost.Request) { p.capabilities.Egress = false },
		"runs the host's tools": func(p *provider, _ *machinehost.Request) {
			p.capabilities = v1alpha1.Capabilities{Egress: true, HostTools: true}
		},
		"a Machine bigger than the hosts": func(_ *provider, r *machinehost.Request) {
			r.Size.MemoryBytes = 64 * gib
		},
		"the provider answers invalid": func(p *provider, _ *machinehost.Request) {
			p.createErr = fmt.Errorf("%w: cpu", v1alpha1.ErrInvalid)
		},
		"the provider answers unsupported": func(p *provider, _ *machinehost.Request) {
			p.createErr = fmt.Errorf("%w: egress", v1alpha1.ErrUnsupported)
		},
	} {
		t.Run(name, func(t *testing.T) {
			p := newProvider()
			h := host(t, p, config())
			all := bots(h, 1)
			change(p, &all[0])

			placement, err := h.Place(t.Context(), all[0], all)

			require.NoError(t, err)
			assert.Equal(t, machinehost.Refused, placement.State)
			assert.NotEmpty(t, placement.Reason)
			assert.Empty(t, p.machines, "no Machine, and no Pod, runs the Bot")
		})
	}
}

func TestPlace_ABotTooBigForTheHostsHoldsNoPlaceInTheQueue(t *testing.T) {
	p := newProvider()
	h := host(t, p, config())
	all := bots(h, 2)
	all[0].Size.MemoryBytes = 64 * gib

	placement, err := h.Place(t.Context(), all[1], all)

	require.NoError(t, err)
	assert.Equal(t, machinehost.Running, placement.State)
}

func TestPlace_AnErrorOfTheProviderIsNotARefusal(t *testing.T) {
	p := newProvider()
	p.createErr = errors.New("connection refused")
	h := host(t, p, config())
	all := bots(h, 1)

	_, err := h.Place(t.Context(), all[0], all)

	require.Error(t, err)
}

func TestPlace_StartsTheRuntimeAgainOnceItsSessionEnded(t *testing.T) {
	p := newProvider()
	h := host(t, p, config())
	all := bots(h, 1)
	first, err := h.Place(t.Context(), all[0], all)
	require.NoError(t, err)
	require.Equal(t, machinehost.Running, first.State)

	p.end("bot-uid-00", "run-0", 3)
	second, err := h.Place(t.Context(), all[0], all)

	require.NoError(t, err)
	assert.Equal(t, machinehost.Running, second.State, "the next session runs the runtime again")
	assert.Contains(t, p.sessions, "bot-uid-00/run-1")
}

// placed places each of all once, and fails the test where one is not Running.
func placed(t *testing.T, h *machinehost.Host, all []machinehost.Request) {
	t.Helper()
	for _, req := range all {
		placement, err := h.Place(t.Context(), req, all)
		require.NoError(t, err)
		require.Equal(t, machinehost.Running, placement.State, string(req.UID))
	}
}

// settle places req until its Machine runs, for at most a few passes, and answers the last placement.
func settle(t *testing.T, h *machinehost.Host, req machinehost.Request, all []machinehost.Request) machinehost.Placement {
	t.Helper()
	var placement machinehost.Placement
	for range 4 {
		var err error
		placement, err = h.Place(t.Context(), req, all)
		require.NoError(t, err)
		if placement.State == machinehost.Running {
			return placement
		}
	}
	require.Equal(t, machinehost.Running, placement.State, placement.Reason)
	return placement
}

func TestPlace_MovesABotWhosePlanSizeChangedToAMachineOfTheNewSizeKeepingItsData(t *testing.T) {
	for name, change := range map[string]func(*machinehost.Size){
		"more CPU and memory": func(s *machinehost.Size) { s.CPU, s.MemoryBytes = 2, 4*gib },
		"less memory":         func(s *machinehost.Size) { s.MemoryBytes = gib },
	} {
		t.Run(name, func(t *testing.T) {
			p := newProvider()
			h := host(t, p, config())
			all := bots(h, 1)
			placed(t, h, all)
			p.data["bot-uid-00"] = botMemory

			change(&all[0].Size)
			kept, err := h.Place(t.Context(), all[0], all)

			require.NoError(t, err)
			assert.Equal(t, machinehost.Starting, kept.State)
			assert.Contains(t, kept.Reason, "data is being kept")
			assert.Equal(t, []v1alpha1.Name{"bot-uid-00"}, p.stopped, "the Machine is stopped before its data is taken")
			assert.Contains(t, p.snapshots, v1alpha1.Name("bot-uid-00-keep"))
			assert.Empty(t, p.deleted, "nothing is deleted in the pass that takes the snapshot")

			placement := settle(t, h, all[0], all)

			assert.Empty(t, placement.Reason)
			size := all[0].Size
			assert.Equal(t, v1alpha1.Resources{CPU: size.CPU, MemoryBytes: size.MemoryBytes, DiskBytes: size.DiskBytes},
				p.machines["bot-uid-00"].Resources, "the Machine is of the new size")
			assert.Equal(t, v1alpha1.Name("bot-uid-00-keep"), p.machines["bot-uid-00"].FromSnapshot)
			assert.Equal(t, botMemory, p.data["bot-uid-00"], "the new Machine holds the Bot's data")
			assert.Equal(t, []v1alpha1.Name{"bot-uid-00"}, p.deleted,
				"a naru Machine cannot be replaced, so the one of the earlier size is deleted once its data is kept")
			assert.Contains(t, p.sessions, "bot-uid-00/run-0", "the runtime runs in the new Machine")

			again, err := h.Place(t.Context(), all[0], all)
			require.NoError(t, err)
			assert.Equal(t, machinehost.Running, again.State)
			assert.Empty(t, p.snapshots, "the snapshot is deleted once the Machine made from it runs")
			assert.Equal(t, []v1alpha1.Name{"bot-uid-00"}, p.deleted, "the Machine made from the snapshot is kept")
			assert.Len(t, p.created, 2)
		})
	}
}

func TestPlace_AMovingBotKeepsItsPlaceAndItsMachineWhileItsSnapshotIsTaken(t *testing.T) {
	p := newProvider()
	p.snapshotPhase = v1alpha1.SnapshotPending
	cfg := config()
	cfg.Cap = 1
	h := host(t, p, cfg)
	all := bots(h, 2)
	placed(t, h, all[:1])

	all[0].Size.MemoryBytes = 4 * gib
	for range 3 {
		placement, err := h.Place(t.Context(), all[0], all)
		require.NoError(t, err)
		assert.Equal(t, machinehost.Starting, placement.State)
	}
	queued, err := h.Place(t.Context(), all[1], all)

	require.NoError(t, err)
	assert.Equal(t, machinehost.Queued, queued.State, "the stopped Machine that moves still holds its place")
	assert.Empty(t, p.deleted, "no Machine is deleted before its snapshot is ready")

	p.ready()
	settle(t, h, all[0], all)
	assert.Equal(t, uint64(4*gib), p.machines["bot-uid-00"].Resources.MemoryBytes)
}

func TestPlace_ASnapshotThatFailsDeletesNothingAndStartsTheMachineAgain(t *testing.T) {
	p := newProvider()
	p.snapshotPhase = v1alpha1.SnapshotFailed
	h := host(t, p, config())
	all := bots(h, 1)
	placed(t, h, all)
	p.data["bot-uid-00"] = botMemory

	all[0].Size.MemoryBytes = 4 * gib
	_, err := h.Place(t.Context(), all[0], all)
	require.NoError(t, err)
	_, err = h.Place(t.Context(), all[0], all)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "the volume could not be read")
	assert.Empty(t, p.deleted)
	assert.Equal(t, []v1alpha1.Name{"bot-uid-00"}, p.started, "the Machine runs on at its earlier size")
	assert.Empty(t, p.snapshots, "the failed snapshot is dropped, so a later pass keeps the data again")
	assert.Equal(t, botMemory, p.data["bot-uid-00"])
	assert.Equal(t, uint64(2*gib), p.machines["bot-uid-00"].Resources.MemoryBytes)
}

func TestPlace_ASnapshotTheProviderRefusesDeletesNothingAndStartsTheMachineAgain(t *testing.T) {
	p := newProvider()
	p.snapshotErr = errors.New("connection refused")
	h := host(t, p, config())
	all := bots(h, 1)
	placed(t, h, all)

	all[0].Size.MemoryBytes = 4 * gib
	_, err := h.Place(t.Context(), all[0], all)

	require.Error(t, err)
	assert.Empty(t, p.deleted)
	assert.Equal(t, []v1alpha1.Name{"bot-uid-00"}, p.started)
	p.snapshotErr = nil
	placement := settle(t, h, all[0], all)
	assert.Empty(t, placement.Reason, "a later pass moves the Bot")
}

func TestPlace_AProviderThatNeitherReplacesNorSnapshotsLeavesTheBotInItsMachine(t *testing.T) {
	p := newProvider()
	p.capabilities.Snapshot = false
	h := host(t, p, config())
	all := bots(h, 1)
	placed(t, h, all)

	all[0].Size.MemoryBytes = 4 * gib
	placement, err := h.Place(t.Context(), all[0], all)

	require.NoError(t, err)
	assert.Equal(t, machinehost.Running, placement.State)
	assert.Contains(t, placement.Reason, "neither replaces")
	assert.Empty(t, p.deleted)
	assert.Empty(t, p.stopped)
	assert.Equal(t, uint64(2*gib), p.machines["bot-uid-00"].Resources.MemoryBytes)
}

func TestPlace_KeepsTheDiskAMachineHoldsWhereThePlanAsksAnotherItCannotTake(t *testing.T) {
	tests := []struct {
		name string
		disk uint64
		want string
	}{
		{"a larger disk, which the provider does not grow", 20 * gib, "does not grow a disk in place"},
		{"a smaller disk the data does not fit", 5 * gib, "6144 MiB, does not fit in the plan's 5120 MiB"},
		{"a smaller disk the data fits", 8 * gib, "6144 MiB, fits in the plan's 8192 MiB"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newProvider()
			h := host(t, p, config())
			all := bots(h, 1)
			placed(t, h, all)

			all[0].Size.DiskBytes = tt.disk
			placement, err := h.Place(t.Context(), all[0], all)

			require.NoError(t, err)
			assert.Equal(t, machinehost.Running, placement.State)
			assert.Contains(t, placement.Reason, "keeps its 10240 MiB disk")
			assert.Contains(t, placement.Reason, tt.want)
			assert.Empty(t, p.stopped)
			assert.Empty(t, p.deleted)
			assert.Empty(t, p.snapshots)
			assert.Equal(t, uint64(10*gib), p.machines["bot-uid-00"].Resources.DiskBytes, "a data volume never shrinks")

			all[0].Size.MemoryBytes = 4 * gib
			settle(t, h, all[0], all)
			moved, err := h.Place(t.Context(), all[0], all)

			require.NoError(t, err)
			assert.Contains(t, moved.Reason, tt.want, "a move to new memory keeps the disk too")
			assert.Equal(t, v1alpha1.Resources{CPU: 1, MemoryBytes: 4 * gib, DiskBytes: 10 * gib},
				p.machines["bot-uid-00"].Resources)
		})
	}
}

func TestPlace_ReplacesTheWorkloadOfAMachineWhoseDiskStaysAndKeepsIt(t *testing.T) {
	p := newProvider()
	p.replaces = true
	h := host(t, p, config())
	all := bots(h, 1)
	placed(t, h, all)

	all[0].Size.CPU, all[0].Size.MemoryBytes = 2, 4*gib
	placement, err := h.Place(t.Context(), all[0], all)

	require.NoError(t, err)
	assert.Equal(t, machinehost.Running, placement.State)
	assert.Equal(t, uint64(4*gib), p.machines["bot-uid-00"].Resources.MemoryBytes)
	assert.Empty(t, p.deleted, "a provider that replaces a workload keeps the Machine and its data volume")
	assert.Empty(t, p.snapshots)

	all[0].Size.DiskBytes = 20 * gib
	placement, err = h.Place(t.Context(), all[0], all)

	require.NoError(t, err)
	assert.Contains(t, placement.Reason, "does not grow a disk in place")
	assert.Equal(t, uint64(10*gib), p.machines["bot-uid-00"].Resources.DiskBytes)

	p.capabilities.GrowDisk = true
	placement, err = h.Place(t.Context(), all[0], all)

	require.NoError(t, err)
	assert.Equal(t, machinehost.Running, placement.State)
	assert.Empty(t, placement.Reason)
	assert.Equal(t, uint64(20*gib), p.machines["bot-uid-00"].Resources.DiskBytes, "the data volume grows in place (LIFE-8)")
	assert.Empty(t, p.deleted)
	assert.Empty(t, p.stopped)
}

func TestPlace_ABotWhoseNewSizeDoesNotFitRunsOnInItsMachineUntilItDoes(t *testing.T) {
	p := newProvider()
	cfg := config()
	cfg.MemoryBytes = 6 * gib
	h := host(t, p, cfg)
	all := bots(h, 2)
	placed(t, h, all)

	all[0].Size.MemoryBytes = 5 * gib // 2 GiB held by the other Bot leaves 4 GiB
	placement, err := h.Place(t.Context(), all[0], all)

	require.NoError(t, err)
	assert.Equal(t, machinehost.Running, placement.State)
	assert.Contains(t, placement.Reason, "earlier size")
	assert.Contains(t, placement.Reason, "5120 MiB")
	assert.Empty(t, p.deleted, "the Bot keeps its Machine while the new size does not fit")
	assert.Empty(t, p.stopped)
	assert.Equal(t, uint64(2*gib), p.machines["bot-uid-00"].Resources.MemoryBytes)

	_, err = h.Sweep(t.Context(), map[types.UID]bool{"uid-00": true})
	require.NoError(t, err)
	placement = settle(t, h, all[0], all[:1])

	assert.Empty(t, placement.Reason)
	assert.Equal(t, uint64(5*gib), p.machines["bot-uid-00"].Resources.MemoryBytes, "the freed memory holds the new size")
}

func TestPlace_ABotWhoseMachineIsStillBeingDeletedStartsAndIsMadeFromItsSnapshotOnALaterPass(t *testing.T) {
	p := newProvider()
	p.lingers = true
	h := host(t, p, config())
	all := bots(h, 1)
	placed(t, h, all)
	p.data["bot-uid-00"] = botMemory

	all[0].Size.MemoryBytes = 4 * gib
	for _, reason := range []string{"data is being kept", "new size"} {
		placement, err := h.Place(t.Context(), all[0], all)
		require.NoError(t, err)
		assert.Equal(t, machinehost.Starting, placement.State)
		assert.Contains(t, placement.Reason, reason)
	}
	assert.NotContains(t, p.machines, v1alpha1.Name("bot-uid-00"))
	assert.Contains(t, p.snapshots, v1alpha1.Name("bot-uid-00-keep"), "the snapshot holds the data while no Machine does")

	placement, err := h.Place(t.Context(), all[0], all)

	require.NoError(t, err)
	assert.Equal(t, machinehost.Running, placement.State)
	assert.Equal(t, uint64(4*gib), p.machines["bot-uid-00"].Resources.MemoryBytes)
	assert.Equal(t, botMemory, p.data["bot-uid-00"])
}

func TestPlace_LeavesAMachineMadeFromASnapshotSinceDeletedAsItIs(t *testing.T) {
	p := newProvider()
	p.strictRestore = true
	h := host(t, p, config())
	all := bots(h, 1)
	placed(t, h, all)
	all[0].Size.MemoryBytes = 4 * gib
	settle(t, h, all[0], all)
	_, err := h.Place(t.Context(), all[0], all)
	require.NoError(t, err)
	require.Empty(t, p.snapshots)

	placement, err := h.Place(t.Context(), all[0], all)

	require.NoError(t, err)
	assert.Equal(t, machinehost.Running, placement.State)
	assert.Len(t, p.deleted, 1)
}

func TestSweep_DeletesTheSnapshotThatKeptTheDataOfABotThatIsGone(t *testing.T) {
	p := newProvider()
	p.snapshotPhase = v1alpha1.SnapshotPending
	h := host(t, p, config())
	all := bots(h, 1)
	placed(t, h, all)
	all[0].Size.MemoryBytes = 4 * gib
	_, err := h.Place(t.Context(), all[0], all)
	require.NoError(t, err)

	freed, err := h.Sweep(t.Context(), map[types.UID]bool{})

	require.NoError(t, err)
	assert.True(t, freed)
	assert.Empty(t, p.snapshots)
	assert.Equal(t, []v1alpha1.Name{"bot-uid-00-keep"}, p.snapshotsDeleted)
}

func TestNew_RefusesWhatItIsNotGiven(t *testing.T) {
	for name, change := range map[string]func(*machinehost.Config){
		"no image":  func(c *machinehost.Config) { c.Image = "" },
		"no cap":    func(c *machinehost.Config) { c.Cap = 0 },
		"no memory": func(c *machinehost.Config) { c.MemoryBytes = 0 },
		"no size":   func(c *machinehost.Config) { c.Size = machinehost.Size{} },
	} {
		t.Run(name, func(t *testing.T) {
			cfg := config()
			change(&cfg)
			_, err := machinehost.New(newProvider(), cfg)
			assert.Error(t, err)
		})
	}
}

func TestPlace_StopsTheMachineOfABotWhoseDataVolumeIsFullAndFreesItsPlace(t *testing.T) {
	p := newProvider()
	cfg := config()
	cfg.Cap = 1
	h := host(t, p, cfg)
	all := bots(h, 2)
	first, err := h.Place(t.Context(), all[0], all)
	require.NoError(t, err)
	require.Equal(t, machinehost.Running, first.State)
	queued, err := h.Place(t.Context(), all[1], all)
	require.NoError(t, err)
	require.Equal(t, machinehost.Queued, queued.State)

	p.full["bot-uid-00"] = true
	stopped, err := h.Place(t.Context(), all[0], all)

	require.NoError(t, err)
	assert.Equal(t, machinehost.Placement{State: machinehost.Stopped, StopReason: machinehost.StopDiskFull, Freed: true}, stopped)
	assert.Equal(t, []v1alpha1.Name{"bot-uid-00"}, p.stopped)
	assert.Contains(t, p.measured, []string{"/garam-bot", diskusage.Command, v1alpha1.DataPath})

	next, err := h.Place(t.Context(), all[1], all)
	require.NoError(t, err)
	assert.Equal(t, machinehost.Running, next.State, "a stopped Machine holds no place of the cap")

	again, err := h.Place(t.Context(), all[0], all)
	require.NoError(t, err)
	assert.Equal(t, machinehost.Placement{State: machinehost.Stopped, StopReason: machinehost.StopDiskFull}, again,
		"the Bot stays stopped, and a later pass neither stops nor starts it")
	assert.Len(t, p.stopped, 1)
}

func TestPlace_LeavesAMachineItsPlaceStoppedStoppedAndSaysWhy(t *testing.T) {
	p := newProvider()
	h := host(t, p, config())
	all := bots(h, 1)
	_, err := h.Place(t.Context(), all[0], all)
	require.NoError(t, err)
	p.status["bot-uid-00"] = v1alpha1.Status{Phase: v1alpha1.PhaseStopped, Reason: v1alpha1.StopEgressLimit}

	placement, err := h.Place(t.Context(), all[0], all)

	require.NoError(t, err)
	assert.Equal(t, machinehost.Placement{State: machinehost.Stopped, StopReason: v1alpha1.StopEgressLimit}, placement)
	assert.Empty(t, p.stopped)
}

func TestPlace_AMeasureThatFailsIsAnErrorAndStopsNothing(t *testing.T) {
	p := newProvider()
	h := host(t, p, config())
	all := bots(h, 1)
	p.execErr = errors.New("connection refused")

	_, err := h.Place(t.Context(), all[0], all)

	require.Error(t, err)
	assert.Empty(t, p.stopped)
}

// keyed is a Model of binding, for Claude Code's variables.
func keyed(binding string) *machinehost.Model {
	return &machinehost.Model{Binding: binding, Host: "api.anthropic.com:443", Env: map[string]string{
		"ANTHROPIC_BASE_URL": "http://$(MACHINE_GATEWAY):8090/llm/" + binding + "/",
		"ANTHROPIC_API_KEY":  machinehost.TokenVariable,
	}}
}

func TestPlace_BindsTheMachineOfABotWithAModelKeyUnderATokenOfItsOwn(t *testing.T) {
	p := newProvider()
	h := host(t, p, config())
	all := bots(h, 2)
	for i := range all {
		all[i].Model = keyed("mk-ours")
	}

	placed(t, h, all)

	first, second := p.machines["bot-uid-00"], p.machines["bot-uid-01"]
	require.Len(t, first.SecretBindings, 1)
	token := first.SecretBindings[0].Placeholder
	assert.Equal(t, "mk-ours", first.SecretBindings[0].Secret)
	assert.Regexp(t, `^garam-llm-[0-9a-f]{64}$`, token)
	assert.Equal(t, []string{"api.anthropic.com:443"}, first.GatewayHosts, "the gateway puts the key in for the model API's host alone")
	assert.Equal(t, map[string]string{
		"ANTHROPIC_BASE_URL": "http://$(MACHINE_GATEWAY):8090/llm/mk-ours/",
		"ANTHROPIC_API_KEY":  token,
	}, first.Env, "the token is put in, and the gateway is left to the runtime inside")
	assert.NotEqual(t, token, second.SecretBindings[0].Placeholder, "each Machine has a token of its own")
	assert.NoError(t, first.Check())
}

func TestPlace_KeepsTheTokenAMachineWasMadeWith(t *testing.T) {
	p := newProvider()
	h := host(t, p, config())
	all := bots(h, 1)
	all[0].Model = keyed("mk-ours")
	placed(t, h, all)
	token := p.machines["bot-uid-00"].SecretBindings[0].Placeholder

	placement, err := h.Place(t.Context(), all[0], all)

	require.NoError(t, err)
	assert.Equal(t, machinehost.Running, placement.State)
	assert.Equal(t, token, p.machines["bot-uid-00"].SecretBindings[0].Placeholder)
	assert.Empty(t, p.deleted, "the same spec is asked for again, so nothing is made again")
}

func TestPlace_MovesABotBoundToAnotherKeyToAMachineBoundToIt(t *testing.T) {
	p := newProvider()
	h := host(t, p, config())
	all := bots(h, 1)
	all[0].Model = keyed("mk-ours")
	placed(t, h, all)
	before := p.machines["bot-uid-00"].SecretBindings[0].Placeholder
	p.data["bot-uid-00"] = botMemory

	all[0].Model = keyed("mk-other")
	placement := settle(t, h, all[0], all)

	assert.Equal(t, machinehost.Running, placement.State)
	bindings := p.machines["bot-uid-00"].SecretBindings
	require.Len(t, bindings, 1)
	assert.Equal(t, "mk-other", bindings[0].Secret)
	assert.NotEqual(t, before, bindings[0].Placeholder, "a new binding gets a new token")
	assert.Equal(t, []v1alpha1.Name{"bot-uid-00"}, p.deleted,
		"a naru Machine cannot be replaced, so it is made again from a snapshot of its data")
	assert.Equal(t, botMemory, p.data["bot-uid-00"])
}

func TestPlace_RefusesABotWhoseModelTheProviderCannotBind(t *testing.T) {
	p := newProvider()
	h := host(t, p, config())
	all := bots(h, 1)
	all[0].Model = keyed("mk-ours")
	p.createErr = fmt.Errorf("%w: secret bindings", v1alpha1.ErrUnsupported)

	placement, err := h.Place(t.Context(), all[0], all)

	require.NoError(t, err)
	assert.Equal(t, machinehost.Refused, placement.State)
	assert.Contains(t, placement.Reason, "secret bindings")
}

func TestPlace_GivesABotWithNoModelKeyNoBindingNoHostAndNoEnvironment(t *testing.T) {
	p := newProvider()
	h := host(t, p, config())
	all := bots(h, 1)

	placed(t, h, all)

	spec := p.machines["bot-uid-00"]
	assert.Empty(t, spec.SecretBindings)
	assert.Empty(t, spec.GatewayHosts)
	assert.Empty(t, spec.Env)
}

// connectorURL is the bot token server as a Machine reaches it.
const connectorURL = "https://connector.example:8443"

// clock is a Config's Now that a test moves.
type clock struct{ at time.Time }

func (c *clock) now() time.Time { return c.at }

// stoppedBy has the place stop the Machine of uid-00 for reason at at.
func stoppedBy(p *provider, reason string, at time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.status["bot-uid-00"] = v1alpha1.Status{Phase: v1alpha1.PhaseStopped, Reason: reason, StoppedAt: at}
}

func TestPlace_StartsAMachineItsPlaceStoppedOnceOnAWordGivenAfterTheStop(t *testing.T) {
	p := newProvider()
	h := host(t, p, config())
	all := bots(h, 1)
	_, err := h.Place(t.Context(), all[0], all)
	require.NoError(t, err)
	stop := epoch.Add(time.Hour)
	stoppedBy(p, v1alpha1.StopEgressLimit, stop)

	before := all[0]
	before.StartAsked = stop.Add(-time.Minute)
	stays, err := h.Place(t.Context(), before, []machinehost.Request{before})
	require.NoError(t, err)
	assert.Equal(t, machinehost.Placement{State: machinehost.Stopped, StopReason: v1alpha1.StopEgressLimit}, stays,
		"a word given before the stop starts nothing")
	assert.Empty(t, p.started)

	after := all[0]
	after.StartAsked = stop.Add(time.Minute)
	running, err := h.Place(t.Context(), after, []machinehost.Request{after})
	require.NoError(t, err)
	assert.Equal(t, machinehost.Running, running.State)
	assert.Equal(t, []v1alpha1.Name{"bot-uid-00"}, p.started)

	stoppedBy(p, v1alpha1.StopEgressLimit, stop.Add(time.Hour))
	again, err := h.Place(t.Context(), after, []machinehost.Request{after})
	require.NoError(t, err)
	assert.Equal(t, machinehost.Stopped, again.State, "a stop after the word is not undone by it")
	assert.Len(t, p.started, 1)
}

func TestPlace_AMachineStartedOnAWordWhoseDiskIsStillFullIsStoppedAgainOnceAndSaysSo(t *testing.T) {
	p := newProvider()
	at := &clock{at: epoch.Add(time.Hour)}
	cfg := config()
	cfg.Now = at.now
	h := host(t, p, cfg)
	all := bots(h, 1)
	_, err := h.Place(t.Context(), all[0], all)
	require.NoError(t, err)
	p.full["bot-uid-00"] = true
	stopped, err := h.Place(t.Context(), all[0], all)
	require.NoError(t, err)
	require.Equal(t, machinehost.StopDiskFull, stopped.StopReason)
	assert.Empty(t, stopped.StartRefused, "a stop no start asked for refuses nothing")

	at.at = at.at.Add(time.Hour)
	asked := all[0]
	asked.StartAsked = at.at.Add(-time.Minute)
	refused, err := h.Place(t.Context(), asked, []machinehost.Request{asked})

	require.NoError(t, err)
	assert.Equal(t, []v1alpha1.Name{"bot-uid-00"}, p.started, "started once, through the provider's Start")
	assert.Equal(t, machinehost.Stopped, refused.State)
	assert.Equal(t, machinehost.StopDiskFull, refused.StopReason)
	assert.NotEmpty(t, refused.StartRefused)
	assert.Len(t, p.stopped, 2)

	at.at = at.at.Add(time.Minute)
	for range 3 {
		next, err := h.Place(t.Context(), asked, []machinehost.Request{asked})
		require.NoError(t, err)
		assert.Equal(t, refused.StartRefused, next.StartRefused, "the refusal is still said")
		assert.Equal(t, machinehost.Stopped, next.State)
	}
	assert.Len(t, p.started, 1, "no pass starts it again on the same word")
	assert.Len(t, p.stopped, 2)

	p.full["bot-uid-00"] = false
	later := asked
	later.StartAsked = at.at.Add(time.Minute)
	running, err := h.Place(t.Context(), later, []machinehost.Request{later})
	require.NoError(t, err)
	assert.Equal(t, machinehost.Running, running.State, "a later word, the disk having room, runs it")
	assert.Empty(t, running.StartRefused)
}

func TestPlace_AMachineStoppedForAFullDiskIsNotStartedOnAWordGivenBeforeTheHostSawItStopped(t *testing.T) {
	p := newProvider()
	at := &clock{at: epoch.Add(time.Hour)}
	cfg := config()
	cfg.Now = at.now
	all := bots(host(t, p, cfg), 1)
	_, err := host(t, p, cfg).Place(t.Context(), all[0], all)
	require.NoError(t, err)
	p.status["bot-uid-00"] = v1alpha1.Status{Phase: v1alpha1.PhaseStopped}

	// A host that did not stop the Machine itself, as after the operator restarted, times the stop when
	// it first sees it.
	h := host(t, p, cfg)
	asked := all[0]
	asked.StartAsked = at.at.Add(-time.Minute)
	stays, err := h.Place(t.Context(), asked, []machinehost.Request{asked})

	require.NoError(t, err)
	assert.Equal(t, machinehost.Placement{State: machinehost.Stopped, StopReason: machinehost.StopDiskFull}, stays)
	assert.Empty(t, p.started)
}

func TestPlace_AMachineStartedOnAWordWaitsForTheCapAsABotThatWaits(t *testing.T) {
	p := newProvider()
	cfg := config()
	cfg.Cap = 1
	h := host(t, p, cfg)
	all := bots(h, 2)
	_, err := h.Place(t.Context(), all[0], all)
	require.NoError(t, err)
	stop := epoch.Add(time.Hour)
	stoppedBy(p, v1alpha1.StopEgressLimit, stop)
	other, err := h.Place(t.Context(), all[1], all)
	require.NoError(t, err)
	require.Equal(t, machinehost.Running, other.State)

	asked := all[0]
	asked.StartAsked = stop.Add(time.Minute)
	queued, err := h.Place(t.Context(), asked, []machinehost.Request{asked, all[1]})

	require.NoError(t, err)
	assert.Equal(t, machinehost.Queued, queued.State)
	assert.Empty(t, p.started, "a start never passes the cap")
}
