package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/internal/pcdisk"
	"github.com/garamsh/garam/bot/internal/pcmemory"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

const (
	// cgroupRoot is where the unified control group hierarchy is.
	cgroupRoot = "/sys/fs/cgroup"
	// sliceWeight is the Bots' CPU weight, against the 100 of the app and
	// the person's own programs.
	sliceWeight = 30
	// sliceMargin is what a ceiling below what the Bots use is set above
	// their use, so that setting it ends none of them.
	sliceMargin = 256 << 20
	// sliceRound is how often the ceiling of all Bots is brought down.
	sliceRound = 30 * time.Second
	// roomSocket is the name, in the sandbox's runtime folder, of the socket
	// runners ask for room on.
	roomSocket = "room.sock"
	// limitsWait is how long one call of the service manager may take.
	limitsWait = 10 * time.Second
	// limitsStart is how long all the calls of the daemon's start may take
	// together: its unit has 30 seconds to start in.
	limitsStart = 15 * time.Second
	// botsSlice is the slice the package's runner units stand under. The
	// daemon sets no property of another, which is not the Bots' alone.
	botsSlice = "garam-bots.slice"
	// memoryFile is the name, in the state folder, of the limit of all
	// Bots the owner set.
	memoryFile = "bots-memory"
)

// unheldWhy is why this PC does not let garam limit what Bots use, with
// the reason the API names it by (PLACE-3).
type unheldWhy struct {
	reason string
	err    error
}

func (e *unheldWhy) Error() string { return e.err.Error() }

func (e *unheldWhy) Unwrap() error { return e.err }

// unlimitedReason is the reason err names, or that the system refused.
func unlimitedReason(err error) string {
	var why *unheldWhy
	if errors.As(err, &why) {
		return why.reason
	}

	return v1alpha1.UnlimitedRefused
}

// pcLimits holds the Bots of this PC to its limits (garam ADR-0469), with
// no root: the daemon sets the properties of their units and of the slice
// those stand under on the person's service manager.
type pcLimits struct {
	// memory and cpus are the PC's, most what all Bots can be given of the
	// memory, and all the limit of all Bots.
	memory, most uint64
	cpus         int
	all          atomic.Uint64
	// around tells what is left of the PC around a Linux of garam's own.
	around pcmemory.Told
	// file keeps the limit the owner set, none where empty.
	file string
	// unit is the template of the runners' units, slice the slice they
	// stand under, and manager the control group of the service manager.
	unit, slice, manager string
	// cgroups is cgroupRoot, and meminfo /proc/meminfo, but for a test's.
	cgroups, meminfo string
	log              *slog.Logger

	mu sync.Mutex
	// set is the ceiling of all Bots as last set, 0 before.
	set uint64
	// raise is true from a limit the owner set until a ceiling was: only
	// then does one that stands go up.
	raise bool
	// setting orders the owner's changes.
	setting sync.Mutex

	// sliceWhy is why all Bots together have no ceiling, empty where they
	// have one.
	sliceWhy string
	// heldMu is apart from mu, which is held across calls of the manager.
	heldMu sync.Mutex
	// unheld is why each unit that could not be held has no limit.
	unheld map[string]error
}

// limitSettings are what the person set of the limits.
type limitSettings struct {
	// file keeps the limit of all Bots, slice names the slice theirs
	// stands under, and runtime is where the service manager reads units
	// that last until it ends. Each may be empty.
	file, slice, runtime string
}

// pcSize is the memory and the CPUs of a PC. most is what of the memory
// this Linux has, which is less than the PC's where the Linux is garam's
// own, and around tells there what is left of the PC's.
type pcSize struct {
	memory, most uint64
	cpus         int
	around       pcmemory.Told
}

