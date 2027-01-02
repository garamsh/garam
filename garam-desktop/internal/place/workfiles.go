package place

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"

	"github.com/garamsh/garam/lib/errorx"
)

// workFilesSince is the release that carries the files of a worker
// (WFIL-1).
const workFilesSince = "0.69.0"

// What the daemon refuses of a worker's files (WFIL-6). ErrNoHome says
// only that no folder was found, and is leave to delete nothing.
var (
	ErrWorkerBusy       = workFilesRefusal("the worker has not stopped")
	ErrNoRepository     = workFilesRefusal("the folder holds no repository")
	ErrNoBranch         = workFilesRefusal("the repository has no such branch")
	ErrNoClone          = workFilesRefusal("no such clone was made")
	ErrNoFile           = workFilesRefusal("no such file")
	ErrCloneExists      = workFilesRefusal("the name is taken")
	ErrCloneTooLarge    = workFilesRefusal("the branch is too large to copy")
	ErrNoRoom           = workFilesRefusal("the disk has too little room")
	ErrBadHistory       = workFilesRefusal("the branch's history cannot be copied")
	ErrBranchCheckedOut = workFilesRefusal("the branch is checked out")
	ErrBranchRewritten  = workFilesRefusal("the branch's history was rewritten")
	ErrFolderChanged    = workFilesRefusal("the folder may have changed since it was checked")
)

func workFilesRefusal(message string) error {
	return errorx.New(errorx.KindFailedPrecondition, message)
}

var workFilesRefusals = map[string]error{
	v1alpha1.ErrNoHome:           ErrNoHome,
	v1alpha1.ErrBotBusy:          ErrWorkerBusy,
	v1alpha1.ErrNoRepository:     ErrNoRepository,
	v1alpha1.ErrNoBranch:         ErrNoBranch,
	v1alpha1.ErrNoClone:          ErrNoClone,
	v1alpha1.ErrNoFile:           ErrNoFile,
	v1alpha1.ErrCloneExists:      ErrCloneExists,
	v1alpha1.ErrCloneTooLarge:    ErrCloneTooLarge,
	v1alpha1.ErrNoRoom:           ErrNoRoom,
	v1alpha1.ErrBadHistory:       ErrBadHistory,
	v1alpha1.ErrBranchCheckedOut: ErrBranchCheckedOut,
	v1alpha1.ErrBranchRewritten:  ErrBranchRewritten,
	v1alpha1.ErrFolderChanged:    ErrFolderChanged,
}

type (
	// CloneOrder asks for a clone of one branch of a repository of the
	// Bot worked for in the worker's home (WFIL-2).
	CloneOrder = v1alpha1.CloneRequest
	// TakeOrder asks for a clone's branch, or files of it, to be brought
	// to the Bot worked for (WFIL-3).
	TakeOrder = v1alpha1.TakeRequest
	// Taken is what was brought.
	Taken = v1alpha1.TakeAnswer
	// WorkerFiles is what in a worker's home is nowhere else (WFIL-4).
	WorkerFiles = v1alpha1.Unsaved
)

// Clone makes o in the home of the worker and answers the commit it
// begins at.
func (c *Client) Clone(ctx context.Context, worker string, o CloneOrder) (string, error) {
	var made v1alpha1.CloneAnswer
	err := c.workFiles(ctx, http.MethodPost, worker, "/clones", o, &made)
	return made.Base, err
}

// Take brings o from the worker's home to the Bot it works for.
func (c *Client) Take(ctx context.Context, worker string, o TakeOrder) (Taken, error) {
	var taken Taken
	err := c.workFiles(ctx, http.MethodPost, worker, "/take", o, &taken)
	return taken, err
}

// Unsaved looks at what in the home of the stopped worker is nowhere
// else. Only an answer with no error proves anything.
func (c *Client) Unsaved(ctx context.Context, worker string) (WorkerFiles, error) {
	var files WorkerFiles
	if err := c.workFiles(ctx, http.MethodGet, worker, "/unsaved", nil, &files); err != nil {
		return WorkerFiles{}, err
	}
	return files, nil
}

// RemoveUnsaved removes the home of the stopped worker as the check
// checked saw it: the daemon refuses where it may have changed since
// (WFIL-5). The worker's Bot stays.
func (c *Client) RemoveUnsaved(ctx context.Context, worker, checked string) error {
	return c.workFiles(ctx, http.MethodPost, worker, "/unsaved/remove",
		v1alpha1.CheckedRemoval{Checked: checked}, nil)
}

// workFiles makes one call of the routes of a worker's files, giving it
// body where there is one and reading its answer into out where there is
// one.
func (c *Client) workFiles(ctx context.Context, method, worker, route string, body, out any) error {
	if err := c.requires(ctx, workFilesSince); err != nil {
		return err
	}
	var encoded []byte
	if body != nil {
		var err error
		if encoded, err = json.Marshal(body); err != nil {
			return err
		}
	}
	path := objectPath(v1alpha1.KindBot, worker) + route
	a, err := sendBody(ctx, method, path, nil, nil, encoded)
	if err != nil {
		return err
	}
	want := http.StatusNoContent
	if out != nil {
		want = http.StatusOK
	}
	if a.status != want {
		var refused v1alpha1.Error
		_ = json.Unmarshal(a.body, &refused)
		if known, ok := workFilesRefusals[refused.Error]; ok {
			// A bot may be told the refusal, which the request is no part of.
			slog.WarnContext(ctx, "the daemon refused a call of a worker's files", "error", a.failure(method, path))
			return known
		}
		return a.failure(method, path)
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(a.body, out); err != nil {
		return fmt.Errorf("%w: read the worker's files: %w", ErrUnreachable, err)
	}
	return nil
}
