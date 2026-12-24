package daemon

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
	"github.com/garamsh/garam/bot/pkg/trash"
)

// The refusals of a removal of Bot folders (interface 12's DIR-1 to DIR-6).
var (
	// ErrFoldersForbidden is a peer that is admitted but is not the place owner (DIR-1).
	ErrFoldersForbidden = errors.New("the Bots' folders are the place owner's")
	// ErrTrashUnavailable is a folder with no trash it can be moved to (DIR-4).
	ErrTrashUnavailable = errors.New("there is no trash for the folder")
)

// FolderProvider is a workspace provider that keeps each workspace's files in a folder of this PC
// (hostworkspace.Provider is one).
type FolderProvider interface {
	workspace.Provider
	Folders(ctx context.Context) ([]hostworkspace.Folder, error)
	Removable(name workspace.Name) error
	Size(ctx context.Context, name workspace.Name) (int64, error)
	RemoveFolder(ctx context.Context, name workspace.Name, r hostworkspace.Removal) error
}

// BrowserFolders are what the daemon keeps of the Bots' browsers, by their names.
type BrowserFolders interface {
	// Removable reports, as trash.ErrUnavailable, that what the Bot's browser saved cannot go to the
	// trash.
	Removable(bot string) error
	// Remove removes the Bot's browser folder: its profile for good, and what it saved to the trash
	// unless permanent.
	Remove(bot string, permanent bool) error
}

// Folders are the folders the Bots' workspaces keep on this PC (bot ADR 0116).
type Folders interface {
	// Of lists the folders of the Bot name.
	Of(ctx context.Context, name string) ([]v1alpha1.BotFolder, error)
	// Check reports, as ErrTrashUnavailable, that the folders of the Bot name cannot go to the trash.
	// It changes nothing of the Bot, which may be running.
	Check(ctx context.Context, name string) error
	// LeftSize is what is left of the Bot uid holds.
	LeftSize(ctx context.Context, uid string) (int64, error)
	// Remove removes the folders of the stopped Bot name.
	Remove(ctx context.Context, name string, r v1alpha1.FolderRemoval) error
	// Left lists the folders of the Bots the place no longer holds.
	Left(ctx context.Context) ([]v1alpha1.LeftFolder, error)
	// RemoveLeft removes what is left of one of them.
	RemoveLeft(ctx context.Context, r v1alpha1.LeftFolderRemoval) error
}

// NewFolders is the folders of the Bots of svc, which providers hold, with what browsers keeps of
// them and the browsers screens runs for them, either of which may be nil.
func NewFolders(svc Service, providers []WorkspaceProvider, browsers BrowserFolders, screens *ScreenHub) Folders {
	return &botFolders{svc: svc, providers: providers, browsers: browsers, screens: screens}
}

type botFolders struct {
	svc       Service
	providers []WorkspaceProvider
	browsers  BrowserFolders
	screens   *ScreenHub
}

// keptFolder is one workspace's folder, and the provider that holds it.
type keptFolder struct {
	hostworkspace.Folder
	provider FolderProvider
}

// all lists the folder of every workspace a Bot was given.
func (b *botFolders) all(ctx context.Context) ([]keptFolder, error) {
	var folders []keptFolder
	for _, p := range b.providers {
		for _, provider := range []workspace.Provider{p.Provider, p.Isolated} {
			keeper, ok := provider.(FolderProvider)
			if !ok {
				continue
			}
			listed, err := keeper.Folders(ctx)
			if err != nil {
				return nil, fmt.Errorf("list the folders of the %q provider: %w", p.Name, err)
			}
			for _, f := range listed {
				// The two providers of one place may read one state directory.
				if f.Bot == "" || slices.ContainsFunc(folders, func(h keptFolder) bool { return h.Name == f.Name }) {
					continue
				}
				folders = append(folders, keptFolder{Folder: f, provider: keeper})
			}
		}
	}
	return folders, nil
}

// left reports whether the folder's Bot is one the place no longer holds: there is none of its name,
// or the one of its name is another Bot.
func (b *botFolders) left(f keptFolder) (bool, error) {
	_, err := b.svc.Object(v1alpha1.KindBot, f.Bot)
	if errors.Is(err, ErrNotFound) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	// AccessBot gives a running Bot its identity, and answers none for a stopped one, whose identity
	// is read as held.
	if _, _, err := b.svc.AccessBot(f.Bot); err != nil {
		return false, err
	}
	uid, held := b.svc.BotUID(f.Bot)
	return held && uid != f.UID, nil
}

