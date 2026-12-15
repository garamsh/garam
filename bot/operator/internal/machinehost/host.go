package machinehost

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"k8s.io/apimachinery/pkg/types"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/diskusage"
	"github.com/garamsh/garam/bot/pkg/naruworkspace"
)

// namePrefix starts the name of every Machine this host makes, so that the machines of the provider's
// caller that are not Bots' are left alone.
const namePrefix = "bot-"

// botFilePath is where the Bot file is written in the Machine, on its data volume.
const botFilePath = v1alpha1.DataPath + "/bot.yaml"

// inboxDir is the Bot's inbox in the Machine, on its data volume.
const inboxDir = v1alpha1.DataPath + "/inbox"

// The Bot's credential for its garam token and the connector's trust, which the host writes into the
// Machine off its data volume, so neither outlives the Machine's run nor is kept with the Bot's data
// (operator ADR 0110).
const (
	credentialDir  = "/run/garam-bot/credentials"
	credentialPath = credentialDir + "/credential"
	trustPath      = credentialDir + "/connector-trust.pem"
)

// statusPath is where the runtime in the Machine writes its status, which the host reads back for the
// Bot's Available condition, and statusBound the most of it read.
const (
	statusPath  = "/run/garam-bot/status.json"
	statusBound = 64 << 10
)

// runtimeRunning is the state of a runtime's status that runs its Bot.
const runtimeRunning = "Running"

// reasonAvailable is the reason of a runtime's status that can take a message.
const reasonAvailable = "Available"

// runtimeReasons are interface 1's STA-2 reasons the runtime in a Machine knows and writes into its
// status (garam-bot's AvailabilityReason). The status file is the Machine's and not the host's to
// trust (READ-1), so a reason outside them is read as nothing: it may not hold the form of a
// condition's reason, and it may not pass for one of the operator's own.
var runtimeReasons = map[string]bool{
	reasonAvailable: true, "Starting": true, "WaitingForWorkspace": true, "WaitingForGateway": true,
	"HarnessMismatch": true, "AdapterUnavailable": true, "MessageSourceUnavailable": true,
	"NoWorkspace": true, "NoMessageSource": true, "Stopped": true, "EgressLimit": true,
}

// statusFresh is how old the runtime's last heartbeat may be for its status to be read as the Bot's: a
// process that writes none for longer no longer runs its Bot (garam-bot's status.Freshness).
const statusFresh = 30 * time.Second

// processBound is the longest one process session runs; the host starts the next when it ends.
const processBound = naruworkspace.MaxProcessRun

// diskBound is the longest the measure of a Machine's data volume runs.
const diskBound = 30 * time.Second

// stopGrace is what a Machine stopped for a full data volume gives its runtime to end.
const stopGrace = 10 * time.Second

// StopDiskFull is the stop reason of a Machine the host stopped because its data volume was full. The
// host stops a Machine for that alone, so a Machine stopped and not by its place is stopped for it.
const StopDiskFull = "disk-full"

// keepSuffix ends the name of the snapshot that keeps a Machine's data volume while the Machine is made
// again at a new size: bot-<uid>-keep, a DNS label.
const keepSuffix = "-keep"

// movingReason is a Starting Bot's reason while its Machine's data volume is being kept in a snapshot.
const movingReason = "The bot's machine is being moved to its plan's new size, and its data is being kept for the new machine."

// maxSessions bounds how many ended sessions of one Machine a single pass reads past to find the
// session to start, so a pass never loops on a Machine that ends every process at once.
const maxSessions = 64

// Provider is what the host asks of the workspace provider: interface 3's lifecycle, snapshots and file
// write, and the streamed exec session a long-running process needs.
type Provider interface {
	Capabilities(ctx context.Context) (v1alpha1.Capabilities, error)
	Create(ctx context.Context, name v1alpha1.Name, spec v1alpha1.Spec) (v1alpha1.Workspace, bool, error)
	List(ctx context.Context) ([]v1alpha1.Workspace, error)
	Delete(ctx context.Context, name v1alpha1.Name) error
	Start(ctx context.Context, name v1alpha1.Name) (v1alpha1.Workspace, error)
	Stop(ctx context.Context, name v1alpha1.Name, grace time.Duration) (v1alpha1.Workspace, error)
	// Snapshot, GetSnapshot and DeleteSnapshot carry a Machine's data volume into the Machine of a new
	// size where the provider cannot replace the old one's workload (SNAP-1, SNAP-2; garam ADR-0318).
	Snapshot(ctx context.Context, name, of v1alpha1.Name) (v1alpha1.Snapshot, bool, error)
	GetSnapshot(ctx context.Context, name v1alpha1.Name) (v1alpha1.Snapshot, error)
	DeleteSnapshot(ctx context.Context, name v1alpha1.Name) error
	Exec(ctx context.Context, name v1alpha1.Name, req v1alpha1.ExecRequest) (v1alpha1.ExecResult, error)
	WriteFile(ctx context.Context, name v1alpha1.Name, path string, content []byte) error
	// ReadFileBounded reads a file the host does not trust the Machine to have kept small (READ-1),
	// where the provider's capabilities say BoundedRead.
	ReadFileBounded(ctx context.Context, name v1alpha1.Name, path string, limit int64) ([]byte, error)
	StartProcess(
		ctx context.Context, name v1alpha1.Name, id string, command []string, timeout time.Duration,
	) (naruworkspace.Process, error)
}

// Size is what one Bot's Machine gets.
type Size struct {
	CPU         uint32
	MemoryBytes uint64
	DiskBytes   uint64
}

