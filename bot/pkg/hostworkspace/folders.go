package hostworkspace

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/trash"
)

// folderParts are the parts of a workspace's folder that hold what the Bot made: its data, with its
// memory and files, its HOME and its engine's folder. The rest is the provider's and is never kept.
var folderParts = []string{"data", "home", "engine", "claude", "claude-adapter"}

// Folder is what a removal of a workspace keeps of it.
type Folder struct {
	Name v1alpha1.Name
	// Bot is the Bot the workspace was made for, as its labels name it, and UID that Bot's identity.
	Bot, UID string
	// Path is the folder that holds the workspace's data.
	Path string
}

// Removal says how a workspace's folder is removed.
type Removal struct {
	// Permanent removes everything for good, where there is no trash or the person asked for it.
	Permanent bool
	// Conversations removes the engines' records of their conversations first, so that the trash
	// holds none.
	Conversations bool
}

// LabelBotUID is the label that names the identity of the Bot a workspace is of.
const LabelBotUID = "bot.garam.sh/bot-uid"

// Folders answers the folder of each workspace of the place.
func (p *Provider) Folders(ctx context.Context) ([]Folder, error) {
	workspaces, err := p.List(ctx)
	if err != nil {
		return nil, err
	}
	folders := make([]Folder, 0, len(workspaces))
	for _, ws := range workspaces {
		// A sharer has no data of its own, only the folder of what it has beside its home's.
		path := filepath.Join(p.cfg.dir(ws.Name), "data")
		if ws.Spec.HomeOf != "" {
			path = p.cfg.dir(ws.Name)
		}
		folders = append(folders, Folder{Name: ws.Name, Bot: ws.Spec.Labels[LabelBotName], UID: ws.Spec.Labels[LabelBotUID], Path: path})
	}

	return folders, nil
}

// Size is what the parts of the workspace name that a removal keeps hold. It reads every file's size,
// so it takes as long as the folder is large, and ends where ctx does.
func (p *Provider) Size(ctx context.Context, name v1alpha1.Name) (int64, error) {
	if _, err := v1alpha1.ParseName(string(name)); err != nil {
		return 0, err
	}
	rec, err := p.cfg.load(name)
	if err != nil {
		return 0, err
	}
	dir := p.cfg.dir(name)
	var total int64
	// A move cut short left parts where they were to go from.
	for _, from := range []string{dir, stagedIn(dir, rec.Spec.Labels[LabelBotName])} {
		for _, part := range folderParts {
			used, err := sizeOf(ctx, filepath.Join(from, part))
			if err != nil {
				return 0, err
			}
			total += used
		}
	}

	return total, nil
}

// SizeOf is what the files of the folder dir hold, as Size counts them.
func SizeOf(ctx context.Context, dir string) (int64, error) { return sizeOf(ctx, dir) }

// sizeOf is what the files of the folder dir hold, following no link. What the account cannot
// read, and a folder that is not there, count as nothing.
func sizeOf(ctx context.Context, dir string) (int64, error) {
	var total int64
	err := filepath.WalkDir(dir, func(_ string, entry fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrPermission) {
			return nil
		}
		if err != nil || !entry.Type().IsRegular() {
			return err
		}
		info, err := entry.Info()
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		total += info.Size()

		return nil
	})

	return total, err
}

// Removable reports, as trash.ErrUnavailable, that the folder of the workspace name cannot go to the
// trash. A removal of several asks it of each before it changes any.
func (p *Provider) Removable(name v1alpha1.Name) error {
	if _, err := v1alpha1.ParseName(string(name)); err != nil {
		return err
	}
	if _, err := p.cfg.load(name); err != nil {
		return err
	}

	return trash.Available(filepath.Join(p.cfg.dir(name), "removed"))
}

// Holds answers ErrMounted where something is mounted inside the folder of the workspace name, which
// a removal would reach into.
func (p *Provider) Holds(name v1alpha1.Name) error {
	if _, err := v1alpha1.ParseName(string(name)); err != nil {
		return err
	}

	return Mounted(p.cfg.dir(name))
}