// matching lists the folders keep answers for, which is asked whether each is left.
func (b *botFolders) matching(ctx context.Context, keep func(f keptFolder, left bool) bool) ([]keptFolder, error) {
	all, err := b.all(ctx)
	if err != nil {
		return nil, err
	}
	var matched []keptFolder
	for _, f := range all {
		left, err := b.left(f)
		if err != nil {
			return nil, err
		}
		if keep(f, left) {
			matched = append(matched, f)
		}
	}
	return matched, nil
}

func (b *botFolders) of(ctx context.Context, name string) ([]keptFolder, error) {
	if _, err := b.svc.Object(v1alpha1.KindBot, name); err != nil {
		return nil, err
	}
	return b.matching(ctx, func(f keptFolder, left bool) bool { return f.Bot == name && !left })
}

func (b *botFolders) Of(ctx context.Context, name string) ([]v1alpha1.BotFolder, error) {
	folders, err := b.of(ctx, name)
	if err != nil {
		return nil, err
	}
	answer := make([]v1alpha1.BotFolder, 0, len(folders))
	for _, f := range folders {
		answer = append(answer, v1alpha1.BotFolder{Path: f.Path})
	}
	return answer, nil
}

func (b *botFolders) Remove(ctx context.Context, name string, r v1alpha1.FolderRemoval) error {
	entry, err := b.svc.Object(v1alpha1.KindBot, name)
	if err != nil {
		return err
	}
	if !entry.Stopped {
		return fmt.Errorf("%w: it has not stopped", ErrBotBusy)
	}
	// No task begins while the folders go.
	release := b.svc.HoldTasks(name)
	defer release()
	folders, err := b.of(ctx, name)
	if err != nil {
		return err
	}
	return b.remove(ctx, folders, name, hostworkspace.Removal{Permanent: r.Permanent, Conversations: r.Conversations})
}

func (b *botFolders) Left(ctx context.Context) ([]v1alpha1.LeftFolder, error) {
	folders, err := b.matching(ctx, func(_ keptFolder, left bool) bool { return left })
	if err != nil {
		return nil, err
	}
	slices.SortFunc(folders, func(x, y keptFolder) int {
		return cmp.Or(cmp.Compare(x.Bot, y.Bot), cmp.Compare(x.UID, y.UID), cmp.Compare(x.Name, y.Name))
	})
	answer := []v1alpha1.LeftFolder{}
	for _, f := range folders {
		if n := len(answer); n > 0 && answer[n-1].Bot == f.Bot && answer[n-1].UID == f.UID {
			continue
		}
		answer = append(answer, v1alpha1.LeftFolder{Bot: f.Bot, UID: f.UID, Path: f.Path})
	}
	return answer, nil
}

func (b *botFolders) Check(ctx context.Context, name string) error {
	folders, err := b.of(ctx, name)
	if err != nil {
		return err
	}
	return b.removable(folders, name)
}

func (b *botFolders) LeftSize(ctx context.Context, uid string) (int64, error) {
	folders, err := b.matching(ctx, func(f keptFolder, left bool) bool { return left && f.UID == uid })
	if err != nil {
		return 0, err
	}
	var total int64
	for _, f := range folders {
		size, err := f.provider.Size(ctx, f.Name)
		if err != nil {
			return 0, fmt.Errorf("measure the folder of %s: %w", f.Name, err)
		}
		total += size
	}
	return total, nil
}

// removable reports, as ErrTrashUnavailable, that one of folders, or the browser folder of the Bot
// browser, none where it is empty, cannot go to the trash.
func (b *botFolders) removable(folders []keptFolder, browser string) error {
	for _, f := range folders {
		if err := f.provider.Removable(f.Name); err != nil {
			return trashRefusal(err)
		}
	}
	if browser != "" && b.browsers != nil {
		if err := b.browsers.Removable(browser); err != nil {
			return trashRefusal(err)
		}
	}
	return nil
}

func (b *botFolders) RemoveLeft(ctx context.Context, r v1alpha1.LeftFolderRemoval) error {
	folders, err := b.matching(ctx, func(f keptFolder, left bool) bool { return left && f.UID == r.UID })
	if err != nil || len(folders) == 0 {
		return err
	}
	// The browser's folder goes by the Bot's name, so it stays where another Bot has the name now.
	browser := folders[0].Bot
	if _, err := b.svc.Object(v1alpha1.KindBot, browser); !errors.Is(err, ErrNotFound) {
		browser = ""
	}
	return b.remove(ctx, folders, browser, hostworkspace.Removal{Permanent: r.Permanent})
}

