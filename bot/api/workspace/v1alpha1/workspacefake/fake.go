// Package workspacefake is the in-memory implementation of the workspace provider interface,
// v1alpha1: the reference implementation the conformance suite runs against while the version is
// below v1. It runs no image, and with Capabilities.HostTools it takes a spec that names none. Its workspaces behave as the conformance image that
// ../conformance.md describes: Exec runs `true`, `false`, `cat` and `connect`, and every port of a
// spec echoes what it is sent. It has no network, so `connect` opens to a spec port on the loopback
// alone, whatever its capabilities, or, given a path, to the Unix socket the caller listens on at the
// host path one of the spec's SocketDirs shows there.
package workspacefake

import (
	"context"
	"fmt"
	"io"
	"maps"
	"net"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// Provider is an in-memory v1alpha1.Provider for one caller.
type Provider struct {
	caps v1alpha1.Capabilities

	mu         sync.Mutex
	workspaces map[v1alpha1.Name]*workspace
	snapshots  map[v1alpha1.Name]*snapshot
}

type workspace struct {
	spec  v1alpha1.Spec
	phase v1alpha1.Phase
	// reason is why its place stopped it and stoppedAt when, set by StopByPlace and cleared by a
	// Start.
	reason    string
	stoppedAt time.Time
	files     map[string][]byte
}

type snapshot struct {
	of        v1alpha1.Name
	diskBytes uint64
	files     map[string][]byte
}

var _ v1alpha1.Provider = (*Provider)(nil)

// ReadFileBounded returns the file at file where it is at most limit bytes (READ-1). The fake holds
// no link, so the bound alone is its own. It answers ErrUnsupported without Capabilities.BoundedRead,
// the answer a caller that did not read the capability gets.
func (p *Provider) ReadFileBounded(ctx context.Context, name v1alpha1.Name, file string, limit int64) ([]byte, error) {
	if !p.caps.BoundedRead {
		return nil, fmt.Errorf("%w: a bounded read", v1alpha1.ErrUnsupported)
	}
	if limit <= 0 {
		return nil, fmt.Errorf("%w: a read's limit is above zero", v1alpha1.ErrInvalid)
	}
	content, err := p.ReadFile(ctx, name, file)
	if err != nil {
		return nil, err
	}
	if int64(len(content)) > limit {
		return nil, fmt.Errorf("%w: %s is %d bytes, past %d", v1alpha1.ErrFileTooLarge, file, len(content), limit)
	}

	return content, nil
}

// New returns an empty Provider offering caps.
func New(caps v1alpha1.Capabilities) *Provider {
	return &Provider{
		caps:       caps,
		workspaces: map[v1alpha1.Name]*workspace{},
		snapshots:  map[v1alpha1.Name]*snapshot{},
	}
}

// Capabilities returns what New was given.
func (p *Provider) Capabilities(context.Context) (v1alpha1.Capabilities, error) {
	return p.caps, nil
}

// Create makes a running workspace at once.
func (p *Provider) Create(_ context.Context, name v1alpha1.Name, spec v1alpha1.Spec) (v1alpha1.Workspace, bool, error) {
	if _, err := v1alpha1.ParseName(string(name)); err != nil {
		return v1alpha1.Workspace{}, false, err
	}
	check := spec.Check
	if p.caps.HostTools {
		check = spec.CheckHost
	}
	if err := check(); err != nil {
		return v1alpha1.Workspace{}, false, err
	}
	if len(spec.Egress) > 0 && !p.caps.Egress {
		return v1alpha1.Workspace{}, false, fmt.Errorf("%w: egress rules", v1alpha1.ErrUnsupported)
	}
	if len(spec.Labels) > 0 && !p.caps.Labels {
		return v1alpha1.Workspace{}, false, fmt.Errorf("%w: labels", v1alpha1.ErrUnsupported)
	}
	if len(spec.GatewayHosts) > 0 && !p.caps.GatewayHosts {
		return v1alpha1.Workspace{}, false, fmt.Errorf("%w: gateway hosts", v1alpha1.ErrUnsupported)
	}
	if len(spec.SecretBindings) > 0 && !p.caps.SecretBindings {
		return v1alpha1.Workspace{}, false, fmt.Errorf("%w: secret bindings", v1alpha1.ErrUnsupported)
	}
	if len(spec.SocketDirs) > 0 && !p.caps.Sockets {
		return v1alpha1.Workspace{}, false, fmt.Errorf("%w: socket directories", v1alpha1.ErrUnsupported)
	}
	if spec.FromSnapshot != "" && !p.caps.Snapshot {
		return v1alpha1.Workspace{}, false, fmt.Errorf("%w: restore", v1alpha1.ErrUnsupported)
	}

	if spec.HomeOf != "" && !p.caps.SharedHome {
		return v1alpha1.Workspace{}, false, fmt.Errorf("%w: a shared data volume", v1alpha1.ErrUnsupported)
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	if w, ok := p.workspaces[name]; ok {
		grows := p.caps.GrowDisk && v1alpha1.GrowsData(w.spec, spec)
		if difference := v1alpha1.DataDifference(w.spec, spec); difference != "" && !grows {
			return v1alpha1.Workspace{}, false, fmt.Errorf("%w: %s holds another data volume: %s", v1alpha1.ErrConflict, name, difference)
		}
		if !v1alpha1.SameSpec(w.spec, spec) {
			// The workload is replaced and the data volume kept (LIFE-7), grown where the spec asks a
			// larger disk (LIFE-8): what was outside it goes, as on a stop, and a running workspace runs
			// again. The fake's volume has no size of its own, so its files are what it keeps.
			maps.DeleteFunc(w.files, func(file string, _ []byte) bool { return !inData(file) })
			w.spec = clone(spec)
		}

		return w.answer(name), false, nil
	}
	files := map[string][]byte{}
	if spec.HomeOf != "" {
		home, ok := p.workspaces[spec.HomeOf]
		if !ok {
			return v1alpha1.Workspace{}, false, fmt.Errorf("%w: %s", v1alpha1.ErrNotFound, spec.HomeOf)
		}
		if home.spec.HomeOf != "" || spec.HomeOf == name {
			return v1alpha1.Workspace{}, false, fmt.Errorf("%w: %s has no data volume of its own to share", v1alpha1.ErrInvalid, spec.HomeOf)
		}
	}
	if spec.FromSnapshot != "" {
		s, ok := p.snapshots[spec.FromSnapshot]
		if !ok {
			return v1alpha1.Workspace{}, false, fmt.Errorf("%w: %s", v1alpha1.ErrSnapshotNotFound, spec.FromSnapshot)
		}
		if s.diskBytes != spec.Resources.DiskBytes {
			return v1alpha1.Workspace{}, false, fmt.Errorf("%w: the snapshot holds %d bytes, the spec asks %d", v1alpha1.ErrInvalid, s.diskBytes, spec.Resources.DiskBytes)
		}
		files = maps.Clone(s.files)
	}
	w := &workspace{spec: clone(spec), phase: v1alpha1.PhaseRunning, files: files}
	p.workspaces[name] = w

	return w.answer(name), true, nil
}

// Get returns the workspace name.
func (p *Provider) Get(_ context.Context, name v1alpha1.Name) (v1alpha1.Workspace, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	w, err := p.workspace(name)
	if err != nil {
		return v1alpha1.Workspace{}, err
	}

	return w.answer(name), nil
}

// List returns every workspace, ordered by name.
func (p *Provider) List(context.Context) ([]v1alpha1.Workspace, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]v1alpha1.Workspace, 0, len(p.workspaces))
	for _, name := range slices.Sorted(maps.Keys(p.workspaces)) {
		out = append(out, p.workspaces[name].answer(name))
	}

	return out, nil
}

