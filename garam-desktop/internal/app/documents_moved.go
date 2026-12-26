package app

import (
	"cmp"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/lib/errorx"
)

// MovedMark is the file, in the Cowork's folder, that says the hub's
// documents were moved into it. A name that starts with a dot is no
// node's.
const MovedMark = ".documents-moved"

// CoworkKeeper keeps a node made before the Cowork held it, with its
// history (disk.Store.Keep).
type CoworkKeeper interface {
	// KeepUnder keeps n in the page parentID, the top where it is empty.
	KeepUnder(parentID string, n document.Node, history []document.NodeVersion) (document.Node, error)
	Location() string
}

// MoveDocuments moves the hub's documents and folders into the personal
// Cowork once (ADR-0300): a folder becomes a drawer, a document a page
// in its folder's drawer, or at the top, and a canvas document a canvas.
// Each keeps its ID, its author, its last editor, its times and its
// versions, so what names it still finds it. Drawers nest at most
// MaxDrawerDepth deep, so what a deeper folder holds goes in its deepest
// ancestor that is a drawer. A folder's rules, which a personal Cowork
// does not have, are not kept, and a canvas's images stay in the hub
// under its ID. Where the move is cut short, the next start moves what
// is left; once done, it is marked, and the hub's documents, which the
// bots' document tools still reach, are not moved again.
func MoveDocuments(ctx context.Context, documents document.Service, cowork CoworkKeeper) error {
	mark := filepath.Join(cowork.Location(), MovedMark)
	if _, err := os.Lstat(mark); err == nil {
		return nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return errorx.Wrap(err, "read whether the documents were moved")
	}
	folders, _, err := documents.Folders(ctx)
	if err != nil {
		return err
	}
	drawers, err := moveFolders(folders, cowork)
	if err != nil {
		return err
	}
	list, err := documents.List(ctx)
	if err != nil {
		return err
	}
	slices.SortStableFunc(list, func(a, b document.Summary) int {
		return cmp.Or(a.CreatedAt.Compare(b.CreatedAt), cmp.Compare(a.ID, b.ID))
	})
	for _, s := range list {
		if err := moveDocument(ctx, documents, cowork, s, drawers[s.Folder]); err != nil {
			return err
		}
	}
	if err := os.WriteFile(mark, nil, 0o600); err != nil {
		return errorx.Wrap(err, "mark the documents moved")
	}
	return nil
}

// moveFolders keeps each folder as a drawer, a parent before what it
// holds, and answers the ID of the drawer each folder's documents go
// in, by folder ID.
func moveFolders(folders []document.Folder, cowork CoworkKeeper) (map[string]string, error) {
	byID := make(map[string]document.Folder, len(folders))
	for _, f := range folders {
		byID[f.ID] = f
	}
	slices.SortStableFunc(folders, func(a, b document.Folder) int {
		return cmp.Or(a.CreatedAt.Compare(b.CreatedAt), cmp.Compare(a.ID, b.ID))
	})
	ids := map[string]string{"": ""}
	depths := map[string]int{"": 0}
	var place func(f document.Folder, seen map[string]bool) error
	place = func(f document.Folder, seen map[string]bool) error {
		if _, ok := ids[f.ID]; ok {
			return nil
		}
		parent, ok := byID[f.Parent]
		if !ok || seen[f.ID] {
			// A parent that is gone, or a loop, puts the folder at the
			// top.
			f.Parent = ""
		} else {
			seen[f.ID] = true
			if err := place(parent, seen); err != nil {
				return err
			}
			if _, ok := ids[f.ID]; ok {
				return nil
			}
		}
		if depths[f.Parent] >= document.MaxDrawerDepth {
			ids[f.ID], depths[f.ID] = ids[f.Parent], depths[f.Parent]
			return nil
		}
		dr := document.DefaultDrawer()
		at := f.CreatedAt.UTC()
		kept, err := cowork.KeepUnder(ids[f.Parent], document.Node{
			ID: f.ID, Name: document.NameFrom(f.Name, document.UntitledFolder),
			Type: document.NodeDrawer, Properties: document.Properties{}, Drawer: &dr,
			Author: f.Creator, Editor: f.Creator, Version: 1, CreatedAt: at, ChangedAt: at,
		}, []document.NodeVersion{{Version: 1, Kind: document.VersionCreate, Editor: f.Creator, At: at}})
		if err != nil {
			return err
		}
		ids[f.ID], depths[f.ID] = kept.ID, depths[f.Parent]+1
		return nil
	}
	for _, f := range folders {
		if err := place(f, map[string]bool{}); err != nil {
			return nil, err
		}
	}
	return ids, nil
}

// moveDocument keeps the document s as a page or a canvas in the drawer
// at parent, with every version as it was.
func moveDocument(ctx context.Context, documents document.Service, cowork CoworkKeeper, s document.Summary, parent string) error {
	d, err := documents.Get(ctx, s.ID)
	if errors.Is(err, document.ErrUnknown) {
		return nil
	}
	if err != nil {
		return err
	}
	versions, err := documents.History(ctx, d.ID)
	if err != nil {
		return err
	}
	history := make([]document.NodeVersion, 0, len(versions))
	for _, v := range versions {
		full, err := documents.Version(ctx, d.ID, v.Number)
		if err != nil {
			return err
		}
		history = append(history, document.NodeVersion{
			Version: v.Number, Kind: document.MovedKind(v.Kind), Editor: v.Author, At: v.At.UTC(),
			Body: document.MovedBody(full.Format, full.Description, full.Content),
		})
	}
	body := document.MovedBody(d.Format, d.Description, d.Content)
	version := d.Version
	if n := len(history); n == 0 || history[n-1].Version != version {
		history = append(history, document.NodeVersion{
			Version: version, Kind: document.VersionEdit, Editor: d.Editor, At: d.ChangedAt.UTC(), Body: body,
		})
	} else {
		history[n-1].Body = body
	}
	_, err = cowork.KeepUnder(parent, document.Node{
		ID: d.ID, Name: document.NameFrom(d.Title, document.UntitledDocument),
		Type: document.MovedType(d.Format), Body: body, Properties: document.Properties{},
		Author: d.Author, Editor: d.Editor, Version: version, CreatedAt: d.CreatedAt.UTC(), ChangedAt: d.ChangedAt.UTC(),
	}, history)
	return err
}
