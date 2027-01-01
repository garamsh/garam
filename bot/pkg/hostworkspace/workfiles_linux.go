package hostworkspace

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/hostworkspace/guest"
)

// copyTemps begin the names of the folders of a home that a copy writes in
// before what it makes takes its name.
var copyTemps = []string{cloneTemp}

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
	copying := p.copies.of(string(worker))
	copying.Lock()
	defer copying.Unlock()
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

	return Cloned{Base: bundled.Base}, nil
}

// cloneTemp begins the name of the folder of a home a clone is made in.
const cloneTemp = ".clone-"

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
	case guest.RefusedBadObject:
		return ErrBadObject
	default:
		return fmt.Errorf("the copy was refused: %s", r)
	}
}
