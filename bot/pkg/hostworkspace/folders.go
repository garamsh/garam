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
var folderParts = []string{"data", "home", "engine"}

// Folder is what a removal of a workspace keeps of it.
type Folder struct {
	Name v1alpha1.Name
	// Bot is the Bot the workspace was made for, as its labels name it, and UID that Bot's identity.
	Bot, UID string
	// Path is the folder that holds the workspace's data.
	Path string
	// Bytes is what the parts a removal keeps hold.
	Bytes int64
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
		dir := p.cfg.dir(ws.Name)
		f := Folder{Name: ws.Name, Bot: ws.Spec.Labels[LabelBotName], UID: ws.Spec.Labels[LabelBotUID], Path: filepath.Join(dir, "data")}
		for _, part := range folderParts {
			used, err := sizeOf(filepath.Join(dir, part))
			if err != nil {
				return nil, err
			}
			f.Bytes += used
		}
		folders = append(folders, f)
	}

	return folders, nil
}

// sizeOf is what the files of the folder dir hold, following no link. What the account cannot
// read, and a folder that is not there, count as nothing.
func sizeOf(dir string) (int64, error) {
	var total int64
	err := filepath.WalkDir(dir, func(_ string, entry fs.DirEntry, err error) error {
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
	if !r.Permanent {
		if err := keep(p.cfg.dir(name), rec.Spec.Labels[LabelBotName], r.Conversations); err != nil {
			return fmt.Errorf("remove %s: %w", name, err)
		}
	}

	return p.remove(name)
}

// keep moves what the Bot made in the workspace's folder dir to the trash.
func keep(dir, bot string, conversations bool) error {
	// A name that no part of the folder has, and that says whose it was in the trash.
	staged := filepath.Join(dir, "bot-"+strings.ReplaceAll(bot, string(filepath.Separator), "-"))
	if err := trash.Available(staged); err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	// A move cut short left parts where they were to go from, which are put back first.
	if err := unstage(dir, staged); err != nil {
		return err
	}
	if err := removeSecrets(root); err != nil {
		return fmt.Errorf("remove the secrets: %w", err)
	}
	if conversations {
		if err := removeRecords(root); err != nil {
			return fmt.Errorf("remove the conversations: %w", err)
		}
	}
	if err := os.Mkdir(staged, 0o700); err != nil {
		return err
	}
	for _, part := range folderParts {
		err := os.Rename(filepath.Join(dir, part), filepath.Join(staged, part))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return errors.Join(err, unstage(dir, staged))
		}
	}
	if err := trash.Move(staged, time.Now()); err != nil {
		return errors.Join(err, unstage(dir, staged))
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
