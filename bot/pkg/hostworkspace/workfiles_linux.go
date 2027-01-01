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
	default:
		return fmt.Errorf("the copy was refused: %s", r)
	}
}