// Start runs a stopped workspace again.
func (p *Provider) Start(_ context.Context, name v1alpha1.Name) (v1alpha1.Workspace, error) {
	p.mu.Lock()
	w, err := p.workspace(name)
	if err == nil && w.spec.HomeOf != "" {
		_, err = p.workspace(w.spec.HomeOf)
	}
	p.mu.Unlock()
	if err != nil {
		return v1alpha1.Workspace{}, err
	}

	return p.setPhase(name, v1alpha1.PhaseRunning)
}

// Stop stops the workspace at once. What it held outside v1alpha1.DataPath is gone, as the
// weakest implementation the interface admits would lose it.
func (p *Provider) Stop(_ context.Context, name v1alpha1.Name, _ time.Duration) (v1alpha1.Workspace, error) {
	return p.setPhase(name, v1alpha1.PhaseStopped)
}

// StopByPlace stops the workspace as its place would on its own, for reason, at the place's time at,
// as a Machine its host stops for its egress is (LIFE-6). A Start clears the reason and the time.
func (p *Provider) StopByPlace(name v1alpha1.Name, reason string, at time.Time) (v1alpha1.Workspace, error) {
	if reason == "" {
		return v1alpha1.Workspace{}, fmt.Errorf("%w: a stop by the place names its reason", v1alpha1.ErrInvalid)
	}
	ws, err := p.setPhase(name, v1alpha1.PhaseStopped)
	if err != nil {
		return ws, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	w, err := p.workspace(name)
	if err != nil {
		return v1alpha1.Workspace{}, err
	}
	w.reason, w.stoppedAt = reason, at

	return w.answer(name), nil
}

func (p *Provider) setPhase(name v1alpha1.Name, phase v1alpha1.Phase) (v1alpha1.Workspace, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	w, err := p.workspace(name)
	if err != nil {
		return v1alpha1.Workspace{}, err
	}
	if phase == v1alpha1.PhaseStopped {
		maps.DeleteFunc(w.files, func(file string, _ []byte) bool { return !inData(file) })
	}
	w.phase, w.reason, w.stoppedAt = phase, "", time.Time{}

	return w.answer(name), nil
}

// Delete removes the workspace at once.
func (p *Provider) Delete(_ context.Context, name v1alpha1.Name) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	for sharer, w := range p.workspaces {
		if w.spec.HomeOf == name && w.phase == v1alpha1.PhaseRunning {
			return fmt.Errorf("%w: workspace %s, which shares its data volume, runs", v1alpha1.ErrConflict, sharer)
		}
	}
	delete(p.workspaces, name)

	return nil
}