// Config is what the cluster's operator decides about the Machines. Nothing here has a default in
// code: the cap, the memory and the size are settings (garam ADR-0247 decision 1).
type Config struct {
	// Image is the garam-bot runtime image, by digest, which each Machine runs.
	Image string
	// Command is the runtime's command, the Bot file and inbox flags being added to it. Its first
	// word is the runtime binary, whose disk verb measures the Machine's data volume.
	Command []string
	// Cap is the most Machines the cluster holds at once.
	Cap int
	// MemoryBytes is the memory the hosts give the Machines together. The memory of the Machines held
	// never passes it: memory is not overcommitted.
	MemoryBytes uint64
	// Size is the Machine of a Bot that names none.
	Size Size
	// Egress are the only destinations a Machine may send to.
	Egress []v1alpha1.EgressRule
	// ConnectorURL is the connector's bot token server as a Machine reaches it, at the address the
	// default cluster opens to the Machines' hosts, and empty where Machines reach no connector
	// (operator ADR 0110).
	ConnectorURL string
	// Now is the clock. Nil is time.Now.
	Now func() time.Time
}

// Request is one Bot asking to be hosted.
type Request struct {
	UID     types.UID
	Created time.Time
	Size    Size
	// BotFile is the Bot in interface 1's file form, which the runtime in the Machine reads.
	BotFile []byte
	// Model is the organization's model key the Bot reaches its model by, nil for a Bot that reaches
	// none through the gateway (garam ADR-0307, ADR-0312).
	Model *Model
	// Credentials are the Bot's own credentials for the connector, nil where it is given none.
	Credentials *Credentials
	// StartAsked is when someone answerable for the Bot asked that its stopped Machine run again, the
	// Bot's spec.workspaceStart (interface 1 START-1), zero where nobody did. A Machine stopped before
	// it is started once; one stopped after it stays stopped (bot ADR 0093).
	StartAsked time.Time
}

// Credentials are what a Bot's runtime in its Machine reaches the connector with (operator ADR 0110):
// its ServiceAccount's token for interface 6, bound to the marker Secret of its Machine, and the
// connector's trust bundle. Neither is ever logged or written to a status.
type Credentials struct {
	Token []byte
	Trust []byte
}

// TokenVariable is what the variables of a Model's Env name the Machine's placeholder token by: the
// host puts the token in for it. The Machine's gateway address, which only the Machine knows, is put
// in by the runtime inside it (garam ADR-0312).
const TokenVariable = "$(MACHINE_LLM_TOKEN)"

// placeholderPrefix starts every placeholder token the host draws, so a reader of a request names it.
const placeholderPrefix = "garam-llm-"

// Model is the binding of a Bot's Machine to its organization's sealed model key at the Machine's
// gateway (mvmd ADR 0111).
type Model struct {
	// Binding is the caller's llm secret the Machine binds, and the gateway's path /llm/<binding>/.
	Binding string
	// Host is the model API's host:port, which the Machine's gateway hosts must hold for the gateway to
	// put the key in.
	Host string
	// Env is the engine's variables, given to the Machine's environment with the placeholder token put
	// in for TokenVariable.
	Env map[string]string
}

// State is where a Bot is in being hosted.
type State string

// The states of a Bot's hosting.
const (
	// Queued means no Machine is made: the cluster's cap or memory is held by others.
	Queued State = "Queued"
	// Refused means the provider cannot host the Bot, and Placement.Reason says why.
	Refused State = "Refused"
	// Starting means the Machine is made and its process is not running yet.
	Starting State = "Starting"
	// Running means the Machine's process runs.
	Running State = "Running"
	// Stopped means the Machine is stopped and stays so, and Placement.StopReason says why: StopDiskFull,
	// the host's own stop of a full data volume, or the reason its place stopped it for.
	Stopped State = "Stopped"
)

// Placement is what the host did for one Bot.
type Placement struct {
	State State
	// Position and Waiting are the Bot's place in the queue and how many wait, while it is Queued.
	Position int
	Waiting  int
	// Reason is why the Bot is Refused, what the Machine's process last said when it ended, why a
	// Starting Bot's Machine is being made again, or, for a Running Bot, that its Machine is of the size
	// its plan gave before and the new size waits.
	Reason string
	// StopReason is why the Machine is Stopped.
	StopReason string
	// StartRefused says why the start StartAsked asked of a Stopped Bot's Machine did not keep it
	// running: its data volume was still full, so the host stopped it again. Empty otherwise.
	StartRefused string
	// Freed is whether this pass stopped the Machine, which frees a place a queued Bot may take.
	Freed bool
	// Availability is what the runtime of a Running Bot last said of whether it can take a message, nil
	// where the host read nothing fresh of it.
	Availability *Availability
}

// Availability is whether the Bot can take a message, and the reason, one of interface 1's STA-2
// reasons the runtime knows, where it cannot.
type Availability struct {
	Available bool
	Reason    string
}

// Host places Bots in Machines.
type Host struct {
	cfg      Config
	provider Provider

	// mu serializes admission, so two Bots never take the last of the cap between them.
	mu sync.Mutex
	// next is, for each Machine, the session number to try first.
	next map[v1alpha1.Name]int
	// boundedRead is whether the provider, as last read, reads a file bounded (READ-1), growDisk
	// whether it grows a data volume in place (LIFE-8), and snapshots whether it keeps one in a
	// snapshot (SNAP-3).
	boundedRead bool
	growDisk    bool
	snapshots   bool
	// stops is when the host stopped each stopped Machine, or first saw it stopped where neither it nor
	// the provider gives the stop's time: a start asked before that does not start it.
	stops map[v1alpha1.Name]time.Time
	// started is the word each Machine was started on, until a pass finds its data volume not full.
	started map[v1alpha1.Name]time.Time
	// refused is the word each Machine was started on and stopped again for, its data volume being
	// still full.
	refused map[v1alpha1.Name]time.Time
}

