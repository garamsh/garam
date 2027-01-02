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
	"slices"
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
	if _, err := src.cfg.load(source); err != nil {
		return Cloned{}, err
	}
	if err := cmp.Or(src.ownData(source), p.ownData(worker)); err != nil {
		return Cloned{}, err
	}
	if err := p.unmade(ctx, worker, c.Labels); err != nil {
		return Cloned{}, err
	}
	ctx, done, err := p.copies.begin(ctx, worker, &src.copies, source)
	if err != nil {
		return Cloned{}, err
	}
	defer done()
	lead, err := src.cfg.load(source)
	if err != nil {
		return Cloned{}, err
	}
	rec, err := p.cfg.load(worker)
	if err != nil {
		return Cloned{}, err
	}
	if err := p.touch(worker); err != nil {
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
	record, err := p.writeRecord(worker, c.Name, cloneRecord{
		Source: source, SourceBot: lead.Spec.Labels[LabelBotUID], Folder: c.Folder, Base: bundled.Base,
	})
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
	// SourceBot is the LabelBotUID of the source, whose workspace takes
	// another name where its Bot's network setting changes.
	SourceBot string `json:"sourceBot,omitempty"`
	Folder    string `json:"folder"`
	Base      string `json:"base"`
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
	if err := cmp.Or(src.ownData(source), p.ownData(worker)); err != nil {
		return Brought{}, err
	}
	ctx, done, err := p.copies.begin(ctx, worker, &src.copies, source)
	if err != nil {
		return Brought{}, err
	}
	defer done()
	of, err := src.cfg.load(source)
	if err != nil {
		return Brought{}, err
	}
	if err := src.touch(source); err != nil {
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
	// Another Bot's clone, by a name that was given again. A workspace of
	// no Bot is told by its name alone.
	if bot := of.Spec.Labels[LabelBotUID]; made.SourceBot != bot || bot == "" && made.Source != source {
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
		if err == nil {
			if !slices.Contains(made.Brought, brought.Commit) {
				made.Brought = append(made.Brought, brought.Commit)
			}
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
// The answer holds for the Generation beside it (DeleteChecked).
func (p *Provider) Unsaved(ctx context.Context, worker v1alpha1.Name) (guest.UnsavedAnswer, Generation, error) {
	var answer guest.UnsavedAnswer
	if _, err := v1alpha1.ParseName(string(worker)); err != nil {
		return answer, "", err
	}
	l := p.copies.of(worker)
	l.Lock()
	defer l.Unlock()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer context.AfterFunc(l.removed, cancel)()
	if err := p.ownData(worker); err != nil {
		return answer, "", err
	}
	// What a sharer that runs writes is proved of nothing.
	if sharers, err := p.sharers(worker); err != nil || len(sharers) > 0 {
		return answer, "", cmp.Or(err, ErrRunning)
	}
	before, err := p.checking(worker)
	if err != nil {
		return answer, "", err
	}
	kept, err := p.keptCommits(worker)
	if err != nil {
		return answer, "", err
	}
	ctx, done := context.WithTimeout(ctx, unsavedTimeout)
	defer done()
	binds, err := readHome(p.layout(worker, false))
	if err != nil {
		p.log.Warn("a workspace's folder could not be checked", "workspace", worker, "error", err)
		return guest.UnsavedAnswer{Unreadable: true}, before, nil
	}
	err = p.folderCommand(ctx, "unsaved", binds,
		guest.UnsavedRequest{Home: v1alpha1.DataPath, Kept: kept}, &answer)
	if err != nil {
		p.log.Warn("a workspace's folder could not be checked", "workspace", worker, "error", err)
		return guest.UnsavedAnswer{Unreadable: true}, before, nil
	}
	// One started meanwhile may have written behind the check.
	after, err := p.checking(worker)
	if err != nil {
		return guest.UnsavedAnswer{}, "", err
	}
	if after != before {
		return guest.UnsavedAnswer{}, "", ErrChanged
	}

	return answer, before, nil
}

// readHome shows a workspace's folder to a step that reads it, with the
// HOME where its Bot sees it.
func readHome(own layout) ([]string, error) {
	binds := []string{"--ro-bind", own.data, v1alpha1.DataPath}
	// Where logins are apart, the HOME is a folder beside the data's.
	if _, err := os.Lstat(own.home); errors.Is(err, fs.ErrNotExist) {
		return binds, nil
	}
	under := filepath.Join(own.data, filepath.Base(homePath))
	if err := os.Mkdir(under, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return nil, err
	}
	// What the HOME would cover would be looked at by nothing.
	hidden, err := os.ReadDir(under)
	if err != nil || len(hidden) > 0 {
		return nil, cmp.Or(err, errors.New("the data folder holds files where the HOME is shown"))
	}

	return append(binds, "--ro-bind", own.home, homePath), nil
}

// DeleteChecked is Delete of a workspace whose folder is still what the
// check of seen looked at: it has not run since, and no copy reached it.
// Otherwise it removes nothing and answers ErrRunning or ErrChanged.
func (p *Provider) DeleteChecked(ctx context.Context, name v1alpha1.Name, seen Generation) error {
	return p.delete(ctx, name, func() error {
		now, err := p.checking(name)
		if err == nil && (seen == "" || now != seen) {
			err = ErrChanged
		}
		// A removal would reach into what is mounted there.
		if err == nil {
			err = Mounted(p.cfg.dir(name))
		}

		return err
	})
}

// checking is the generation of a workspace of which nothing runs or is to.
func (p *Provider) checking(name v1alpha1.Name) (Generation, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	rec, err := p.cfg.load(name)
	if err != nil {
		return "", err
	}
	if proc := p.live[name]; rec.Running || proc != nil && proc.alive() {
		return "", ErrRunning
	}
	if rec.Generation == "" {
		rec.Generation = Generation(rand.Text())
		err = p.cfg.save(name, rec)
	}

	return rec.Generation, err
}

// touch gives the workspace's folder a new generation.
func (p *Provider) touch(name v1alpha1.Name) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	rec, err := p.cfg.load(name)
	if err != nil {
		return err
	}
	rec.Generation = Generation(rand.Text())

	return p.cfg.save(name, rec)
}

// unmade records a worker that never ran, where there is no record of it,
// so that the folder a clone is made in is one of a workspace.
func (p *Provider) unmade(ctx context.Context, name v1alpha1.Name, labels map[string]string) error {
	start := p.starts.of(string(name))
	if err := lockIn(ctx, start); err != nil {
		return err
	}
	defer start.Unlock()
	p.mu.Lock()
	defer p.mu.Unlock()
	_, err := p.cfg.load(name)
	if !errors.Is(err, v1alpha1.ErrNotFound) || labels[LabelBotName] == "" || labels[LabelBotUID] == "" {
		return err
	}
	if err := os.MkdirAll(filepath.Join(p.cfg.dir(name), "data"), 0o700); err != nil {
		return err
	}

	return p.cfg.save(name, record{Spec: v1alpha1.Spec{Labels: labels}, Unmade: true})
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
		// Each becomes an argument of git.
		for _, commit := range append(r.Brought, r.Base) {
			if commitID.MatchString(commit) {
				kept = append(kept, commit)
			}
		}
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
	case guest.RefusedGitHubRefused:
		return ErrGitHubRefused
	case guest.RefusedGitHubNotFound:
		return ErrGitHubNotFound
	case guest.RefusedGitHubUnreachable:
		return ErrGitHubUnreachable
	case guest.RefusedGitHubDefaultBranch:
		return ErrGitHubDefaultBranch
	case guest.RefusedGitHubPushRejected:
		return ErrGitHubPushRejected
	case guest.RefusedGitHubBranchClash:
		return ErrGitHubBranchClash
	default:
		return fmt.Errorf("the copy was refused: %s", r)
	}
}
