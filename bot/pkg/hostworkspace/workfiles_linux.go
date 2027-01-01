package hostworkspace

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/hostworkspace/guest"
)

// cloneTimeout bounds a copy from one home to another.
const cloneTimeout = 30 * time.Minute

// unsavedTimeout bounds the check of a folder, past which it is not
// proved.
const unsavedTimeout = 10 * time.Minute

// Where a step of a copy sees the file that passes between the two, and
// that file's name.
const (
	passMount  = "/tmp/pass"
	bundleName = "bundle"
)

// CloneRepository makes in the home of the workspace worker a clone of one
// branch of a repository in the home of the workspace source of from, on a
// branch named after the worker's Bot (ADR 0158). Each step runs in a
// sandbox with no network that shows one of the two homes, the source's
// read-only, and one file passes between them. Where it fails or is
// refused, the worker's home is as it was.
func (p *Provider) CloneRepository(ctx context.Context, from v1alpha1.Provider, source, worker v1alpha1.Name, c Clone) (Cloned, error) {
	src, ok := from.(*Provider)
	if !ok {
		return Cloned{}, fmt.Errorf("%w: a folder of another kind of provider", v1alpha1.ErrUnsupported)
	}
	for _, n := range []v1alpha1.Name{source, worker} {
		if _, err := v1alpha1.ParseName(string(n)); err != nil {
			return Cloned{}, err
		}
	}
	if !validCloneName(c.Name) {
		return Cloned{}, fmt.Errorf("%w: %q is no name of a clone", v1alpha1.ErrInvalid, c.Name)
	}
	ctx, done, err := p.copies.begin(ctx, worker, source)
	if err != nil {
		return Cloned{}, err
	}
	defer done()
	if _, err := src.cfg.load(source); err != nil {
		return Cloned{}, err
	}
	rec, err := p.cfg.load(worker)
	if err != nil {
		return Cloned{}, err
	}
	home := p.layout(worker, false).data
	scratch := filepath.Join(p.cfg.dir(worker), "scratch")
	if err := errors.Join(os.MkdirAll(home, 0o700), os.MkdirAll(scratch, 0o700)); err != nil {
		return Cloned{}, err
	}
	pass, err := os.MkdirTemp(scratch, "clone-")
	if err != nil {
		return Cloned{}, err
	}
	defer os.RemoveAll(pass)
	ctx, cancel := context.WithTimeout(ctx, cloneTimeout)
	defer cancel()
	maxBytes, free := cmp.Or(p.maxBundle, maxBundle), cmp.Or(p.minFree, minFree)

	var bundled guest.BundleAnswer
	err = src.folderCommand(ctx, "bundle",
		[]string{"--ro-bind", src.layout(source, false).data, v1alpha1.DataPath, "--bind", pass, passMount},
		guest.BundleRequest{
			Home: v1alpha1.DataPath, Folder: c.Folder, Branch: c.Branch,
			Out: filepath.Join(passMount, bundleName), MaxBytes: maxBytes, MinFree: free,
		}, &bundled)
	if err := cmp.Or(err, refused(bundled.Refused)); err != nil {
		return Cloned{}, err
	}

	binds := []string{"--bind", home, v1alpha1.DataPath, "--ro-bind", pass, passMount}
	req := guest.CloneRequest{
		Home: v1alpha1.DataPath, Bundle: filepath.Join(passMount, bundleName), Name: c.Name,
		Temp: ".clone-" + strings.ToLower(rand.Text()), Branch: c.Branch,
		Work:   "worker/" + cmp.Or(rec.Spec.Labels[LabelBotName], string(worker)),
		Origin: bareOrigin(bundled.Origin), Bytes: bundled.Bytes, MinFree: free,
	}
	// The record is kept outside the home, where the worker cannot write
	// it, and takes its name once the clone is there.
	record, err := p.writeRecord(worker, c.Name, cloneRecord{Source: source, Folder: c.Folder, Base: bundled.Base})
	if err != nil {
		return Cloned{}, err
	}
	defer os.Remove(record)
	var cloned guest.CloneAnswer
	if err := p.folderCommand(ctx, "clone", binds, req, &cloned); err != nil {
		// A command that was ended removed nothing of its own.
		req.Drop = true
		drop, cancel := context.WithTimeout(context.WithoutCancel(ctx), readyTimeout)
		defer cancel()

		return Cloned{}, errors.Join(err, p.folderCommand(drop, "clone", binds, req, &cloned))
	}
	if err := refused(cloned.Refused); err != nil {
		return Cloned{}, err
	}

	return Cloned{Base: bundled.Base}, os.Rename(record, p.recordPath(worker, c.Name))
}

// cloneRecord is what a clone was made of.
type cloneRecord struct {
	Source v1alpha1.Name `json:"source"`
	Folder string        `json:"folder"`
	Base   string        `json:"base"`
	// Brought are the commits brought back since.
	Brought []string `json:"brought,omitempty"`
}