// New returns a Host over provider, or says what cfg lacks.
func New(provider Provider, cfg Config) (*Host, error) {
	switch {
	case provider == nil:
		return nil, errors.New("machinehost: a workspace provider is required")
	case cfg.Image == "" || len(cfg.Command) == 0:
		return nil, errors.New("machinehost: the runtime image and command are required")
	case cfg.Cap <= 0 || cfg.MemoryBytes == 0:
		return nil, errors.New("machinehost: the cluster's cap of Machines and its memory are required")
	case cfg.Size.CPU == 0 || cfg.Size.MemoryBytes == 0 || cfg.Size.DiskBytes == 0:
		return nil, errors.New("machinehost: the Machine size is required")
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}

	return &Host{
		cfg: cfg, provider: provider, next: map[v1alpha1.Name]int{},
		stops: map[v1alpha1.Name]time.Time{}, started: map[v1alpha1.Name]time.Time{}, refused: map[v1alpha1.Name]time.Time{},
	}, nil
}

// SizeOf is the size a Bot asks for, and the host's own where it names none.
func (h *Host) SizeOf(asked *Size) Size {
	if asked == nil {
		return h.cfg.Size
	}

	return *asked
}

// NameOf is the Machine of the Bot uid.
func NameOf(uid types.UID) v1alpha1.Name {
	return v1alpha1.Name(namePrefix + string(uid))
}

// Place brings the Bot of req to its Machine, and says where it is. waiting is every Bot that asks to
// be hosted, req included, in the order they came: the host makes a Machine for the first of them
// that fit and queues the rest. A Bot the provider cannot host at all is Refused, and holds no place
// in the queue. A stopped Machine stays stopped unless req asks it to start after it stopped.
func (h *Host) Place(ctx context.Context, req Request, waiting []Request) (Placement, error) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if reason, err := h.cannotHost(ctx, req.Size); err != nil || reason != "" {
		return Placement{State: Refused, Reason: reason}, err
	}
	machines, err := h.provider.List(ctx)
	if err != nil {
		return Placement{}, fmt.Errorf("list the Machines: %w", err)
	}
	moving, err := h.movingIn(ctx, machines)
	if err != nil {
		return Placement{}, err
	}
	name := NameOf(req.UID)
	keep, kept, err := h.keepOf(ctx, name)
	if err != nil {
		return Placement{}, err
	}
	machine, has := machineOf(machines, name)
	if has && stopped(machine) && !moving[name] {
		if machine.Status.Phase != v1alpha1.PhaseStopped || !req.StartAsked.After(h.stoppedAt(machine)) {
			return h.stays(name, req, machine), nil
		}
		return h.start(ctx, name, req, waiting, machines, moving)
	}
	delete(h.stops, name)
	held := heldBy(machines, moving)
	size, waits, err := h.sizeFor(ctx, name, req.Size, machine, has)
	if err != nil {
		return Placement{}, err
	}
	spec, err := h.specOf(req, size, machines)
	if err != nil {
		return Placement{}, err
	}
	if kept && !has {
		// The Machine was deleted once its data was kept, and is made again from the snapshot, under
		// the admission any Bot without a Machine waits for; until then the data stays in the snapshot.
		position, queue, admitted := h.admission(req, waiting, held, stoppedIn(machines, moving))
		if !admitted {
			return Placement{State: Queued, Position: position, Waiting: queue}, nil
		}
		placement, err := h.moveOn(ctx, name, req, spec, keep, false)
		return h.withWait(placement, err, waits)
	}
	if moving[name] {
		placement, err := h.moveOn(ctx, name, req, spec, keep, true)
		return h.withWait(placement, err, waits)
	}
	if kept && machine.Status.Phase == v1alpha1.PhaseRunning {
		// The Machine made from the snapshot runs: the snapshot has carried the data across.
		if err := h.provider.DeleteSnapshot(ctx, keep.Name); err != nil {
			return Placement{}, fmt.Errorf("delete the snapshot %s, whose data the Machine %s now holds: %w", keep.Name, name, err)
		}
	}
	current, has := held[name]
	switch {
	case has && current != size:
		placement, err := h.resize(ctx, name, req, size, spec, machine, held)
		return h.withWait(placement, err, waits)
	case !has:
		position, queue, admitted := h.admission(req, waiting, held, stoppedIn(machines, moving))
		if !admitted {
			return Placement{State: Queued, Position: position, Waiting: queue}, nil
		}
	}
	// A Machine bound to another model key than the Bot now names is made again bound to the Bot's.
	rebound := has && !slices.Equal(machine.Spec.SecretBindings, spec.SecretBindings)

	placement, err := h.apply(ctx, name, req, spec, machine, has, rebound)

	return h.withWait(placement, err, waits)
}

// withWait adds waits, what of the plan's size the Bot's Machine does not take yet, to the reason of a
// Running placement.
func (h *Host) withWait(placement Placement, err error, waits string) (Placement, error) {
	if err != nil || waits == "" || placement.State != Running {
		return placement, err
	}
	placement.Reason = strings.TrimSpace(placement.Reason + " " + waits)

	return placement, nil
}

