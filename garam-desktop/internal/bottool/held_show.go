package bottool

import (
	"context"
	"slices"

	"github.com/garamsh/garam/garam-desktop/internal/document"
)

// What the owner is shown of a held task or comment besides what is kept
// of it: an organization's read as the owner, and the owner's own as its
// bot.

// title answers what the page id is called to the owner of t.
func (h *HeldTasks) title(ctx context.Context, t HeldTask, id string) (string, error) {
	if t.Organization {
		if h.coworks.Shown == nil {
			return "", ErrHeldNobody
		}
		return h.coworks.Shown.Title(ctx, t.Bot, id)
	}
	if h.coworks.Personal == nil {
		return "", ErrHeldNobody
	}
	n, err := h.coworks.Personal.Node(ctx, t.Bot, id)
	return n.Name, err
}

// ParentTitle answers the title of the page the held task t goes under.
func (h *HeldTasks) ParentTitle(ctx context.Context, t HeldTask) (string, error) {
	return h.title(ctx, t, t.Parent)
}

// LinkTitles answers what the owner is shown of each page the held task
// t links: its title, and the link itself where that cannot be read.
func (h *HeldTasks) LinkTitles(ctx context.Context, t HeldTask) []string {
	var out []string
	links := t.Links
	if t.Parent != "" {
		links = append(slices.Clone(links), t.Parent)
	}
	for _, id := range links {
		shown := id
		if title, err := h.title(ctx, t, id); err == nil && title != "" {
			shown = title
		}
		out = append(out, shown)
	}
	return out
}

// Thread answers what began the conversation the held reply c goes to,
// with who said it, and the words of the page it is on.
func (h *HeldTasks) Thread(ctx context.Context, c HeldComment) (first document.Comment, quote string, err error) {
	var listed document.CommentList
	query := document.CommentQuery{Thread: c.Thread}
	switch comments := h.coworks.comments(false); {
	case c.Organization && h.coworks.Shown != nil:
		listed, err = h.coworks.Shown.Comments(ctx, c.Bot, c.Page, query)
	case !c.Organization && comments != nil:
		here := true
		listed, err = comments.List(ctx, c.Bot, document.CommentedPage{Page: c.Page, Unshared: &here}, query)
	default:
		err = ErrHeldNobody
	}
	if err != nil {
		return document.Comment{}, "", err
	}
	i := slices.IndexFunc(listed.Comments, func(one document.Comment) bool { return one.ID == c.Thread })
	if i < 0 {
		return document.Comment{}, "", ErrNotHeld
	}
	for _, one := range listed.Threads {
		if one.ID == c.Thread && one.Place != nil {
			quote = one.Place.Quote
		}
	}
	return listed.Comments[i], quote, nil
}