// limitsOf is what holds the Bots whose runners are instances of unit, on a
// PC of size. Its error says why this PC does not let garam limit what Bots
// use, which in a Linux of garam's own is also that all Bots together have no
// ceiling. It takes no longer than within.
func limitsOf(ctx context.Context, within time.Duration, unit, cgroups string, size pcSize, own limitSettings, log *slog.Logger) (*pcLimits, error) {
	ctx, cancel := context.WithTimeout(ctx, within)
	defer cancel()
	if unit == "" {
		return nil, &unheldWhy{v1alpha1.UnlimitedNoRunnerUnit, errors.New("a bot's work runs in the daemon's own unit and none of its own")}
	}
	instance := strings.Replace(unit, "@", "@limits", 1)
	delegate, err := property(ctx, "Delegate", instance)
	if err != nil {
		return nil, err
	}
	if delegate != "yes" {
		return nil, &unheldWhy{v1alpha1.UnlimitedNotDelegated, fmt.Errorf("the unit %s is not delegated", unit)}
	}
	wanted := slicedUnder(own.slice, log)
	if err := placeUnder(ctx, own.runtime, unit, wanted); err != nil {
		log.Warn("the bots' units are not put under the slice named", "slice", own.slice, "error", err)
	}
	slice, err := property(ctx, "Slice", instance)
	if err != nil {
		return nil, err
	}
	manager, err := property(ctx, "ControlGroup")
	if err != nil {
		return nil, err
	}
	controllers, err := os.ReadFile(filepath.Join(cgroups, manager, "cgroup.controllers")) //nolint:gosec // the kernel's file of the manager's group
	if err != nil {
		return nil, fmt.Errorf("the service manager's control group: %w", err)
	}
	if !slices.Contains(strings.Fields(string(controllers)), "memory") {
		return nil, &unheldWhy{v1alpha1.UnlimitedNoMemoryController, errors.New("the service manager is given no memory controller")}
	}
	l := &pcLimits{
		memory: size.memory, most: size.most, cpus: size.cpus, around: size.around, file: own.file,
		unit: unit, slice: slice, manager: manager, cgroups: cgroups, meminfo: meminfoFile, log: log,
	}
	l.all.Store(min(size.memory/2, size.most))
	if kept, err := keptLimit(own.file); err != nil {
		log.Warn("the limit of all bots that was set is not read", "error", err)
	} else if kept > 0 {
		least, most := l.bounds()
		l.all.Store(min(max(kept, least), most))
		l.raise = true
	}
	if slice != wanted {
		l.sliceWhy = fmt.Sprintf("the bots' units stand under %q and not %s, so all bots together have no limit", slice, wanted)
		if size.around.Set() {
			return nil, &unheldWhy{v1alpha1.UnlimitedNotInBotsSlice, errors.New(l.sliceWhy)}
		}
		log.Warn(l.sliceWhy)
		return l, nil
	}
	if err := l.holdSlice(ctx); err != nil {
		return nil, err
	}

	return l, nil
}

// serveRoom serves the wait for room of the Bots at path until ctx ends
// (garam ADR-0469 decision 8).
func (l *pcLimits) serveRoom(ctx context.Context, path string) error {
	read := hostworkspace.RoomReadings{Used: l.used(ctx), Available: l.available, Refuses: diskRefuses(pcdisk.FromEnvironment())}

	return hostworkspace.NewRoom(l.current, read, l.log).Serve(ctx, path)
}

// diskKept is the room the PC around a Linux of garam's own keeps free, below which no command starts (garam
// ADR-0477 decision 35).
const diskKept = 10 << 30

// diskRefuses is why the disk of the PC around lets no command start. nil is a PC that runs its bots itself. A
// disk that is not told refuses none: the PC stops the bots by itself before a write can fail.
func diskRefuses(around pcdisk.Told) func() string {
	if !around.Set() {
		return nil
	}

	return func() string {
		disk, err := around.Read()
		if err != nil || disk.Free >= diskKept {
			return ""
		}

		return "this computer's disk is low on room, and no command starts until the person frees some"
	}
}

// diskLook is how often it is read whether the PC has the bots stopped.
const diskLook = time.Second

// followDisk holds every bot stopped while the PC around says that its disk is full, from its first read,
// which is made before followDisk returns, until ctx ends. A disk that is not told changes nothing.
func followDisk(ctx context.Context, around pcdisk.Told, look time.Duration, hold func(bool)) {
	if !around.Set() {
		return
	}
	read := func() {
		if disk, err := around.Read(); err == nil {
			hold(disk.Full)
		}
	}
	read()
	go func() {
		ticker := time.NewTicker(look)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				read()
			}
		}
	}()
}

// used reads what all Bots use: their slice's memory but for the files it
// holds that the kernel gives back first. Without a slice of the Bots'
// own, none is read.
func (l *pcLimits) used(ctx context.Context) func() (uint64, error) {
	var mu sync.Mutex
	group := ""

	return func() (uint64, error) {
		if l.sliceWhy != "" {
			return 0, nil
		}
		mu.Lock()
		defer mu.Unlock()
		if group == "" {
			found, err := property(ctx, "ControlGroup", l.slice)
			// Empty, nothing stands under the slice yet.
			if err != nil || found == "" {
				return 0, err
			}
			group = filepath.Join(l.cgroups, found)
		}
		current, err := groupValue(filepath.Join(group, "memory.current"))
		if err != nil {
			return 0, err
		}
		cold, err := namedValue(filepath.Join(group, "memory.stat"), "inactive_file", 1)
		if errors.Is(err, fs.ErrNotExist) {
			return current, nil
		}

		return current - min(cold, current), err
	}
}