// apply asks for the Machine name of spec, machine being the Machine the provider holds under name
// where has. With remake, for a Machine of another size or bound to another model key than spec, its
// workload is replaced where the provider can (interface 3 LIFE-7, LIFE-8), and otherwise its data
// volume is kept in a snapshot and the Machine is made again from it on a later pass (garam ADR-0318):
// no Machine is deleted before its data is kept.
//
// A Machine made from its keep snapshot names the snapshot in its spec after the snapshot is deleted. A
// provider that answers the snapshot as not found for the Machine it already holds under that spec
// leaves the Machine as it is (SNAP-2).
func (h *Host) apply(ctx context.Context, name v1alpha1.Name, req Request, spec v1alpha1.Spec,
	machine v1alpha1.Workspace, has, remake bool,
) (Placement, error) {
	workspace, _, err := h.provider.Create(ctx, name, spec)
	switch {
	case !remake && has && spec.FromSnapshot != "" && errors.Is(err, v1alpha1.ErrSnapshotNotFound):
		return h.made(ctx, name, req, machine, nil)
	case remake && errors.Is(err, v1alpha1.ErrConflict) && h.snapshots:
		return h.keep(ctx, name)
	case remake && errors.Is(err, v1alpha1.ErrConflict):
		// A provider that neither replaces the workload nor keeps a data volume in a snapshot cannot
		// move the Bot's data: the Bot runs on in its Machine, whose data is never deleted to resize it.
		placement, err := h.supervise(ctx, name, req)
		if err == nil && placement.State == Running {
			placement.Reason = "The runtime runs in the bot's machine of its earlier size: the workspace provider " +
				"neither replaces a machine's workload nor keeps its data in a snapshot, so its plan's new size waits."
		}
		return placement, err
	}

	return h.made(ctx, name, req, workspace, err)
}

// stays answers a stopped Machine that no start asked after its stop starts: Stopped, saying the start
// was refused where the word req holds is the one the host stopped it again for.
func (h *Host) stays(name v1alpha1.Name, req Request, machine v1alpha1.Workspace) Placement {
	placement := Placement{State: Stopped, StopReason: stopReasonOf(machine)}
	if word, has := h.refused[name]; has && word.Equal(req.StartAsked) && placement.StopReason == StopDiskFull {
		placement.StartRefused = startRefused
	}

	return placement
}

// startRefused is a Stopped Placement's StartRefused for a Machine started on a word and stopped again.
const startRefused = "The start asked for it was refused: its data volume is still full, so the machine was stopped again."

// stoppedAt is when machine stopped: the time its place gives for a stop of its own, and otherwise the
// time the host stopped it, or first saw it stopped, which is no earlier than the stop (bot ADR 0093).
func (h *Host) stoppedAt(machine v1alpha1.Workspace) time.Time {
	if machine.Status.StoppedByPlace() && !machine.Status.StoppedAt.IsZero() {
		return machine.Status.StoppedAt
	}
	at, has := h.stops[machine.Name]
	if !has {
		at = h.cfg.Now()
		h.stops[machine.Name] = at
	}

	return at
}

// start starts once the stopped Machine name of the Bot of req, whose start was asked after the
// Machine stopped, where the cap and the memory leave it room as they do a Bot that waits; until then
// it is Queued. A Machine that runs is supervised at once, so one whose data volume is still full is
// stopped again in the same pass and its Placement says so, and the next pass, the stop being later
// than the word, leaves it stopped.
func (h *Host) start(ctx context.Context, name v1alpha1.Name, req Request, waiting []Request, machines []v1alpha1.Workspace,
	moving map[v1alpha1.Name]bool,
) (Placement, error) {
	others := stoppedIn(machines, moving)
	delete(others, name)
	position, queue, admitted := h.admission(req, waiting, heldBy(machines, moving), others)
	if !admitted {
		return Placement{State: Queued, Position: position, Waiting: queue}, nil
	}
	workspace, err := h.provider.Start(ctx, name)
	if err != nil {
		return Placement{}, fmt.Errorf("start the Machine %s: %w", name, err)
	}
	delete(h.stops, name)
	delete(h.refused, name)
	h.started[name] = req.StartAsked
	if workspace.Status.Phase != v1alpha1.PhaseRunning {
		return Placement{State: Starting}, nil
	}

	return h.supervise(ctx, name, req)
}

// keep stops the Machine name and takes its data volume into its keep snapshot. The Machine is not
// deleted here: a later pass deletes it once the snapshot is ready (moveOn).
func (h *Host) keep(ctx context.Context, name v1alpha1.Name) (Placement, error) {
	if _, err := h.provider.Stop(ctx, name, stopGrace); err != nil {
		return Placement{}, fmt.Errorf("stop the Machine %s to keep its data: %w", name, err)
	}
	if _, _, err := h.provider.Snapshot(ctx, keepName(name), name); err != nil {
		// No snapshot keeps the data, so the Machine runs on at its earlier size, and a later pass tries
		// again: a Machine left stopped with no snapshot would read as stopped for a full data volume.
		if _, startErr := h.provider.Start(ctx, name); startErr != nil {
			return Placement{}, errors.Join(fmt.Errorf("keep the data of the Machine %s in a snapshot: %w", name, err),
				fmt.Errorf("start the Machine %s again: %w", name, startErr))
		}
		return Placement{}, fmt.Errorf("keep the data of the Machine %s in a snapshot: %w", name, err)
	}

	return Placement{State: Starting, Reason: movingReason}, nil
}

