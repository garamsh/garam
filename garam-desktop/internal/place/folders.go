package place

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"

	"github.com/garamsh/garam/lib/errorx"
)

// foldersSince is the release that added a Bot's folders (DIR-1,
// VER-3).
const foldersSince = "0.37.0"

// ErrTrashUnavailable is a folder the PC has no trash for: nothing of it
// was changed, and it goes for good only where the person says so
// (DIR-4).
var ErrTrashUnavailable = errorx.New(errorx.KindFailedPrecondition,
	"the folders cannot be moved to the trash")

// ErrFolderMounted is a folder with something mounted inside it, such as
// another disk, which the daemon does not reach into (DIR-4).
var ErrFolderMounted = errorx.New(errorx.KindFailedPrecondition,
	"something is mounted inside a bot's folder")

// DeleteStep is the step a delete ended in, once the Bot had stopped.
type DeleteStep string

// The steps of a delete after the stop, in their order.
const (
	StepFolders DeleteStep = "folders"
	StepChat    DeleteStep = "chat"
	StepSecrets DeleteStep = "secrets"
	StepBot     DeleteStep = "bot"
)

// StepError is a delete that failed in Step: the Bot stays stopped, what
// the steps before it removed is gone, and it can be asked again.
type StepError struct {
	Step DeleteStep
	Err  error
}

func (e *StepError) Error() string { return "delete: " + string(e.Step) + ": " + e.Err.Error() }

func (e *StepError) Unwrap() error { return e.Err }

// ErrFoldersKept is a removal the daemon could not carry out: the folders
// and the Bot stay, and it can be asked again.
var ErrFoldersKept = errorx.NewWithCode(errorx.KindUnavailable,
	"place.folders_kept", "remove the bot's folders", nil)

// FolderRemoval says how a Bot's folders are removed. The zero value
// moves them to the trash.
type FolderRemoval struct {
	// Conversations removes the engines' records of its conversations
	// first, so that the trash holds none.
	Conversations bool `json:"conversations"`
	// Permanent removes the folders for good.
	Permanent bool `json:"permanent"`
}

// LeftFolder is what the PC keeps of a Bot the place no longer holds.
type LeftFolder struct {
	// Bot is the name the Bot had, and UID its identity.
	Bot string `json:"bot"`
	UID string `json:"uid"`
	// Kept says the Bot is still here, and this is the second work folder
	// the daemon keeps of it (DIR-9), with no UID and nothing to remove.
	Kept bool `json:"kept,omitempty"`
}

// CheckRemoval reports, before anything of the Bot name is deleted,
// whether its folders can be removed as asked: ErrUnsupported where the
// daemon is too old, and ErrTrashUnavailable where they are to go to a
// trash that cannot take them (DIR-7). It stops and changes nothing.
func (c *Client) CheckRemoval(ctx context.Context, name string, permanent bool) error {
	if permanent {
		return c.requires(ctx, foldersSince)
	}
	check := func(name string) error {
		return c.folders(ctx, http.MethodPost, objectPath(v1alpha1.KindBot, name)+"/folders/check", nil, nil)
	}
	if err := check(name); err != nil {
		return err
	}
	// Its workers' folders go with its own.
	workers, err := c.workers(ctx, name)
	if err != nil {
		return err
	}
	for _, w := range workers {
		if err := check(w); err != nil {
			return err
		}
	}
	return nil
}

// BotFolders lists the folders that hold the data of the Bot name
// (DIR-2).
func (c *Client) BotFolders(ctx context.Context, name string) ([]string, error) {
	var list v1alpha1.BotFolderList
	if err := c.folders(ctx, http.MethodGet, objectPath(v1alpha1.KindBot, name)+"/folders", nil, &list); err != nil {
		return nil, err
	}
	paths := make([]string, 0, len(list.Folders))
	for _, f := range list.Folders {
		paths = append(paths, f.Path)
	}
	return paths, nil
}

// removeBotFolders removes the folders of the stopped Bot name (DIR-3).
func (c *Client) removeBotFolders(ctx context.Context, name string, r FolderRemoval) error {
	return kept(c.folders(ctx, http.MethodPost, objectPath(v1alpha1.KindBot, name)+"/folders/remove",
		v1alpha1.FolderRemoval{Permanent: r.Permanent, Conversations: r.Conversations}, nil))
}

// kept is err as ErrFoldersKept, unless it already says what the person
// can do about it.
func kept(err error) error {
	if err == nil {
		return nil
	}
	for _, known := range []error{ErrTrashUnavailable, ErrFolderMounted, ErrUnsupported, ErrNotAdmitted, ErrUnreachable, ErrNotFound} {
		if errors.Is(err, known) {
			return err
		}
	}
	return fmt.Errorf("%w: %w", ErrFoldersKept, err)
}

// LeftFolders lists what is left of the Bots the place no longer holds
// (DIR-5), then the Bots with a second work folder kept aside (DIR-9).
func (c *Client) LeftFolders(ctx context.Context) ([]LeftFolder, error) {
	var list v1alpha1.LeftFolderList
	if err := c.folders(ctx, http.MethodGet, v1alpha1.Prefix+"/folders", nil, &list); err != nil {
		return nil, err
	}
	left := make([]LeftFolder, 0, len(list.Items))
	for _, f := range list.Items {
		left = append(left, LeftFolder{Bot: f.Bot, UID: f.UID})
	}
	for _, f := range list.Kept {
		left = append(left, LeftFolder{Bot: f.Bot, Kept: true})
	}
	return left, nil
}

// LeftFolderSize is what is left of the Bot uid holds (DIR-8).
func (c *Client) LeftFolderSize(ctx context.Context, uid string) (int64, error) {
	var size v1alpha1.LeftFolderSize
	path := v1alpha1.Prefix + "/folders/" + url.PathEscape(uid) + "/size"
	if err := c.folders(ctx, http.MethodGet, path, nil, &size); err != nil {
		return 0, err
	}
	return size.Bytes, nil
}

// RemoveLeftFolders removes what is left of the Bot uid (DIR-6).
func (c *Client) RemoveLeftFolders(ctx context.Context, uid string, permanent bool) error {
	return kept(c.folders(ctx, http.MethodPost, v1alpha1.Prefix+"/folders/remove",
		v1alpha1.LeftFolderRemoval{UID: uid, Permanent: permanent}, nil))
}

// folders makes one call of the folders' routes, giving it body where
// there is one and reading its answer into out where there is one.
func (c *Client) folders(ctx context.Context, method, path string, body, out any) error {
	if err := c.requires(ctx, foldersSince); err != nil {
		return err
	}
	var encoded []byte
	if body != nil {
		var err error
		if encoded, err = json.Marshal(body); err != nil {
			return err
		}
	}
	a, err := sendBody(ctx, method, path, nil, nil, encoded)
	if err != nil {
		return err
	}
	want := http.StatusNoContent
	if out != nil {
		want = http.StatusOK
	}
	if a.status != want {
		return a.failure(method, path)
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(a.body, out); err != nil {
		return errors.Join(ErrUnreachable, fmt.Errorf("read the folders: %w", err))
	}
	return nil
}