// available is what the PC can still give out. In a Linux of garam's own
// that is the less of what the Linux and the PC around it can, and the
// Linux's alone while the PC does not tell.
func (l *pcLimits) available() (uint64, error) {
	left, err := namedValue(l.meminfo, "MemAvailable:", 1<<10)
	if err != nil || !l.around.Set() {
		return left, err
	}
	if pc, err := l.around.Now(); err == nil {
		left = min(left, pc.Available)
	}

	return left, nil
}

// namedValue is the number after name on the line of file that begins with
// it, times unit.
func namedValue(file, name string, unit uint64) (uint64, error) {
	raw, err := os.ReadFile(file) //nolint:gosec // the kernel's files
	if err != nil {
		return 0, err
	}
	for line := range strings.Lines(string(raw)) {
		if fields := strings.Fields(line); len(fields) >= 2 && fields[0] == name {
			n, err := strconv.ParseUint(fields[1], 10, 64)
			return n * unit, err
		}
	}

	return 0, fmt.Errorf("%s names no %s", file, name)
}

// limitBots sets cfg to hold the Bots to this PC's numbers, or to say why
// it does not. Its error is of a Linux of garam's own whose PC does not
// tell its memory: the service manager starts the daemon again.
func limitBots(ctx context.Context, cfg daemonConfig) (daemonConfig, error) {
	if cfg.options.Kind != v1alpha1.PlacePC || cfg.sandbox.off {
		return cfg, nil
	}
	around := pcmemory.FromEnvironment()
	cfg.sandbox.limitsRequired = around.Set()
	size, err := sizeOf(ctx, around, meminfoFile)
	if err != nil && around.Set() {
		return cfg, err
	}
	if err == nil {
		cfg.sandbox.limits, err = limitsOf(ctx, limitsStart, cfg.sandbox.runnerUnit, cgroupRoot, size, limitSettings{
			file:    filepath.Join(cfg.options.StateDir, memoryFile),
			slice:   cfg.botsSlice,
			runtime: os.Getenv("XDG_RUNTIME_DIR"),
		}, cfg.options.Logger)
	}
	if err != nil {
		cfg.options.Logger.Warn("the bots run with no limit on their memory and CPU", "error", err)
		cfg.sandbox.unlimited, cfg.sandbox.unlimitedReason = err.Error(), unlimitedReason(err)
	}

	return cfg, nil
}

// limitedStart is start with the unit held once it started, so that a
// restart has ended the unit of before. One that cannot be held runs all
// the same, unless it must be.
func limitedStart(start func(context.Context, string) error, hold func(context.Context, string) error, must bool, log *slog.Logger) func(context.Context, string) error {
	return func(ctx context.Context, id string) error {
		if err := start(ctx, id); err != nil {
			return err
		}
		if err := hold(ctx, id); err != nil {
			if must {
				return err
			}
			log.Warn("a unit has no limit", "error", err)
		}

		return nil
	}
}

const meminfoFile = "/proc/meminfo"

// pcTells is how long the daemon's start waits for the PC around it to
// tell its memory.
const pcTells = 10 * time.Second

// sizeOf is the PC's memory and CPUs: those of the PC around, where it is
// Set, or else of this Linux, which meminfo tells.
func sizeOf(ctx context.Context, around pcmemory.Told, meminfo string) (pcSize, error) {
	own, err := namedValue(meminfo, "MemTotal:", 1<<10)
	size := pcSize{memory: own, most: own, cpus: runtime.NumCPU(), around: around}
	if err != nil || !around.Set() {
		return size, err
	}
	ctx, cancel := context.WithTimeout(ctx, pcTells)
	defer cancel()
	pc, err := around.Wait(ctx)
	size.memory, size.most = pc.Total, min(own, pc.Total)

	return size, err
}