// moveOn carries the Machine name's data into a Machine of spec once its keep snapshot is ready: it
// deletes the stopped Machine, which has, and makes the new one from the snapshot, at the snapshot's
// disk (SNAP-2). A snapshot still being taken waits for a later pass. One that failed deletes nothing:
// the Machine is started again at its earlier size, the snapshot is dropped, and the pass fails, so a
// later pass keeps the data again.
func (h *Host) moveOn(ctx context.Context, name v1alpha1.Name, req Request, spec v1alpha1.Spec, keep v1alpha1.Snapshot, has bool,
) (Placement, error) {
	switch keep.Phase {
	case v1alpha1.SnapshotReady:
	case v1alpha1.SnapshotFailed:
		if has {
			if _, err := h.provider.Start(ctx, name); err != nil {
				return Placement{}, fmt.Errorf("start the Machine %s again, whose data could not be kept: %w", name, err)
			}
		}
		if err := h.provider.DeleteSnapshot(ctx, keep.Name); err != nil {
			return Placement{}, fmt.Errorf("delete the failed snapshot %s: %w", keep.Name, err)
		}
		return Placement{}, fmt.Errorf("the snapshot that keeps the data of the Machine %s failed, so the Machine runs on "+
			"at its earlier size and a later pass keeps its data again: %s", name, keep.Reason)
	default:
		return Placement{State: Starting, Reason: movingReason}, nil
	}
	if has {
		if err := h.provider.Delete(ctx, name); err != nil {
			return Placement{}, fmt.Errorf("delete the Machine %s, whose data the snapshot %s keeps: %w", name, keep.Name, err)
		}
		delete(h.next, name)
	}
	spec.FromSnapshot = keep.Name
	spec.Resources.DiskBytes = keep.DiskBytes
	workspace, _, err := h.provider.Create(ctx, name, spec)

	return h.made(ctx, name, req, workspace, err)
}

// keepName is the snapshot that keeps the data of the Machine name while it is made again.
func keepName(name v1alpha1.Name) v1alpha1.Name {
	return name + keepSuffix
}

// keepOf reads the keep snapshot of the Machine name, and answers false where there is none.
func (h *Host) keepOf(ctx context.Context, name v1alpha1.Name) (v1alpha1.Snapshot, bool, error) {
	if !h.snapshots {
		return v1alpha1.Snapshot{}, false, nil
	}
	snapshot, err := h.provider.GetSnapshot(ctx, keepName(name))
	switch {
	case errors.Is(err, v1alpha1.ErrNotFound), errors.Is(err, v1alpha1.ErrSnapshotNotFound):
		return v1alpha1.Snapshot{}, false, nil
	case err != nil:
		return v1alpha1.Snapshot{}, false, fmt.Errorf("read the snapshot %s: %w", keepName(name), err)
	}

	return snapshot, true, nil
}

// movingIn is the Bots' Machines of machines that the host stopped to keep their data while they move
// to a new size: a Machine stopped and not by its place whose keep snapshot is there. Each still holds
// its place among the Machines, which a Machine stopped for a full data volume does not.
func (h *Host) movingIn(ctx context.Context, machines []v1alpha1.Workspace) (map[v1alpha1.Name]bool, error) {
	out := map[v1alpha1.Name]bool{}
	for _, machine := range ours(machines) {
		if !stopped(machine) || machine.Status.StoppedByPlace() {
			continue
		}
		if _, kept, err := h.keepOf(ctx, machine.Name); err != nil || kept {
			if err != nil {
				return nil, err
			}
			out[machine.Name] = true
		}
	}

	return out, nil
}

// sizeFor is the size the Bot's Machine is made at for the size its plan asks, and why any of the plan's
// size waits. CPU and memory are the plan's. A disk is the plan's where the Machine has none yet or it
// is the one the Machine holds; a larger one is the plan's where the provider grows a data volume in
// place (LIFE-8), and a smaller one never is, since no provider shrinks a data volume and keeps its data
// and a snapshot restores only into a volume of its own size (SNAP-2). Where the disk waits, the
// Machine keeps the disk it holds, and the reason says why: for a smaller disk, whether the Bot's data
// fits in it, as the runtime's disk verb measures the volume (garam ADR-0318).
func (h *Host) sizeFor(ctx context.Context, name v1alpha1.Name, asked Size, machine v1alpha1.Workspace, has bool,
) (Size, string, error) {
	holds := machine.Spec.Resources.DiskBytes
	if !has || asked.DiskBytes == holds || (asked.DiskBytes > holds && h.growDisk) {
		return asked, "", nil
	}
	size := asked
	size.DiskBytes = holds
	if asked.DiskBytes > holds {
		return size, fmt.Sprintf("The bot's machine keeps its %d MiB disk: the workspace provider does not grow a disk "+
			"in place, so the plan's %d MiB waits.", holds>>20, asked.DiskBytes>>20), nil
	}
	if machine.Status.Phase != v1alpha1.PhaseRunning {
		return size, fmt.Sprintf("The bot's machine keeps its %d MiB disk: the plan's smaller %d MiB waits until the "+
			"bot's data can be measured.", holds>>20, asked.DiskBytes>>20), nil
	}
	usage, err := h.measure(ctx, name)
	if err != nil {
		return Size{}, "", err
	}
	used := usage.SizeBytes - min(usage.SizeBytes, usage.AvailableBytes)
	if used >= asked.DiskBytes {
		return size, fmt.Sprintf("The bot's machine keeps its %d MiB disk: the bot's data, %d MiB, does not fit in the "+
			"plan's %d MiB.", holds>>20, used>>20, asked.DiskBytes>>20), nil
	}

	return size, fmt.Sprintf("The bot's machine keeps its %d MiB disk: the bot's data, %d MiB, fits in the plan's "+
		"%d MiB, but no workspace provider moves a data volume into a smaller one and keeps its data.",
		holds>>20, used>>20, asked.DiskBytes>>20), nil
}