// remove stops each workspace of folders and removes it, and the browser folder of the Bot browser,
// none where it is empty. Each is asked whether it can go to the trash before any is changed.
func (b *botFolders) remove(ctx context.Context, folders []keptFolder, browser string, r hostworkspace.Removal) error {
	for _, f := range folders {
		if err := halt(ctx, f.provider, f.Name); err != nil {
			return fmt.Errorf("%w: the workspace could not be seen to stop: %v", ErrNotKept, err)
		}
	}
	if !r.Permanent {
		if err := b.removable(folders, browser); err != nil {
			return err
		}
	}
	if browser != "" && b.screens != nil {
		b.screens.drop(browser)
	}
	for _, f := range folders {
		if err := f.provider.RemoveFolder(ctx, f.Name, r); err != nil {
			return trashRefusal(err)
		}
	}
	if browser != "" && b.browsers != nil {
		if err := b.browsers.Remove(browser, r.Permanent); err != nil {
			return trashRefusal(err)
		}
	}
	return nil
}

func trashRefusal(err error) error {
	if errors.Is(err, trash.ErrUnavailable) {
		return fmt.Errorf("%w: %v", ErrTrashUnavailable, err)
	}
	return fmt.Errorf("%w: %v", ErrNotKept, err)
}

// WithFolders serves the Bots' folders through f (DIR-1). Without it the daemon holds none.
func WithFolders(f Folders) HandlerOption { return func(h *handler) { h.folders = f } }

// folderOwner serves a folder route to the uids that name the place owner alone (DIR-1).
func (h *handler) folderOwner(owners []int, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !v1alpha1.Admitted(r.Context(), owners) {
			h.fail(w, r, ErrFoldersForbidden)
			return
		}
		next(w, r)
	}
}

// botFolderList answers the folders of one Bot (DIR-2).
func (h *handler) botFolderList(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	list := v1alpha1.BotFolderList{Folders: []v1alpha1.BotFolder{}}
	if h.folders == nil {
		if _, err := h.svc.Object(v1alpha1.KindBot, name); err != nil {
			h.fail(w, r, err)
			return
		}
	} else {
		folders, err := h.folders.Of(r.Context(), name)
		if err != nil {
			h.fail(w, r, err)
			return
		}
		list.Folders = folders
	}
	answer(w, http.StatusOK, list)
}

// checkBotFolders answers whether the folders of one Bot can go to the trash (DIR-7).
func (h *handler) checkBotFolders(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	var err error
	if h.folders == nil {
		_, err = h.svc.Object(v1alpha1.KindBot, name)
	} else {
		err = h.folders.Check(r.Context(), name)
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// leftFolderSize answers what is left of one Bot holds (DIR-8).
func (h *handler) leftFolderSize(w http.ResponseWriter, r *http.Request) {
	var size v1alpha1.LeftFolderSize
	if h.folders != nil {
		var err error
		if size.Bytes, err = h.folders.LeftSize(r.Context(), r.PathValue("uid")); err != nil {
			h.fail(w, r, err)
			return
		}
	}
	answer(w, http.StatusOK, size)
}

// removeBotFolders removes the folders of one Bot (DIR-3).
func (h *handler) removeBotFolders(w http.ResponseWriter, r *http.Request) {
	var removal v1alpha1.FolderRemoval
	if err := decode(r, &removal); err != nil {
		h.fail(w, r, err)
		return
	}
	name := r.PathValue("name")
	var err error
	if h.folders == nil {
		_, err = h.svc.Object(v1alpha1.KindBot, name)
	} else {
		// A removal begun is finished though its caller hangs up.
		err = h.folders.Remove(context.WithoutCancel(r.Context()), name, removal)
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// leftFolders answers what is left of Bots the place no longer holds (DIR-5).
func (h *handler) leftFolders(w http.ResponseWriter, r *http.Request) {
	list := v1alpha1.LeftFolderList{Items: []v1alpha1.LeftFolder{}}
	if h.folders != nil {
		items, err := h.folders.Left(r.Context())
		if err != nil {
			h.fail(w, r, err)
			return
		}
		list.Items = items
	}
	answer(w, http.StatusOK, list)
}

// removeLeftFolders removes what is left of one of them (DIR-6).
func (h *handler) removeLeftFolders(w http.ResponseWriter, r *http.Request) {
	var removal v1alpha1.LeftFolderRemoval
	if err := decode(r, &removal); err != nil {
		h.fail(w, r, err)
		return
	}
	if removal.UID == "" {
		h.fail(w, r, fmt.Errorf("%w: uid names whose folders go", ErrInvalidRequest))
		return
	}
	if h.folders != nil {
		if err := h.folders.RemoveLeft(context.WithoutCancel(r.Context()), removal); err != nil {
			h.fail(w, r, err)
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}