func (p *Provider) recordPath(worker v1alpha1.Name, clone string) string {
	return filepath.Join(p.cfg.dir(worker), "clones", clone+".json")
}

// writeRecord writes r beside where the record of clone goes, and answers
// the file.
func (p *Provider) writeRecord(worker v1alpha1.Name, clone string, r cloneRecord) (string, error) {
	path := p.recordPath(worker, clone) + ".new"
	raw, err := json.Marshal(r)
	if err != nil {
		return "", err
	}

	return path, errors.Join(os.MkdirAll(filepath.Dir(path), 0o700), os.WriteFile(path, raw, 0o600))
}

// BringBack brings a branch or files of a clone in the home of the
// workspace worker to the home of the workspace source of from, which the
// clone was made of (ADR 0158). It runs in steps as CloneRepository does,
// replaces nothing and moves a branch only forward.
func (p *Provider) BringBack(ctx context.Context, from v1alpha1.Provider, source, worker v1alpha1.Name, b Bring) (Brought, error) {
	src, ok := from.(*Provider)
	if !ok {
		return Brought{}, fmt.Errorf("%w: a folder of another kind of provider", v1alpha1.ErrUnsupported)
	}
	for _, n := range []v1alpha1.Name{source, worker} {
		if _, err := v1alpha1.ParseName(string(n)); err != nil {
			return Brought{}, err
		}
	}
	if err := b.valid(); err != nil {
		return Brought{}, err
	}
	ctx, done, err := p.copies.begin(ctx, worker, source)
	if err != nil {
		return Brought{}, err
	}
	defer done()
	if _, err := src.cfg.load(source); err != nil {
		return Brought{}, err
	}
	var made cloneRecord
	raw, err := os.ReadFile(p.recordPath(worker, b.Clone))
	if errors.Is(err, fs.ErrNotExist) {
		return Brought{}, ErrNoClone
	}
	if err := cmp.Or(err, json.Unmarshal(raw, &made)); err != nil {
		return Brought{}, err
	}
	// Another Bot's clone, by a name that was given again.
	if made.Source != source {
		return Brought{}, ErrNoClone
	}
	scratch := filepath.Join(p.cfg.dir(worker), "scratch")
	if err := os.MkdirAll(scratch, 0o700); err != nil {
		return Brought{}, err
	}
	pass, err := os.MkdirTemp(scratch, "bring-")
	if err != nil {
		return Brought{}, err
	}
	defer os.RemoveAll(pass)
	ctx, cancel := context.WithTimeout(ctx, cloneTimeout)
	defer cancel()
	sides := bringSides{
		worker: []string{"--ro-bind", p.layout(worker, false).data, v1alpha1.DataPath, "--bind", pass, passMount},
		lead:   []string{"--bind", src.layout(source, false).data, v1alpha1.DataPath, "--ro-bind", pass, passMount},
	}
	brought := Brought{Base: made.Base}
	if b.Branch != "" {
		brought.Commit, err = p.bringBranch(ctx, src, sides, made.Folder, b)
		if err == nil {
			made.Brought = append(made.Brought, brought.Commit)
			var record string
			if record, err = p.writeRecord(worker, b.Clone, made); err == nil {
				err = os.Rename(record, p.recordPath(worker, b.Clone))
			}
		}
	} else {
		err = p.bringFiles(ctx, src, sides, b)
	}
	if err != nil {
		return Brought{}, err
	}

	return brought, nil
}

// Unsaved answers what in the home of the workspace worker is nowhere else
// (ADR 0158): its clones' commits and files, and whatever else it wrote.
// The answer is Proved only where all of it was checked and is elsewhere.
// It is looked at in a sandbox with no network that shows the home
// read-only, and the workspace is stopped while it is.
func (p *Provider) Unsaved(ctx context.Context, worker v1alpha1.Name) (guest.UnsavedAnswer, error) {
	var answer guest.UnsavedAnswer
	if _, err := v1alpha1.ParseName(string(worker)); err != nil {
		return answer, err
	}
	l := p.copies.of(worker)
	l.Lock()
	defer l.Unlock()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer context.AfterFunc(l.removed, cancel)()
	if err := p.stopped(worker); err != nil {
		return answer, err
	}
	kept, err := p.keptCommits(worker)
	if err != nil {
		return answer, err
	}
	ctx, done := context.WithTimeout(ctx, unsavedTimeout)
	defer done()
	err = p.folderCommand(ctx, "unsaved",
		[]string{"--ro-bind", p.layout(worker, false).data, v1alpha1.DataPath},
		guest.UnsavedRequest{Home: v1alpha1.DataPath, Kept: kept}, &answer)
	if err != nil {
		p.log.Warn("a workspace's folder could not be checked", "workspace", worker, "error", err)
		return guest.UnsavedAnswer{Unreadable: true}, nil
	}
	// One started meanwhile may have written behind the check.
	if err := p.stopped(worker); err != nil {
		return guest.UnsavedAnswer{}, err
	}

	return answer, nil
}