// RemoveFolder removes the stopped workspace name. Unless r is permanent, the parts of its folder
// that hold what the Bot made go to the trash, as one folder named after the Bot, once every secret
// in them is removed for good (bot ADR 0116). A move that fails leaves the workspace, and done again
// it goes on. A name with no workspace is removed already.
func (p *Provider) RemoveFolder(ctx context.Context, name v1alpha1.Name, r Removal) error {
	if _, err := v1alpha1.ParseName(string(name)); err != nil {
		return err
	}
	start := p.starts.of(string(name))
	if err := lockIn(ctx, start); err != nil {
		return err
	}
	defer start.Unlock()
	p.mu.Lock()
	rec, err := p.cfg.load(name)
	proc := p.live[name]
	p.mu.Unlock()
	if errors.Is(err, v1alpha1.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if rec.Running || proc != nil && proc.alive() {
		return fmt.Errorf("remove %s: it has not stopped", name)
	}
	home := p.homes.of(string(name))
	if err := lockIn(ctx, home); err != nil {
		return err
	}
	defer home.Unlock()
	if err := p.unshared(name); err != nil {
		return fmt.Errorf("remove %s: %w", name, err)
	}
	if err := Mounted(p.cfg.dir(name)); err != nil {
		return fmt.Errorf("remove %s: %w", name, err)
	}
	if !r.Permanent {
		if err := keep(p.cfg.dir(name), rec.Spec.Labels[LabelBotName], r.Conversations); err != nil {
			return fmt.Errorf("remove %s: %w", name, err)
		}
	}

	return p.remove(name)
}

// moveToTrash is the move of a folder into the trash, which a test makes fail.
var moveToTrash = trash.Move

// stagedIn is where the parts of the workspace's folder dir are put together to go to the trash: a
// name no part of the folder has, and that says in the trash whose it was.
func stagedIn(dir, bot string) string {
	return filepath.Join(dir, "bot-"+strings.ReplaceAll(bot, string(filepath.Separator), "-"))
}

// restore puts back what a move to the trash that was cut short left staged in the workspace name.
// The caller holds the workspace's lock of p.starts.
func (p *Provider) restore(name v1alpha1.Name) error {
	p.mu.Lock()
	rec, err := p.cfg.load(name)
	p.mu.Unlock()
	if err != nil {
		return err
	}
	dir := p.cfg.dir(name)

	return unstage(dir, stagedIn(dir, rec.Spec.Labels[LabelBotName]))
}

// keep moves what the Bot made in the workspace's folder dir to the trash. Every rename that can be
// taken back is made before anything is removed for good.
func keep(dir, bot string, conversations bool) error {
	staged := stagedIn(dir, bot)
	// A move cut short left parts where they were to go from, which are put back first.
	if err := unstage(dir, staged); err != nil {
		return err
	}
	if err := trash.Available(staged); err != nil {
		return err
	}
	if err := os.Mkdir(staged, 0o700); err != nil {
		return err
	}
	moved := false
	for _, part := range folderParts {
		err := os.Rename(filepath.Join(dir, part), filepath.Join(staged, part))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return errors.Join(err, unstage(dir, staged))
		}
		moved = true
	}
	// Nothing is left where an earlier removal ended after its move.
	if !moved {
		return os.Remove(staged)
	}
	if err := strip(staged, conversations); err != nil {
		return errors.Join(err, unstage(dir, staged))
	}
	if err := moveToTrash(staged, time.Now()); err != nil {
		return errors.Join(err, unstage(dir, staged))
	}

	return nil
}

// strip removes for good what in the folder staged does not go to the trash.
func strip(staged string, conversations bool) error {
	root, err := os.OpenRoot(staged)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	if err := removeSecrets(root); err != nil {
		return fmt.Errorf("remove the secrets: %w", err)
	}
	if conversations {
		if err := removeRecords(root); err != nil {
			return fmt.Errorf("remove the conversations: %w", err)
		}
	}

	return nil
}

// unstage puts the parts in staged back into dir and removes staged.
func unstage(dir, staged string) error {
	if _, err := os.Lstat(staged); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	for _, part := range folderParts {
		err := os.Rename(filepath.Join(staged, part), filepath.Join(dir, part))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}

	return os.Remove(staged)
}
