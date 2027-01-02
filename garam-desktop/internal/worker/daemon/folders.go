package daemon

import (
	"context"
	"errors"
	"fmt"

	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/worker"
)

// Folders is worker.Folders over the daemon's local API. A worker's
// folder is the home of its side Bot.
type Folders struct {
	client *place.Client
}

var _ worker.Folders = (*Folders)(nil)

// NewFolders returns the Folders of the daemon client asks.
func NewFolders(client *place.Client) *Folders {
	return &Folders{client: client}
}

// Clone implements worker.Folders.
func (f *Folders) Clone(ctx context.Context, w worker.Worker, c worker.Clone) (string, error) {
	return f.client.Clone(ctx, w.SideBot, place.CloneOrder{Folder: c.Folder, Branch: c.Branch, Name: c.Name})
}

// Take implements worker.Folders. Where p names no files, it takes the
// branch the clone was made on for the worker, which is named after its
// side Bot (WFIL-2).
func (f *Folders) Take(ctx context.Context, w worker.Worker, p worker.Pick) (worker.Taking, error) {
	order := place.TakeOrder{Clone: p.Clone, Files: p.Files, As: p.As}
	if len(p.Files) == 0 {
		order.Branch = "worker/" + w.SideBot
	}
	taken, err := f.client.Take(ctx, w.SideBot, order)
	if err != nil {
		return worker.Taking{}, err
	}
	return worker.Taking{Base: taken.Base, Commit: taken.Commit}, nil
}

// Unsaved implements worker.Folders. It never answers worker.ErrGone: no
// refusal of the daemon, not even one that finds no folder or no Bot,
// says that nothing is left to keep. One that finds no folder answers
// worker.ErrNoFolder as well. A daemon too old to look is not asked.
func (f *Folders) Unsaved(ctx context.Context, w worker.Worker) (worker.Unsaved, error) {
	files, err := f.client.Unsaved(ctx, w.SideBot)
	switch {
	case errors.Is(err, place.ErrNoHome):
		return worker.Unsaved{}, fmt.Errorf("%w: %w", worker.ErrNoFolder, err)
	case err != nil:
		return worker.Unsaved{}, err
	}
	u := worker.Unsaved{
		Proved: files.Proved, Files: files.Files, More: files.More,
		Unreadable: files.Unreadable, Bytes: files.Bytes, Checked: files.Checked,
	}
	for _, r := range files.Repositories {
		u.Clones = append(u.Clones, worker.UnsavedClone{Path: r.Path, Reasons: r.Reasons, Unreadable: r.Unreadable})
	}
	return u, nil
}

// Remove implements worker.Folders.
func (f *Folders) Remove(ctx context.Context, sideBot string) error {
	return f.client.DeleteSide(ctx, sideBot)
}

// RemoveChecked implements worker.Folders. The side Bot is deleted only
// after the daemon has removed its folder as checked saw it, since
// deleting the Bot removes whatever the folder holds.
func (f *Folders) RemoveChecked(ctx context.Context, sideBot, checked string) error {
	if err := f.client.RemoveUnsaved(ctx, sideBot, checked); err != nil {
		return err
	}
	return f.Remove(ctx, sideBot)
}