// made answers where the Bot of req is once its Machine was asked for: refused where the provider
// refuses the Machine, starting until it runs, and otherwise supervised.
func (h *Host) made(ctx context.Context, name v1alpha1.Name, req Request, workspace v1alpha1.Workspace, err error,
) (Placement, error) {
	switch {
	case errors.Is(err, v1alpha1.ErrInvalid), errors.Is(err, v1alpha1.ErrUnsupported):
		return Placement{State: Refused, Reason: "the workspace provider refused the Machine: " + err.Error()}, nil
	case errors.Is(err, v1alpha1.ErrDeleting):
		// The Machine of the earlier size is still being let go of; a later pass makes the new one.
		return Placement{State: Starting, Reason: "The bot's machine is being made again at its plan's new size."}, nil
	case err != nil:
		return Placement{}, fmt.Errorf("create the Machine %s: %w", name, err)
	}
	if workspace.Status.Phase != v1alpha1.PhaseRunning {
		return Placement{State: Starting}, nil
	}

	return h.supervise(ctx, name, req)
}

// resize moves the Bot of req from its Machine of another size to one of size, the size its plan now
// gives it as far as its provider can make it (garam ADR-0311, ADR-0318). The Bot keeps its place among
// the Machines, so only the memory counts: until the memory the hosts give the Machines holds the new
// size beside every other Machine, the Bot runs on in the Machine it has. The provider is asked first to
// replace the Machine's workload under the new size, which keeps its data volume (interface 3 LIFE-7);
// where it cannot, as a naru Machine cannot, the data volume is kept in a snapshot and the Machine made
// again from it.
func (h *Host) resize(
	ctx context.Context, name v1alpha1.Name, req Request, size Size, spec v1alpha1.Spec, machine v1alpha1.Workspace,
	held map[v1alpha1.Name]Size,
) (Placement, error) {
	var others uint64
	for other, size := range held {
		if other != name {
			others += size.MemoryBytes
		}
	}
	if others > h.cfg.MemoryBytes || size.MemoryBytes > h.cfg.MemoryBytes-others {
		placement, err := h.supervise(ctx, name, req)
		if err == nil && placement.State == Running {
			placement.Reason = fmt.Sprintf("The runtime runs in the bot's machine of its earlier size. A machine of its "+
				"plan's new size, %d MiB of memory, waits for the cluster's memory.", size.MemoryBytes>>20)
		}
		return placement, err
	}

	return h.apply(ctx, name, req, spec, machine, true, true)
}

// cannotHost says why the provider cannot host a Machine of size at all, and answers empty where it
// can. It is read at run time: what the provider reports now, and the cluster's own memory.
func (h *Host) cannotHost(ctx context.Context, size Size) (string, error) {
	capabilities, err := h.provider.Capabilities(ctx)
	if err != nil {
		return "", fmt.Errorf("read the workspace provider's capabilities: %w", err)
	}
	h.boundedRead = capabilities.BoundedRead
	h.growDisk = capabilities.GrowDisk
	h.snapshots = capabilities.Snapshot
	switch {
	case capabilities.HostTools:
		return "the workspace provider runs the host's own tools and takes no runtime image", nil
	case !capabilities.Egress:
		return "the workspace provider does not enforce a Machine's egress rules, and a bot's Machine may send " +
			"only where its rules say", nil
	case size.MemoryBytes > h.cfg.MemoryBytes:
		return fmt.Sprintf("a Machine of %d MiB of memory is more than the cluster's hosts give the Machines (%d MiB)",
			size.MemoryBytes>>20, h.cfg.MemoryBytes>>20), nil
	}

	return "", nil
}

// machineOf is the Machine name of machines.
func machineOf(machines []v1alpha1.Workspace, name v1alpha1.Name) (v1alpha1.Workspace, bool) {
	for _, machine := range machines {
		if machine.Name == name {
			return machine, true
		}
	}

	return v1alpha1.Workspace{}, false
}

// stopped reports whether machine is stopped or stopping, by its place or by the host.
func stopped(machine v1alpha1.Workspace) bool {
	return machine.Status.Phase == v1alpha1.PhaseStopped || machine.Status.Phase == v1alpha1.PhaseStopping
}

// stopReasonOf is why machine is stopped: the place's reason where its place stopped it, and otherwise
// the host's own, a full data volume.
func stopReasonOf(machine v1alpha1.Workspace) string {
	if machine.Status.StoppedByPlace() {
		return machine.Status.Reason
	}

	return StopDiskFull
}

// heldBy is the Bots' Machines of machines that are not stopped, by name, with the size each holds: a
// stopped Machine holds no memory, so it takes no place of the cap, but for one stopped while it moves to
// a new size, which moving names.
func heldBy(machines []v1alpha1.Workspace, moving map[v1alpha1.Name]bool) map[v1alpha1.Name]Size {
	held := map[v1alpha1.Name]Size{}
	for _, machine := range ours(machines) {
		if stopped(machine) && !moving[machine.Name] {
			continue
		}
		resources := machine.Spec.Resources
		held[machine.Name] = Size{CPU: resources.CPU, MemoryBytes: resources.MemoryBytes, DiskBytes: resources.DiskBytes}
	}

	return held
}

// stoppedIn is the names of the Bots' Machines of machines that are stopped and not moving.
func stoppedIn(machines []v1alpha1.Workspace, moving map[v1alpha1.Name]bool) map[v1alpha1.Name]bool {
	out := map[v1alpha1.Name]bool{}
	for _, machine := range ours(machines) {
		if stopped(machine) && !moving[machine.Name] {
			out[machine.Name] = true
		}
	}

	return out
}

// ours is the Machines of machines this host made for Bots.
func ours(machines []v1alpha1.Workspace) []v1alpha1.Workspace {
	return slices.DeleteFunc(slices.Clone(machines), func(machine v1alpha1.Workspace) bool {
		return !strings.HasPrefix(string(machine.Name), namePrefix)
	})
}