// why says what runs with no limit, and which of the API's reasons that is.
// Both are empty where all of it has one.
func (l *pcLimits) why() (string, string) {
	l.heldMu.Lock()
	defer l.heldMu.Unlock()
	whys, reason := []string{}, ""
	if l.sliceWhy != "" {
		whys, reason = append(whys, l.sliceWhy), v1alpha1.UnlimitedNotInBotsSlice
	}
	if ids := slices.Sorted(maps.Keys(l.unheld)); len(ids) > 0 {
		whys = append(whys, fmt.Sprintf("%d units of bots have no limit: %v", len(ids), l.unheld[ids[0]]))
		// A unit with no limit of its own matters more than the slice.
		reason = v1alpha1.UnlimitedRefused
	}

	return strings.Join(whys, "; "), reason
}

// held keeps whether the unit of the runner id is held, and answers err.
func (l *pcLimits) held(id string, err error) error {
	l.heldMu.Lock()
	defer l.heldMu.Unlock()
	if err == nil {
		delete(l.unheld, id)
		return nil
	}
	if l.unheld == nil {
		l.unheld = map[string]error{}
	}
	l.unheld[id] = err

	return err
}

// holdUnit holds the unit of the runner id to bound.
func (l *pcLimits) holdUnit(ctx context.Context, id string, bound hostworkspace.Bound) error {
	properties := []string{
		"MemoryMax=" + strconv.FormatUint(bound.Memory, 10),
		"MemorySwapMax=0",
		"CPUQuota=" + strconv.Itoa(bound.CPUs*100) + "%",
	}
	if bound.Weight != 0 {
		properties = append(properties, "CPUWeight="+strconv.Itoa(bound.Weight))
	}

	return l.held(id, l.setProperty(ctx, strings.Replace(l.unit, "@", "@"+id, 1), properties...))
}

// holdBrowser holds the unit of the browser's runner id.
func (l *pcLimits) holdBrowser(ctx context.Context, id string) error {
	return l.held(id, l.setProperty(ctx, strings.Replace(l.unit, "@", "@"+id, 1),
		"MemoryMax="+strconv.FormatUint(min(hostworkspace.BrowserMemory, l.current().All), 10),
		"MemorySwapMax=0",
	))
}

// holdSlice brings the ceiling of all Bots as near their limit as it can
// without ending what runs. A unit with no limit of its own is one of
// before, which runs to its end with none: while one does, the slice has
// none either. A first ceiling below what is in use is set above the use,
// and one that stands is raised only by a limit the owner set.
func (l *pcLimits) holdSlice(ctx context.Context) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	group, err := property(ctx, "ControlGroup", l.slice)
	if err != nil {
		return err
	}
	all := l.current().All
	ceiling := all
	// An empty group is a slice that nothing stands under yet.
	if group != "" {
		old, err := unlimitedUnit(filepath.Join(l.cgroups, group))
		if err != nil {
			return err
		}
		if old {
			return nil
		}
		used, err := groupValue(filepath.Join(l.cgroups, group, "memory.current"))
		if err != nil {
			return err
		}
		if used+sliceMargin > ceiling {
			ceiling = used + sliceMargin
		}
		standing, err := groupLimit(filepath.Join(l.cgroups, group, "memory.max"))
		if err != nil {
			return err
		}
		if standing > 0 && l.raise {
			ceiling = min(ceiling, max(standing, all))
		} else if standing > 0 {
			ceiling = min(ceiling, standing)
		}
	}
	if ceiling == l.set {
		l.raise = false
		return nil
	}
	if err := l.setProperty(ctx, l.slice,
		"MemoryMax="+strconv.FormatUint(ceiling, 10),
		"MemorySwapMax=0",
		"CPUWeight="+strconv.Itoa(sliceWeight),
	); err != nil {
		return err
	}
	l.set, l.raise = ceiling, false

	return nil
}

// follow brings the ceiling down as the Bots' use falls and units of before
// end, until ctx ends.
func (l *pcLimits) follow(ctx context.Context) {
	ticker := time.NewTicker(sliceRound)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := l.holdSlice(ctx); err != nil && ctx.Err() == nil {
				l.log.Warn("the limit of all bots is not set", "error", err)
			}
		}
	}
}

// unlimitedUnit reports whether a running service below the slice's group at
// dir has no memory limit.
func unlimitedUnit(dir string) (bool, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasSuffix(entry.Name(), ".service") {
			continue
		}
		unit := filepath.Join(dir, entry.Name())
		events, err := os.ReadFile(filepath.Join(unit, "cgroup.events")) //nolint:gosec // the kernel's file of a unit's group
		if errors.Is(err, fs.ErrNotExist) || err == nil && !bytes.Contains(events, []byte("populated 1")) {
			continue
		}
		if err != nil {
			return false, err
		}
		limit, err := os.ReadFile(filepath.Join(unit, "memory.max")) //nolint:gosec // the kernel's file of a unit's group
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return false, err
		}
		if strings.TrimSpace(string(limit)) == "max" {
			return true, nil
		}
	}

	return false, nil
}

