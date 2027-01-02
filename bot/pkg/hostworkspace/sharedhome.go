package hostworkspace

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// workReadyFile says beside the workspace's data that the configuration of the Bot's repository is the
// provider's: made by readyWork, and kept read-only in every run since.
const workReadyFile = "work-ready"

// A workspace whose spec names another in HomeOf has that one's data volume
// and HOME (SHARE-1). The other is its home here, and it is a sharer of it.
// Its own are the engine's folder and the folders of sharedMounts, beside its
// record.

// sharedMounts are the folders of the data volume each workspace has its own
// of, by their names there and in a sharer's folder.
var sharedMounts = []struct{ inData, own string }{
	{".claude", "claude"},
	{".claude-adapter", "claude-adapter"},
}

// homeOf is the home of the workspace name, and "" for one with its own data
// or with no record.
func (c Config) homeOf(name v1alpha1.Name) (v1alpha1.Name, error) {
	rec, err := c.load(name)
	if errors.Is(err, v1alpha1.ErrNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}

	return rec.Spec.HomeOf, nil
}

// principal is the identity of the Bot whose isolation, and whose own login, a
// run of spec goes by: its own, and for a sharer that of its home's Bot, which
// is empty where the home is not there (SHARE-1).
func (c Config) principal(spec v1alpha1.Spec) string {
	if spec.HomeOf == "" {
		return spec.Labels[LabelBotUID]
	}
	rec, err := c.load(spec.HomeOf)
	if err != nil {
		return ""
	}

	return rec.Spec.Labels[LabelBotUID]
}

// sharedFolder is where the folder of sharedMounts is on the host for the
// workspace of layout l: its data's, or a sharer's own.
func (l layout) sharedFolder(inData, own string) string {
	if l.shares == "" {
		return filepath.Join(l.data, inData)
	}

	return filepath.Join(l.ownDir, own)
}

// makeSharedMounts makes the folders sharedMounts are bound from and over.
// Each in the data is made a mount point of every run, which no run then
// removes or renames under another's mount of it; what stands in its place and
// is no folder is set aside, as bubblewrap would follow a link there.
func (l layout) makeSharedMounts() error {
	root, err := os.OpenRoot(l.data)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	for _, m := range sharedMounts {
		info, err := root.Lstat(m.inData)
		if err == nil && !info.IsDir() {
			err = root.Rename(m.inData, fmt.Sprintf("%s.kept-%d", m.inData, time.Now().UnixNano()))
			if err == nil {
				err = fs.ErrNotExist
			}
		}
		if errors.Is(err, fs.ErrNotExist) {
			err = root.Mkdir(m.inData, 0o700)
			if errors.Is(err, fs.ErrExist) {
				// A run that shares the data made it meanwhile.
				err = nil
			}
		}
		if err != nil {
			return err
		}
		if l.shares != "" {
			if err := os.MkdirAll(l.sharedFolder(m.inData, m.own), 0o700); err != nil {
				return err
			}
		}
	}

	return nil
}

// homeThere is why a sharer of home cannot be made or started. The caller
// holds home's lock of p.homes.
func (p *Provider) homeThere(home v1alpha1.Name) error {
	p.mu.Lock()
	rec, err := p.cfg.load(home)
	p.mu.Unlock()
	if err != nil {
		return err
	}
	if rec.Unmade {
		return fmt.Errorf("%w: workspace %s", v1alpha1.ErrNotFound, home)
	}
	if rec.Spec.HomeOf != "" {
		return fmt.Errorf("%w: workspace %s shares another's data volume", v1alpha1.ErrInvalid, home)
	}
	// A removal cut short leaves the data elsewhere until the home's next
	// start takes it back.
	dir := p.cfg.dir(home)
	if _, err := os.Stat(stagedIn(dir, rec.Spec.Labels[LabelBotName])); !errors.Is(err, fs.ErrNotExist) {
		return errors.Join(err, fmt.Errorf("the folder of workspace %s is not whole", home))
	}

	return nil
}

// sharers are the workspaces that share home's data volume and run or are
// meant to.
func (p *Provider) sharers(home v1alpha1.Name) ([]v1alpha1.Spec, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	names, err := p.cfg.names()
	if err != nil {
		return nil, err
	}
	var specs []v1alpha1.Spec
	for _, name := range names {
		rec, err := p.cfg.load(name)
		// A record nobody reads names no home, and starts nothing.
		if err != nil || rec.Spec.HomeOf != home {
			continue
		}
		if proc := p.live[name]; rec.Running || proc != nil && proc.alive() {
			specs = append(specs, rec.Spec)
		}
	}

	return specs, nil
}

// renameHome has every sharer of the home was, which has moved, name it name.
func (p *Provider) renameHome(was, name v1alpha1.Name) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	names, err := p.cfg.names()
	if err != nil {
		return err
	}
	var failed []error
	for _, sharer := range names {
		rec, err := p.cfg.load(sharer)
		// A record nobody reads names no home.
		if err != nil || rec.Spec.HomeOf != was {
			continue
		}
		rec.Spec.HomeOf = name
		failed = append(failed, p.cfg.save(sharer, rec))
	}

	return errors.Join(failed...)
}

// runsIn reports whether a sandbox, or a run with none, of the workspace home
// or of one that shares its data volume goes on.
func (p *Provider) runsIn(home v1alpha1.Name) (bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for name, proc := range p.live {
		if !proc.alive() {
			continue
		}
		if name == home {
			return true, nil
		}
		rec, err := p.cfg.load(name)
		if errors.Is(err, v1alpha1.ErrNotFound) {
			continue
		}
		if err != nil {
			return false, err
		}
		if rec.Spec.HomeOf == home {
			return true, nil
		}
	}

	return false, nil
}

// unshared is an ErrConflict while a workspace that shares name's data volume
// runs. The caller holds name's lock of p.homes.
func (p *Provider) unshared(name v1alpha1.Name) error {
	sharers, err := p.sharers(name)
	if err == nil && len(sharers) > 0 {
		err = fmt.Errorf("%w: a workspace that shares the data volume of %s runs", v1alpha1.ErrConflict, name)
	}

	return err
}

// ownData is an ErrUnsupported for a workspace that has no data volume of its
// own: what asks after a workspace's folder is asked of its home.
func (p *Provider) ownData(name v1alpha1.Name) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	home, err := p.cfg.homeOf(name)
	if err != nil {
		return err
	}
	if home != "" {
		return fmt.Errorf("%w: workspace %s shares the data volume of %s", v1alpha1.ErrUnsupported, name, home)
	}

	return nil
}

// sharerStarts gives the home's folder a new generation, since a sharer
// changes what a check of it saw, and where the sharer has no sandbox, which
// writes the repository's configuration too, forgets that the home's runs kept
// it. The caller holds home's lock of p.homes.
func (p *Provider) sharerStarts(home v1alpha1.Name, spec v1alpha1.Spec) error {
	if p.unsandboxed(spec) {
		err := os.Remove(filepath.Join(p.cfg.dir(home), workReadyFile))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	rec, err := p.cfg.load(home)
	if err != nil {
		return err
	}
	rec.Generation = Generation(rand.Text())

	return p.cfg.save(home, rec)
}
