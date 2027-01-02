package daemon

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"slices"
	"sync"
	"time"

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
	// used are the fetched files the runs that go on were given.
	used func() ([]string, bool)
	log  *slog.Logger
	// every is how often old versions are looked for, and the first wait before a version that could not
	// be had is asked for again, which doubles up to most.
	every, most time.Duration
	keeping     sync.WaitGroup

	mu   sync.Mutex
	jobs map[string]*engineDownload
	// failed is why the last download of an engine failed, until the next one begins.
	failed map[string]string
	// cancelled are the engines whose download a person ended, which is not begun again by itself.
	cancelled map[string]bool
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
// has; nil never refuses. fetched is told of each engine a download brings; nil tells nobody. used answers
// the fetched files the runs that go on were given, and false while it cannot tell them all, when nothing
// is removed; nil, none. It starts nothing: Resume and Download do.
func NewEngineDownloads(ctx context.Context, manager *engines.Manager, refuses func() string, fetched func(harness string), used func() ([]string, bool), log *slog.Logger) *EngineDownloads {
	if refuses == nil {
		refuses = func() string { return "" }
	}
	if fetched == nil {
		fetched = func(string) {}
	}

	if used == nil {
		used = func() ([]string, bool) { return nil, true }
	}

	return &EngineDownloads{
		ctx: ctx, manager: manager, refuses: refuses, fetched: fetched, used: used, log: log,
		every: time.Minute, most: 4 * time.Hour,
		jobs: map[string]*engineDownload{}, failed: map[string]string{}, cancelled: map[string]bool{},
	}
}

// Resume removes the versions that no longer run, and fetches the listed version of each engine that
// has another: a person asked for the engine once, and this release of garam brings a later version.
// An engine never asked for is not fetched, and one whose new version cannot be had keeps the old and is
// asked for again, ever later, while ctx lasts. Old versions are removed as the runs on them end.
func (d *EngineDownloads) Resume() {
	for _, e := range d.manager.Engines() {
		d.prune(e.Name)
	}
	d.renew()
	d.keeping.Add(1)
	go d.keep()
}

// renew begins the download of each engine that has another version than listed.
func (d *EngineDownloads) renew() {
	for _, name := range d.manager.Outdated() {
		d.mu.Lock()
		cancelled := d.cancelled[name]
		d.mu.Unlock()
		if e, err := d.manager.Lookup(name); err == nil && !cancelled {
			d.start(e)
		}
	}
}

// keep removes old versions and asks again for the new ones that could not be had.
func (d *EngineDownloads) keep() {
	defer d.keeping.Done()
	tick := time.NewTicker(d.every)
	defer tick.Stop()
	wait := d.every
	next := time.Now().Add(wait)
	for {
		select {
		case <-d.ctx.Done():
			return
		case now := <-tick.C:
			for _, e := range d.manager.Engines() {
				d.mu.Lock()
				downloading := d.jobs[e.Name] != nil
				d.mu.Unlock()
				// A download holds the engine, and removes the old versions when it ends.
				if !downloading {
					d.prune(e.Name)
				}
			}
			if !now.Before(next) {
				d.renew()
				wait = min(2*wait, d.most)
				next = now.Add(wait)
			}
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

// Wait returns once nothing runs, which ctx ending brings about.
func (d *EngineDownloads) Wait() {
	d.keeping.Wait()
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
	d.mu.Lock()
	delete(d.cancelled, harness)
	d.mu.Unlock()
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
	used, told := d.used()
	if !told {
		// A run that did not say what it was given may be on any version; a later round looks again.
		return
	}
	if err := d.manager.Prune(d.ctx, name, used); err != nil && d.ctx.Err() == nil {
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
	d.cancelled[harness] = true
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
		return engines.Engine{}, fmt.Errorf("%w: %w", ErrNotFound, err)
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