// groupLimit is the limit a control group's file holds, 0 where it holds
// none.
func groupLimit(file string) (uint64, error) {
	raw, err := os.ReadFile(file) //nolint:gosec // the kernel's file of the slice's group
	if errors.Is(err, fs.ErrNotExist) || err == nil && strings.TrimSpace(string(raw)) == "max" {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}

	return strconv.ParseUint(strings.TrimSpace(string(raw)), 10, 64)
}

// groupValue is the number a control group's file holds, 0 where there is
// no such file.
func groupValue(file string) (uint64, error) {
	raw, err := os.ReadFile(file) //nolint:gosec // the kernel's file of the slice's group
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}

	return strconv.ParseUint(strings.TrimSpace(string(raw)), 10, 64)
}

// property is a property of the unit, or of the service manager with none
// named.
func property(ctx context.Context, name string, unit ...string) (string, error) {
	args := []string{"--user", "show", "--property=" + name, "--value"}
	if len(unit) > 0 {
		args = append(append(args, "--"), unit...)
	}
	out, err := systemctl(ctx, args...)

	return strings.TrimSpace(out), err
}

// setProperty sets the properties of a unit until the person's service
// manager ends, started or not.
func (l *pcLimits) setProperty(ctx context.Context, unit string, properties ...string) error {
	_, err := systemctl(ctx, append([]string{"--user", "set-property", "--runtime", "--", unit}, properties...)...)

	return err
}

func systemctl(ctx context.Context, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, limitsWait)
	defer cancel()
	cmd := exec.CommandContext(ctx, "systemctl", args...) //nolint:gosec // the unit is the daemon's flag's
	// A child of it that outlives it keeps its output open.
	cmd.WaitDelay = time.Second
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("systemctl %s: %w: %s", strings.Join(args, " "), err, bytes.TrimSpace(stderr.Bytes()))
	}

	return string(out), nil
}

// current are the PC's limits as they are now.
func (l *pcLimits) current() hostworkspace.Limits {
	return hostworkspace.PCLimitsOf(l.memory, l.cpus, l.all.Load())
}

// bounds are the least and the most the limit of all Bots is set to.
func (l *pcLimits) bounds() (uint64, uint64) {
	return min(hostworkspace.LeastAll, l.memory/2, l.most), l.most
}

// BotsMemory is the limit of all Bots, nil where they have none together.
func (l *pcLimits) BotsMemory() *v1alpha1.BotsMemory {
	if l.sliceWhy != "" {
		return nil
	}
	least, most := l.bounds()

	return &v1alpha1.BotsMemory{
		LimitBytes: l.all.Load(), DefaultBytes: l.memory / 2,
		MinBytes: least, MaxBytes: most,
	}
}

// SetBotsMemory sets the limit of all Bots to limit bytes, within its
// bounds, 0 being the PC's own number again. One the service manager does
// not take, or that cannot be kept, changes nothing.
func (l *pcLimits) SetBotsMemory(ctx context.Context, limit uint64) error {
	l.setting.Lock()
	defer l.setting.Unlock()
	before := l.all.Load()
	next := limit
	if limit == 0 {
		next = l.memory / 2
	}
	apply := func(all uint64) error {
		l.mu.Lock()
		l.all.Store(all)
		l.raise = true
		l.mu.Unlock()

		return l.holdSlice(ctx)
	}
	err := apply(next)
	if err == nil {
		err = keepLimit(l.file, limit)
	}
	if err != nil {
		return errors.Join(err, apply(before))
	}

	return nil
}

// keptLimit is the limit file holds, 0 where there is none.
func keptLimit(file string) (uint64, error) {
	if file == "" {
		return 0, nil
	}
	value, err := groupValue(file)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", file, err)
	}

	return value, nil
}

// keepLimit writes limit to file, which it removes for 0.
func keepLimit(file string, limit uint64) error {
	if file == "" {
		return nil
	}
	if limit == 0 {
		if err := os.Remove(file); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}

		return nil
	}
	next := file + ".new"
	if err := os.WriteFile(next, []byte(strconv.FormatUint(limit, 10)+"\n"), 0o600); err != nil {
		return err
	}

	return os.Rename(next, file)
}