// admission walks the Bots that hold no Machine in the order they came, and admits each while the cap
// and the memory leave room, and no Bot jumps one before it that waits: it stops at the first that does
// not fit. A Bot whose Machine is stopped does not wait. It answers req's place among those that wait,
// how many wait, and whether req is admitted.
func (h *Host) admission(
	req Request, waiting []Request, held map[v1alpha1.Name]Size, stopped map[v1alpha1.Name]bool,
) (int, int, bool) {
	slots := h.cfg.Cap - len(held)
	memory := h.cfg.MemoryBytes
	for _, size := range held {
		memory -= min(memory, size.MemoryBytes)
	}
	pending := slices.DeleteFunc(slices.Clone(waiting), func(other Request) bool {
		_, has := held[NameOf(other.UID)]
		return has || stopped[NameOf(other.UID)] || other.Size.MemoryBytes > h.cfg.MemoryBytes
	})
	slices.SortStableFunc(pending, func(a, b Request) int {
		if c := a.Created.Compare(b.Created); c != 0 {
			return c
		}
		return strings.Compare(string(a.UID), string(b.UID))
	})
	admitted := 0
	for admitted < len(pending) && slots > 0 && pending[admitted].Size.MemoryBytes <= memory {
		slots--
		memory -= pending[admitted].Size.MemoryBytes
		admitted++
	}
	for i, other := range pending {
		if other.UID == req.UID {
			return i - admitted + 1, len(pending) - admitted, i < admitted
		}
	}

	return len(pending) + 1, len(pending) + 1 - admitted, false
}

// specOf is the Machine the Bot of req gets, machines being every Machine the provider holds. A Bot
// that reaches its model by its organization's key has its Machine bind the key's llm secret under a
// placeholder token of the Machine's own, its gateway hosts hold the model API's host, and its
// environment the engine's variables with the token put in (garam ADR-0312). The token is drawn at
// random once for a Machine, and read back from the Machine's binding of the same secret after that,
// so the spec of a Machine stays the one it was made with.
//
// The Machine is of size, and keeps the snapshot its data volume was made from, so that a Machine made
// again from its keep snapshot is asked for under the spec it was made with (garam ADR-0318).
func (h *Host) specOf(req Request, size Size, machines []v1alpha1.Workspace) (v1alpha1.Spec, error) {
	spec := v1alpha1.Spec{
		Image:     h.cfg.Image,
		Resources: v1alpha1.Resources{CPU: size.CPU, MemoryBytes: size.MemoryBytes, DiskBytes: size.DiskBytes},
		Egress:    slices.Clone(h.cfg.Egress),
	}
	if machine, has := machineOf(machines, NameOf(req.UID)); has {
		spec.FromSnapshot = machine.Spec.FromSnapshot
	}
	if req.Model == nil {
		return spec, nil
	}
	token, err := placeholderOf(machines, NameOf(req.UID), req.Model.Binding)
	if err != nil {
		return v1alpha1.Spec{}, err
	}
	spec.SecretBindings = []v1alpha1.SecretBinding{{Placeholder: token, Secret: req.Model.Binding}}
	spec.GatewayHosts = []string{req.Model.Host}
	spec.Env = maps.Clone(req.Model.Env)
	for variable, value := range spec.Env {
		spec.Env[variable] = strings.ReplaceAll(value, TokenVariable, token)
	}

	return spec, nil
}

// placeholderOf is the placeholder token the Machine name binds secret under: the one its spec holds,
// and a new one drawn at random where it binds none.
func placeholderOf(machines []v1alpha1.Workspace, name v1alpha1.Name, secret string) (string, error) {
	if machine, has := machineOf(machines, name); has {
		for _, binding := range machine.Spec.SecretBindings {
			if binding.Secret == secret {
				return binding.Placeholder, nil
			}
		}
	}
	random := make([]byte, 32)
	if _, err := rand.Read(random); err != nil {
		return "", fmt.Errorf("draw the Machine %s's model token: %w", name, err)
	}

	return placeholderPrefix + hex.EncodeToString(random), nil
}

// supervise measures the running Machine's data volume and stops the Machine where it is full, and
// otherwise writes the Bot file and the Bot's credentials into it and keeps the runtime's process
// running in it. A process session ends at its bound or when the runtime exits, and the next pass starts
// the next one, so the runtime is restarted once a pass at most. The credentials are written each pass,
// so the runtime reads the one the caller renewed before the last expires (operator ADR 0110).
func (h *Host) supervise(ctx context.Context, name v1alpha1.Name, req Request) (Placement, error) {
	usage, err := h.measure(ctx, name)
	if err != nil {
		return Placement{}, err
	}
	word, started := h.started[name]
	delete(h.started, name)
	if usage.Full() {
		if _, err := h.provider.Stop(ctx, name, stopGrace); err != nil {
			return Placement{}, fmt.Errorf("stop the Machine %s, whose data volume is full: %w", name, err)
		}
		h.stops[name] = h.cfg.Now()
		placement := Placement{State: Stopped, StopReason: StopDiskFull, Freed: true}
		if started {
			h.refused[name] = word
			placement.StartRefused = startRefused
		}
		return placement, nil
	}
	if err := h.provider.WriteFile(ctx, name, botFilePath, req.BotFile); err != nil {
		return Placement{}, fmt.Errorf("write the Bot file into the Machine %s: %w", name, err)
	}
	command := append(slices.Clone(h.cfg.Command), "--bot-file", botFilePath, "--inbox-dir", inboxDir)
	if req.Credentials != nil && h.cfg.ConnectorURL != "" {
		if err := h.writeCredentials(ctx, name, *req.Credentials); err != nil {
			return Placement{}, err
		}
		command = append(command, "--connector-url", h.cfg.ConnectorURL, "--connector-trust-file", trustPath,
			"--credential-file", credentialPath)
	}
	reason, first := "", h.next[name]
	for n := first; n < first+maxSessions; n++ {
		process, err := h.provider.StartProcess(ctx, name, "run-"+strconv.Itoa(n), command, processBound)
		if err != nil {
			return Placement{}, fmt.Errorf("start the runtime in the Machine %s: %w", name, err)
		}
		if process.Running {
			h.next[name] = n
			return Placement{State: Running, Availability: h.availability(ctx, name)}, nil
		}
		// A session the Machine API answers as ended is one an earlier pass started: the next number
		// names the session that runs the runtime again.
		reason = describeEnd(process)
	}
	h.next[name] = first + maxSessions

	return Placement{State: Starting, Reason: reason}, nil
}