// stopped is nil where the workspace is one and nothing of it runs or is
// to.
func (p *Provider) stopped(name v1alpha1.Name) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	rec, err := p.cfg.load(name)
	if err != nil {
		return err
	}
	if proc := p.live[name]; rec.Running || proc != nil && proc.alive() {
		return ErrRunning
	}

	return nil
}

// keptCommits are the commits of the worker's clones that are elsewhere.
func (p *Provider) keptCommits(worker v1alpha1.Name) ([]string, error) {
	files, err := filepath.Glob(p.recordPath(worker, "*"))
	if err != nil {
		return nil, err
	}
	var kept []string
	for _, file := range files {
		var r cloneRecord
		raw, err := os.ReadFile(file)
		if err := cmp.Or(err, json.Unmarshal(raw, &r)); err != nil {
			return nil, err
		}
		kept = append(append(kept, r.Base), r.Brought...)
	}

	return kept, nil
}

// bringSides are the folders each step of a bringing back is shown.
type bringSides struct{ worker, lead []string }

func (p *Provider) bringBranch(ctx context.Context, src *Provider, sides bringSides, folder string, b Bring) (string, error) {
	maxBytes, free := cmp.Or(p.maxBundle, maxBundle), cmp.Or(p.minFree, minFree)
	var bundled guest.BundleAnswer
	err := p.folderCommand(ctx, "bundle", sides.worker, guest.BundleRequest{
		Home: v1alpha1.DataPath, Folder: b.Clone, Branch: b.Branch,
		Out: filepath.Join(passMount, bundleName), MaxBytes: maxBytes, MinFree: free,
	}, &bundled)
	if err := cmp.Or(err, refused(bundled.Refused)); err != nil {
		return "", err
	}
	var fetched guest.FetchAnswer
	err = src.folderCommand(ctx, "fetch-branch", sides.lead, guest.FetchRequest{
		Home: v1alpha1.DataPath, Folder: folder, Bundle: filepath.Join(passMount, bundleName),
		Branch: b.Branch, Commit: bundled.Base, As: "worker/" + b.As, MinFree: free,
	}, &fetched)

	return bundled.Base, cmp.Or(err, refused(fetched.Refused))
}

func (p *Provider) bringFiles(ctx context.Context, src *Provider, sides bringSides, b Bring) error {
	maxBytes, free := cmp.Or(p.maxBundle, maxBundle), cmp.Or(p.minFree, minFree)
	var packed guest.PackAnswer
	err := p.folderCommand(ctx, "pack", sides.worker, guest.PackRequest{
		Home: v1alpha1.DataPath, Folder: b.Clone, Files: b.Files,
		Out: filepath.Join(passMount, bundleName), MaxBytes: maxBytes, MinFree: free,
	}, &packed)
	if err := cmp.Or(err, refused(packed.Refused)); err != nil {
		return err
	}
	req := guest.PlaceRequest{
		Home: v1alpha1.DataPath, Pack: filepath.Join(passMount, bundleName),
		Into: filepath.Join(fromWorkers, b.As), Temp: ".bring-" + strings.ToLower(rand.Text()), MinFree: free,
	}
	var placed guest.PlaceAnswer
	if err := src.folderCommand(ctx, "place", sides.lead, req, &placed); err != nil {
		req.Drop = true
		drop, cancel := context.WithTimeout(context.WithoutCancel(ctx), readyTimeout)
		defer cancel()

		return errors.Join(err, src.folderCommand(drop, "place", sides.lead, req, &placed))
	}

	return refused(placed.Refused)
}

// refused is the error a step's refusal is, nil for none.
func refused(r guest.Refusal) error {
	switch r {
	case "":
		return nil
	case guest.RefusedNoRepository:
		return ErrNoRepository
	case guest.RefusedNoBranch:
		return ErrNoBranch
	case guest.RefusedExists:
		return ErrCloneExists
	case guest.RefusedTooLarge:
		return ErrCloneTooBig
	case guest.RefusedNoRoom:
		return ErrNoRoom
	case guest.RefusedIncomplete:
		return ErrIncomplete
	case guest.RefusedCheckedOut:
		return ErrCheckedOut
	case guest.RefusedRewritten:
		return ErrRewritten
	case guest.RefusedNoFile:
		return ErrNoFile
	case guest.RefusedBadName:
		return fmt.Errorf("%w: no name of a branch", v1alpha1.ErrInvalid)
	default:
		return fmt.Errorf("the copy was refused: %s", r)
	}
}
