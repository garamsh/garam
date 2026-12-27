package bottool

import (
	"context"
	"strings"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/garam-desktop/internal/document"
)

// A path names every drawer above a node, and a marked drawer's name is
// outside content (ADR-0450 decision 13). A list, a read and a write
// answer such a drawer as hiddenDrawer and its ID, which the bot may
// name it by where a call takes a path.
const hiddenDrawer = "~"

// shownPath is n with each marked drawer above it named by its ID. It
// fails where a drawer above cannot be told, so that no name goes out
// unjudged. listed keeps what one call listed, by the drawer's path.
func (a coworkAs) shownPath(
	ctx context.Context, n hubtool.Node, listed map[string][]document.Node,
) (hubtool.Node, error) {
	names := strings.Split(n.Path, "/")
	shown := append([]string(nil), names...)
	for i := range len(names) - 1 {
		// garam's own drawers of the bots' memory are no one's words.
		if document.InMemory(n.Path) && i < 2 {
			continue
		}
		drawer, err := a.drawerID(ctx, strings.Join(names[:i], "/"), names[i], listed)
		if err != nil {
			return n, err
		}
		withheld, err := a.service.withheld(ctx, drawer)
		if err != nil {
			return n, err
		}
		if withheld {
			shown[i] = hiddenDrawer + drawer
		}
	}
	n.Path = strings.Join(shown, "/")
	return n, nil
}

// drawerID is the ID of the drawer name in the drawer at parent.
func (a coworkAs) drawerID(
	ctx context.Context, parent, name string, listed map[string][]document.Node,
) (string, error) {
	held, ok := listed[parent]
	if !ok {
		var err error
		if document.InMemory(parent) {
			held, err = a.cowork.Memory(ctx, a.call.Bot, parent, "")
		} else {
			held, err = a.cowork.Children(ctx, a.call.Bot, parent)
		}
		if err != nil {
			return "", err
		}
		listed[parent] = held
	}
	for _, n := range held {
		if n.Name == name {
			return n.ID, nil
		}
	}
	return "", document.ErrUnknownPath
}

// namedPath is a path a call names with each drawer shownPath hid under
// its own name again. What names no drawer the bot reaches stays.
func (a coworkAs) namedPath(ctx context.Context, p string) string {
	names := strings.Split(p, "/")
	for i, name := range names {
		id, hidden := strings.CutPrefix(name, hiddenDrawer)
		if !hidden {
			continue
		}
		n, err := a.cowork.Node(ctx, a.call.Bot, id)
		if err != nil {
			n, err = a.cowork.MemoryNode(ctx, a.call.Bot, id)
		}
		if err == nil {
			names[i] = n.Name
		}
	}
	return strings.Join(names, "/")
}