// Exec runs the commands of the conformance image: true, false and cat. Any other exits 127.
func (p *Provider) Exec(_ context.Context, name v1alpha1.Name, req v1alpha1.ExecRequest) (v1alpha1.ExecResult, error) {
	if len(req.Command) == 0 {
		return v1alpha1.ExecResult{}, fmt.Errorf("%w: an empty command", v1alpha1.ErrInvalid)
	}
	if len(req.Stdin) > 0 && !p.caps.Stdin {
		return v1alpha1.ExecResult{}, fmt.Errorf("%w: stdin", v1alpha1.ErrUnsupported)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	w, err := p.running(name)
	if err != nil {
		return v1alpha1.ExecResult{}, err
	}
	switch req.Command[0] {
	case "true":
		return v1alpha1.ExecResult{Stdout: []byte{}, Stderr: []byte{}}, nil
	case "false":
		return v1alpha1.ExecResult{ExitCode: 1, Stdout: []byte{}, Stderr: []byte{}}, nil
	case "cat":
		view := maps.Clone(w.files)
		if home, ok := p.workspaces[w.spec.HomeOf]; ok {
			maps.DeleteFunc(view, func(file string, _ []byte) bool { return inData(file) })
			for file, content := range home.files {
				if inData(file) {
					view[file] = content
				}
			}
		}

		return cat(req, view), nil
	case "connect":
		return connect(req, w.spec), nil
	}

	return v1alpha1.ExecResult{ExitCode: 127, Stdout: []byte{}, Stderr: []byte(req.Command[0] + ": not found\n")}, nil
}

// connect exits 0 where the address req names is a port of spec's on the loopback, or a path under
// one of spec's socket directories whose socket on the caller's host takes a connection (SOCK-1).
func connect(req v1alpha1.ExecRequest, spec v1alpha1.Spec) v1alpha1.ExecResult {
	opened := v1alpha1.ExecResult{Stdout: []byte{}, Stderr: []byte{}}
	if len(req.Command) == 2 {
		if address, err := netip.ParseAddrPort(req.Command[1]); err == nil && address.Addr().IsLoopback() && slices.Contains(spec.Ports, address.Port()) {
			return opened
		}
		if host, ok := hostSocket(req.Command[1], spec.SocketDirs); ok {
			if conn, err := net.DialTimeout("unix", host, 5*time.Second); err == nil {
				_ = conn.Close()
				return opened
			}
		}
	}

	return v1alpha1.ExecResult{ExitCode: 1, Stdout: []byte{}, Stderr: []byte("connect: no route to host\n")}
}

// hostSocket is the host path of the socket a workspace path names under one of dirs.
func hostSocket(p string, dirs []v1alpha1.SocketDir) (string, bool) {
	if v1alpha1.CheckPath(p) != nil {
		return "", false
	}
	for _, d := range dirs {
		if rest, under := strings.CutPrefix(p, d.Path+"/"); under {
			return d.Host + "/" + rest, true
		}
	}

	return "", false
}

// cat answers the files req names after "cat" in order, or its Stdin when it names none, and exit
// code 1 for a file the workspace does not hold.
func cat(req v1alpha1.ExecRequest, files map[string][]byte) v1alpha1.ExecResult {
	if len(req.Command) == 1 {
		return v1alpha1.ExecResult{Stdout: slices.Clone(req.Stdin), Stderr: []byte{}}
	}
	out := v1alpha1.ExecResult{Stdout: []byte{}, Stderr: []byte{}}
	for _, f := range req.Command[1:] {
		content, ok := files[f]
		if !ok {
			out.ExitCode = 1
			out.Stderr = append(out.Stderr, "cat: "+f+": No such file or directory\n"...)
			continue
		}
		out.Stdout = append(out.Stdout, content...)
	}

	return out
}

// ReadFile returns the file at file.
func (p *Provider) ReadFile(_ context.Context, name v1alpha1.Name, file string) ([]byte, error) {
	if err := v1alpha1.CheckPath(file); err != nil {
		return nil, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	w, err := p.running(name)
	if err != nil {
		return nil, err
	}
	files, err := p.store(w, file)
	if err != nil {
		return nil, err
	}
	content, ok := files[file]
	if !ok {
		return nil, fmt.Errorf("%w: %s", v1alpha1.ErrFileNotFound, file)
	}

	return slices.Clone(content), nil
}

// WriteFile replaces the file at file.
func (p *Provider) WriteFile(_ context.Context, name v1alpha1.Name, file string, content []byte) error {
	if err := v1alpha1.CheckPath(file); err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	w, err := p.running(name)
	if err != nil {
		return err
	}
	files, err := p.store(w, file)
	if err != nil {
		return err
	}
	files[file] = slices.Clone(content)

	return nil
}

// Dial returns one end of a pipe whose other end echoes what it reads.
func (p *Provider) Dial(_ context.Context, name v1alpha1.Name, port uint16) (net.Conn, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	w, err := p.running(name)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(w.spec.Ports, port) {
		return nil, fmt.Errorf("%w: port %d is not among the spec's ports", v1alpha1.ErrInvalid, port)
	}
	caller, workspace := net.Pipe()
	go func() {
		defer workspace.Close()
		_, _ = io.Copy(workspace, workspace)
	}()

	return caller, nil
}

// Snapshot copies the data volume of the workspace of, ready at once.
func (p *Provider) Snapshot(_ context.Context, name, of v1alpha1.Name) (v1alpha1.Snapshot, bool, error) {
	if !p.caps.Snapshot {
		return v1alpha1.Snapshot{}, false, fmt.Errorf("%w: snapshot", v1alpha1.ErrUnsupported)
	}
	if _, err := v1alpha1.ParseName(string(name)); err != nil {
		return v1alpha1.Snapshot{}, false, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if s, ok := p.snapshots[name]; ok {
		if s.of != of {
			return v1alpha1.Snapshot{}, false, fmt.Errorf("%w: %s is a snapshot of %s", v1alpha1.ErrConflict, name, s.of)
		}

		return s.answer(name), false, nil
	}
	w, err := p.workspace(of)
	if err != nil {
		return v1alpha1.Snapshot{}, false, err
	}
	if w.spec.HomeOf != "" {
		return v1alpha1.Snapshot{}, false, fmt.Errorf("%w: %s has no data volume of its own", v1alpha1.ErrUnsupported, of)
	}
	s := &snapshot{of: of, diskBytes: w.spec.Resources.DiskBytes, files: maps.Clone(w.files)}
	maps.DeleteFunc(s.files, func(file string, _ []byte) bool { return !inData(file) })
	p.snapshots[name] = s

	return s.answer(name), true, nil
}

// GetSnapshot returns the snapshot name.
func (p *Provider) GetSnapshot(_ context.Context, name v1alpha1.Name) (v1alpha1.Snapshot, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	s, ok := p.snapshots[name]
	if !ok {
		return v1alpha1.Snapshot{}, fmt.Errorf("%w: snapshot %s", v1alpha1.ErrNotFound, name)
	}

	return s.answer(name), nil
}

// DeleteSnapshot removes the snapshot name.
func (p *Provider) DeleteSnapshot(_ context.Context, name v1alpha1.Name) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.snapshots, name)

	return nil
}

func (p *Provider) workspace(name v1alpha1.Name) (*workspace, error) {
	w, ok := p.workspaces[name]
	if !ok {
		return nil, fmt.Errorf("%w: workspace %s", v1alpha1.ErrNotFound, name)
	}

	return w, nil
}

func (p *Provider) running(name v1alpha1.Name) (*workspace, error) {
	w, err := p.workspace(name)
	if err != nil {
		return nil, err
	}
	if w.phase != v1alpha1.PhaseRunning {
		return nil, fmt.Errorf("%w: workspace %s is %s", v1alpha1.ErrNotRunning, name, w.phase)
	}

	return w, nil
}

// answer is the workspace as a read answers it, each Env value redacted.
func (w *workspace) answer(name v1alpha1.Name) v1alpha1.Workspace {
	spec := clone(w.spec)
	for k := range spec.Env {
		spec.Env[k] = v1alpha1.Redacted
	}

	return v1alpha1.Workspace{Name: name, Spec: spec, Status: v1alpha1.Status{Phase: w.phase, Reason: w.reason, StoppedAt: w.stoppedAt}}
}

func (s *snapshot) answer(name v1alpha1.Name) v1alpha1.Snapshot {
	return v1alpha1.Snapshot{Name: name, Workspace: s.of, DiskBytes: s.diskBytes, Phase: v1alpha1.SnapshotReady}
}

func clone(spec v1alpha1.Spec) v1alpha1.Spec {
	spec.Env = maps.Clone(spec.Env)
	spec.Ports = slices.Clone(spec.Ports)
	spec.Egress = slices.Clone(spec.Egress)
	spec.Labels = maps.Clone(spec.Labels)
	spec.SocketDirs = slices.Clone(spec.SocketDirs)
	spec.GatewayHosts = slices.Clone(spec.GatewayHosts)
	spec.SecretBindings = slices.Clone(spec.SecretBindings)

	return spec
}

// store is what holds the file of w: the files of the workspace whose data volume it shares, for a
// path under DataPath (SHARE-1), and its own for any other.
func (p *Provider) store(w *workspace, file string) (map[string][]byte, error) {
	if w.spec.HomeOf == "" || !inData(file) {
		return w.files, nil
	}
	home, err := p.workspace(w.spec.HomeOf)
	if err != nil {
		return nil, err
	}

	return home.files, nil
}

func inData(file string) bool {
	return strings.HasPrefix(file, v1alpha1.DataPath+"/")
}
