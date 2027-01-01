package daemon

import (
	"context"
	"errors"
	"log/slog"
	"net/url"
	"slices"
	"sync"

	v1alpha1 "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/internal/engines"
)

// Engines are the engines the place fetches from their makers (garam ADR-0502).
type Engines interface {
	// List answers each engine there is to fetch for this computer.
	List() []v1alpha1.Engine
	// Download starts the fetch of an engine's listed version, one already fetched or being fetched
	// left as it is, and answers the engine.
	Download(harness string) (v1alpha1.Engine, error)
	// Cancel ends an engine's download, where one runs, and answers the engine.
	Cancel(harness string) (v1alpha1.Engine, error)
}

// errNoRoom ends a download on a computer whose disk is too full.
var errNoRoom = errors.New("the disk is too full")

// EngineDownloads fetches engines one download for each at a time, each going on after the request
// that started it until ctx ends.
type EngineDownloads struct {
	ctx     context.Context
	manager *engines.Manager
	// refuses is why the disk lets nothing be written, empty where it does.
	refuses func() string
	// fetched is told of each engine a download has just brought.
	fetched func(harness string)
	log     *slog.Logger

	mu   sync.Mutex
	jobs map[string]*engineDownload
	// failed is why the last download of an engine failed, until the next one begins.
	failed map[string]string
}

// engineDownload is a download that runs.
type engineDownload struct {
	cancel context.CancelCauseFunc
	// bytes is what it fetched so far, guarded by EngineDownloads.mu.
	bytes int64
	done  chan struct{}
}

var _ Engines = (*EngineDownloads)(nil)

// NewEngineDownloads fetches through manager. refuses answers why the disk has no room, empty where it
// has; nil never refuses. fetched is told of each engine a download brings; nil tells nobody. It starts
// nothing: Resume and Download do.
func NewEngineDownloads(ctx context.Context, manager *engines.Manager, refuses func() string, fetched func(harness string), log *slog.Logger) *EngineDownloads {
	if refuses == nil {
		refuses = func() string { return "" }
	}
	if fetched == nil {
		fetched = func(string) {}
	}

	return &EngineDownloads{
		ctx: ctx, manager: manager, refuses: refuses, fetched: fetched, log: log,
		jobs: map[string]*engineDownload{}, failed: map[string]string{},
	}
}

// Resume removes the versions that no longer run, and fetches the listed version of each engine that
// has another: a person asked for the engine once, and this release of garam brings a later version.
// An engine never asked for is not fetched, and one whose new version cannot be had keeps the old.
func (d *EngineDownloads) Resume() {
	for _, e := range d.manager.Engines() {
		d.prune(e.Name)
	}
	for _, name := range d.manager.Outdated() {
		if _, err := d.Download(name); err != nil {
			d.log.Warn("an engine was not fetched anew", "harness", name, "error", err)
		}
	}
}

// NoRoom ends every download while the disk is full.
func (d *EngineDownloads) NoRoom(full bool) {
	if !full {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, job := range d.jobs {
		job.cancel(errNoRoom)
	}
}

// Wait returns once no download runs, which ctx ending brings about.
func (d *EngineDownloads) Wait() {
	d.mu.Lock()
	var running []chan struct{}
	for _, job := range d.jobs {
		running = append(running, job.done)
	}
	d.mu.Unlock()
	for _, done := range running {
		<-done
	}
}

func (d *EngineDownloads) List() []v1alpha1.Engine {
	out := []v1alpha1.Engine{}
	for _, e := range d.manager.Engines() {
		out = append(out, d.told(e))
	}

	return out
}

func (d *EngineDownloads) Download(harness string) (v1alpha1.Engine, error) {
	e, err := d.lookup(harness)
	if err != nil {
		return v1alpha1.Engine{}, err
	}
	d.start(e)

	return d.told(e), nil
}

// start begins the download of e, where none runs and its listed version is not there.
func (d *EngineDownloads) start(e engines.Engine) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, ok := d.manager.Installed(e.Name); d.jobs[e.Name] != nil || ok && !slices.Contains(d.manager.Outdated(), e.Name) {
		return
	}
	delete(d.failed, e.Name)
	if d.refuses() != "" {
		d.failed[e.Name] = engines.ReasonNoSpace
		return
	}
	ctx, cancel := context.WithCancelCause(d.ctx)
	job := &engineDownload{cancel: cancel, done: make(chan struct{})}
	d.jobs[e.Name] = job
	go d.fetch(ctx, e.Name, job)
}

func (d *EngineDownloads) fetch(ctx context.Context, name string, job *engineDownload) {
	defer close(job.done)
	defer job.cancel(nil)
	err := d.manager.Install(ctx, name, func(n int64) {
		d.mu.Lock()
		defer d.mu.Unlock()
		job.bytes = n
	})
	if err == nil {
		d.prune(name)
		d.fetched(name)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.jobs, name)
	switch {
	case err == nil:
		return
	case errors.Is(context.Cause(ctx), errNoRoom):
		d.failed[name] = engines.ReasonNoSpace
	case ctx.Err() != nil:
		// A person's cancel, or the daemon's end, is no failure.
		return
	default:
		d.failed[name] = engines.Reason(err)
	}
	d.log.Warn("an engine was not fetched", "harness", name, "error", err)
}

func (d *EngineDownloads) prune(name string) {
	if err := d.manager.Prune(d.ctx, name); err != nil && d.ctx.Err() == nil {
		d.log.Warn("old versions of an engine were not removed", "harness", name, "error", err)
	}
}

func (d *EngineDownloads) Cancel(harness string) (v1alpha1.Engine, error) {
	e, err := d.lookup(harness)
	if err != nil {
		return v1alpha1.Engine{}, err
	}
	d.mu.Lock()
	job := d.jobs[harness]
	d.mu.Unlock()
	if job != nil {
		job.cancel(context.Canceled)
		<-job.done
	}

	return d.told(e), nil
}

func (d *EngineDownloads) lookup(harness string) (engines.Engine, error) {
	e, err := d.manager.Lookup(harness)
	if err != nil {
		return engines.Engine{}, errors.Join(ErrNotFound, err)
	}

	return e, nil
}

// told is e as the interface answers it.
func (d *EngineDownloads) told(e engines.Engine) v1alpha1.Engine {
	arch := d.manager.Arch()
	out := v1alpha1.Engine{
		Harness: e.Name, Version: e.Version, DownloadBytes: e.Download(arch),
		Maker: e.Maker, License: e.License, Terms: e.Terms, Sources: []string{},
	}
	for _, p := range e.Platforms[arch] {
		if at, err := url.Parse(p.URL); err == nil && !slices.Contains(out.Sources, at.Host) {
			out.Sources = append(out.Sources, at.Host)
		}
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if held, ok := d.manager.Installed(e.Name); ok {
		out.Installed = held.Version
	}
	if job := d.jobs[e.Name]; job != nil {
		out.Download = &v1alpha1.EngineDownload{Bytes: job.bytes}
	}
	out.Failure = d.failed[e.Name]

	return out
}