// writeCredentials writes the Bot's credential and the connector's trust into the Machine, off its data
// volume. The error names the file, never its content.
func (h *Host) writeCredentials(ctx context.Context, name v1alpha1.Name, credentials Credentials) error {
	if err := h.provider.WriteFile(ctx, name, trustPath, credentials.Trust); err != nil {
		return fmt.Errorf("write the connector's trust into the Machine %s: %w", name, err)
	}
	if err := h.provider.WriteFile(ctx, name, credentialPath, credentials.Token); err != nil {
		return fmt.Errorf("write the Bot's credential into the Machine %s: %w", name, err)
	}
	return nil
}

// runtimeStatus is what of the runtime's status file the host reads.
type runtimeStatus struct {
	State        string    `json:"state"`
	Heartbeat    time.Time `json:"heartbeat"`
	Availability struct {
		Available bool   `json:"available"`
		Reason    string `json:"reason"`
	} `json:"availability"`
}

// availability reads what the runtime in the Machine last said of whether the Bot can take a message,
// with a read bounded by the provider (READ-1), and answers nil where the provider reads no file bounded,
// the file is not there, is past its bound or unreadable, or its heartbeat is not fresh: the host then
// says nothing of the Bot's availability. It answers nil too for a reason that is not one of
// runtimeReasons, or that does not agree with whether the Bot is available: the host does not take the
// Machine's word for a reason it does not know.
func (h *Host) availability(ctx context.Context, name v1alpha1.Name) *Availability {
	if !h.boundedRead {
		return nil
	}
	read, err := h.provider.ReadFileBounded(ctx, name, statusPath, statusBound)
	if err != nil {
		return nil
	}
	var status runtimeStatus
	if json.Unmarshal(read, &status) != nil || status.State != runtimeRunning ||
		h.cfg.Now().Sub(status.Heartbeat) > statusFresh || !runtimeReasons[status.Availability.Reason] ||
		status.Availability.Available != (status.Availability.Reason == reasonAvailable) {
		return nil
	}
	return &Availability{Available: status.Availability.Available, Reason: status.Availability.Reason}
}

// measure runs the runtime's disk verb in the Machine, on its data volume.
func (h *Host) measure(ctx context.Context, name v1alpha1.Name) (diskusage.Usage, error) {
	result, err := h.provider.Exec(ctx, name, v1alpha1.ExecRequest{
		Command: []string{h.cfg.Command[0], diskusage.Command, v1alpha1.DataPath}, Timeout: diskBound,
	})
	if err != nil {
		return diskusage.Usage{}, fmt.Errorf("measure the data volume of the Machine %s: %w", name, err)
	}
	if result.ExitCode != 0 {
		return diskusage.Usage{}, fmt.Errorf("measure the data volume of the Machine %s: the runtime exited %d: %s",
			name, result.ExitCode, strings.TrimSpace(string(result.Stderr)))
	}
	usage, err := diskusage.Parse(result.Stdout)
	if err != nil {
		return diskusage.Usage{}, fmt.Errorf("measure the data volume of the Machine %s: %w", name, err)
	}

	return usage, nil
}

// describeEnd words how a process session ended.
func describeEnd(process naruworkspace.Process) string {
	if process.Reason != "" {
		return "the runtime's process ended: " + process.Reason
	}

	return fmt.Sprintf("the runtime's process exited with code %d", process.ExitCode)
}

// Sweep deletes the Machine of each Bot that no longer exists, and the snapshot that kept its data where
// it was moving to a new size: live holds the UID of every Bot the
// cluster knows, in any namespace, so one whose namespace is not claimed keeps its Machine and its disk.
// It answers whether it deleted any, which frees a place a queued Bot may take.
func (h *Host) Sweep(ctx context.Context, live map[types.UID]bool) (bool, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	capabilities, err := h.provider.Capabilities(ctx)
	if err != nil {
		return false, fmt.Errorf("read the workspace provider's capabilities: %w", err)
	}
	h.snapshots = capabilities.Snapshot
	machines, err := h.provider.List(ctx)
	if err != nil {
		return false, fmt.Errorf("list the Machines: %w", err)
	}
	freed := false
	for _, machine := range ours(machines) {
		name := machine.Name
		if live[types.UID(strings.TrimPrefix(string(name), namePrefix))] {
			continue
		}
		if err := h.provider.Delete(ctx, name); err != nil {
			return freed, fmt.Errorf("delete the Machine %s: %w", name, err)
		}
		if h.snapshots {
			if err := h.provider.DeleteSnapshot(ctx, keepName(name)); err != nil {
				return freed, fmt.Errorf("delete the snapshot %s: %w", keepName(name), err)
			}
		}
		delete(h.next, name)
		delete(h.stops, name)
		delete(h.started, name)
		delete(h.refused, name)
		freed = true
	}

	return freed, nil
}
