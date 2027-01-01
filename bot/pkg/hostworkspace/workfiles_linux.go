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

// copyTemps begin the names of the folders of a home that a copy writes in
// before what it makes takes its name.
var copyTemps = []string{cloneTemp, bringTemp}

// cloneTimeout bounds a copy from one home to another.
const cloneTimeout = 30 * time.Minute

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
	ctx, done, err := p.copies.begin(ctx, worker, &src.copies, source)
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
	passes := p.passDir(worker)
	if err := errors.Join(os.MkdirAll(home, 0o700), os.MkdirAll(passes, 0o700)); err != nil {
		return Cloned{}, err
	}
	pass, err := os.MkdirTemp(passes, "clone-")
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
	err = cmp.Or(err, refused(bundled.Refused))
	if err := checked(bundled.Base, bundled.Bytes, err); err != nil {
		return Cloned{}, err
	}

	binds, err := writtenHome(home)
	if err != nil {
		return Cloned{}, err
	}
	binds = append(binds, "--ro-bind", pass, passMount)
	req := guest.CloneRequest{
		Home: v1alpha1.DataPath, Bundle: filepath.Join(passMount, bundleName), Name: c.Name,
		Temp: cloneTemp + strings.ToLower(rand.Text()), Branch: c.Branch,
		Work:   "worker/" + cmp.Or(rec.Spec.Labels[LabelBotName], string(worker)),
		Origin: bareOrigin(bundled.Origin), Bytes: bundled.Bytes, MinFree: free, MaxBytes: maxBytes,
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
	ctx, done, err := p.copies.begin(ctx, worker, &src.copies, source)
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
	passes := p.passDir(worker)
	if err := os.MkdirAll(passes, 0o700); err != nil {
		return Brought{}, err
	}
	pass, err := os.MkdirTemp(passes, "bring-")
	if err != nil {
		return Brought{}, err
	}
	defer os.RemoveAll(pass)
	ctx, cancel := context.WithTimeout(ctx, cloneTimeout)
	defer cancel()
	// Where the fetching step checks objects, apart from what it reads.
	check := filepath.Join(pass, "check")
	if err := os.Mkdir(check, 0o700); err != nil {
		return Brought{}, err
	}
	lead, err := writtenHome(src.layout(source, false).data)
	if err != nil {
		return Brought{}, err
	}
	sides := bringSides{
		worker: []string{"--ro-bind", p.layout(worker, false).data, v1alpha1.DataPath, "--bind", pass, passMount},
		lead:   append(lead, "--ro-bind", pass, passMount, "--bind", check, checkMount),
	}
	brought := Brought{Base: made.Base}
	if b.Branch != "" {
		brought.Commit, err = p.bringBranch(ctx, src, sides, made.Folder, b)
	} else {
		err = p.bringFiles(ctx, src, sides, b)
	}
	if err != nil {
		return Brought{}, err
	}

	return brought, nil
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
	err = cmp.Or(err, refused(bundled.Refused))
	if err := checked(bundled.Base, bundled.Bytes, err); err != nil {
		return "", err
	}
	var fetched guest.FetchAnswer
	err = src.folderCommand(ctx, "fetch-branch", sides.lead, guest.FetchRequest{
		Home: v1alpha1.DataPath, Folder: folder, Bundle: filepath.Join(passMount, bundleName),
		Branch: b.Branch, Commit: bundled.Base, As: "worker/" + b.As,
		Check: filepath.Join(checkMount, "objects"), MaxBytes: maxBytes, MinFree: free,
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
		Into: filepath.Join(fromWorkers, b.As), Temp: bringTemp + strings.ToLower(rand.Text()), MaxBytes: maxBytes, MinFree: free,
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

// cloneTemp begins the name of the folder of a home a clone is made in.
const cloneTemp = ".clone-"

// bringTemp begins the name of the folder of a home files are placed from.
const bringTemp = ".bring-"

// checkMount is where the fetching step checks objects.
const checkMount = "/tmp/check"

// passDir holds what passes between the steps of a copy. It is outside
// scratch, which each start of the workspace empties.
func (p *Provider) passDir(worker v1alpha1.Name) string {
	return filepath.Join(p.cfg.dir(worker), "pass")
}

// writtenHome shows a home to a step that writes in it, with the work
// folder's configuration read-only as the Bot's own sandbox has it (bot
// ADR 0099 decision 3).
func writtenHome(home string) ([]string, error) {
	kept, err := workBinds(home)

	return append([]string{"--bind", home, v1alpha1.DataPath}, kept...), err
}

// sweepCopies removes what copies that a daemon did not end left.
func (p *Provider) sweepCopies() {
	names, err := p.cfg.names()
	if err != nil {
		p.log.Warn("copies left behind were not looked for", "error", err)
		return
	}
	for _, name := range names {
		left := []string{p.passDir(name)}
		for _, temp := range copyTemps {
			found, _ := filepath.Glob(filepath.Join(p.layout(name, false).data, temp+strings.Repeat("?", len(rand.Text()))+"*"))
			left = append(left, found...)
		}
		for _, path := range left {
			if err := guest.TakeOut(path); err != nil {
				p.log.Warn("what a copy left was not removed", "workspace", name, "error", err)
			}
		}
	}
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
	case guest.RefusedBadObject:
		return ErrBadObject
	default:
		return fmt.Errorf("the copy was refused: %s", r)
	}
}
