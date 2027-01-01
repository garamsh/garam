package bottool

import (
	"context"
	"slices"

	"github.com/garamsh/garam/garam-desktop/internal/document"
)

// What the owner is shown of a held task or comment besides what is kept
// of it, read as its bot.

// ParentTitle answers the title of the page the held task t goes under.
func (h *HeldTasks) ParentTitle(ctx context.Context, t HeldTask) (string, error) {
	pages := h.coworks.Personal
	if t.Organization {
		pages = h.coworks.Organization
	}
	if pages == nil {
		return "", ErrHeldNobody
	}
	n, err := pages.Node(ctx, t.Bot, t.Parent)
	if err != nil {
		return "", err
	}
	return n.Name, nil
}

// LinkTitles answers what the owner is shown of each page the held task
// t links: its title, and the link itself where that cannot be read.
func (h *HeldTasks) LinkTitles(ctx context.Context, t HeldTask) []string {
	pages := h.coworks.Personal
	if t.Organization {
		pages = h.coworks.Organization
	}
	var out []string
	links := t.Links
	if t.Parent != "" {
		links = append(slices.Clone(links), t.Parent)
	}
	for _, id := range links {
		shown := id
		if pages != nil {
			if n, err := pages.Node(ctx, t.Bot, id); err == nil && n.Name != "" {
				shown = n.Name
			}
		}
		out = append(out, shown)
	}
	return out
}

// Thread answers what began the conversation the held reply c goes to,
// with who said it, and the words of the page it is on.
func (h *HeldTasks) Thread(ctx context.Context, c HeldComment) (first document.Comment, quote string, err error) {
	comments := h.coworks.comments(c.Organization)
	if comments == nil {
		return document.Comment{}, "", ErrHeldNobody
	}
	on := document.CommentedPage{Page: c.Page}
	if !c.Organization {
		here := true
		on.Unshared = &here
	}
	listed, err := comments.List(ctx, c.Bot, on, document.CommentQuery{Thread: c.Thread})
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
