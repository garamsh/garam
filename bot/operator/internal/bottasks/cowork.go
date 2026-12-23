package bottasks

import (
	"context"
	"net/http"
	"net/url"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/bot/api/tasktool"
)

// cowork is the organization's Cowork as one bot (hubtool.Cowork). garam decides what the bot reads and
// writes there.
type cowork struct {
	as   tasks
	name string
}

var _ hubtool.Cowork = cowork{}

// Self implements hubtool.Cowork: an organization names a bot by its GRN.
func (c cowork) Self(context.Context) (string, error) { return c.as.grn, nil }

// Name implements hubtool.Cowork.
func (c cowork) Name() string { return c.name }

// readAt reads the route with ids into out.
func (t tasks) readAt(ctx context.Context, route string, query url.Values, out any, ids ...string) error {
	path, err := t.path(route, ids...)
	if err != nil {
		return err
	}
	return t.send(ctx, call{method: http.MethodGet, path: path, query: query, scope: []string{scopeRead}}, out)
}

// writeAt writes body to the route with ids as scope lets it, and reads the answer into out.
func (t tasks) writeAt(ctx context.Context, method, route string, scope []string, body, out any, ids ...string) error {
	path, err := t.path(route, ids...)
	if err != nil {
		return err
	}
	return t.send(ctx, call{method: method, path: path, scope: scope, body: body}, out)
}

type nodeList struct {
	Nodes         []hubtool.Node `json:"nodes"`
	NextPageToken string         `json:"nextPageToken"`
}

// Children implements hubtool.Cowork, page after page.
func (c cowork) Children(ctx context.Context, parent string) ([]hubtool.Node, error) {
	var out []hubtool.Node
	query := url.Values{"parent": {parent}}
	for {
		var page nodeList
		if err := c.as.readAt(ctx, "/cowork/nodes", query, &page); err != nil {
			return nil, err
		}
		out = append(out, page.Nodes...)
		if page.NextPageToken == "" {
			return out, nil
		}
		query.Set("pageToken", page.NextPageToken)
	}
}

// Node implements hubtool.Cowork.
func (c cowork) Node(ctx context.Context, id string) (hubtool.Node, error) {
	var out hubtool.Node
	err := c.as.readAt(ctx, "/cowork/nodes/{}", nil, &out, id)
	return out, err
}

// Search implements hubtool.Cowork.
func (c cowork) Search(ctx context.Context, under, query string) ([]hubtool.Node, error) {
	var out nodeList
	err := c.as.readAt(ctx, "/cowork/search", url.Values{"q": {query}, "under": {under}}, &out)
	return out.Nodes, err
}

// Backlinks implements hubtool.Cowork.
func (c cowork) Backlinks(ctx context.Context, id string) ([]hubtool.Node, error) {
	var out nodeList
	err := c.as.readAt(ctx, "/cowork/nodes/{}/backlinks", nil, &out, id)
	return out.Nodes, err
}

// Create implements hubtool.Cowork.
func (c cowork) Create(ctx context.Context, d hubtool.NodeDraft) (hubtool.Node, error) {
	var out hubtool.Node
	err := c.as.writeAt(ctx, http.MethodPost, "/cowork/nodes", []string{scopeWrite}, d, &out)
	return out, err
}

// Change implements hubtool.Cowork.
func (c cowork) Change(ctx context.Context, id string, change hubtool.NodeChange) (hubtool.Node, error) {
	var out hubtool.Node
	err := c.as.writeAt(ctx, http.MethodPatch, "/cowork/nodes/{}", []string{scopeWrite}, change, &out, id)
	return out, err
}

// Questions implements hubtool.Cowork.
func (c cowork) Questions(ctx context.Context, id string) ([]tasktool.Question, error) {
	var listed struct {
		Questions []question `json:"questions"`
	}
	if err := c.as.get(ctx, id, "/questions", nil, &listed); err != nil {
		return nil, err
	}
	out := make([]tasktool.Question, 0, len(listed.Questions))
	for _, q := range listed.Questions {
		out = append(out, orgQuestion(q))
	}
	return out, nil
}

// memory is the route of the bot's memory: garam refuses it to every other bot.
func (c cowork) memory() string { return "/cowork/memory/" + c.as.slug }

// Memory implements hubtool.Cowork.
func (c cowork) Memory(ctx context.Context, parent, query string) ([]hubtool.Node, error) {
	asked := url.Values{"parent": {parent}}
	if query != "" {
		asked.Set("q", query)
	}
	var out nodeList
	err := c.as.readAt(ctx, c.memory(), asked, &out)
	return out.Nodes, err
}

// MemoryNode implements hubtool.Cowork.
func (c cowork) MemoryNode(ctx context.Context, id string) (hubtool.Node, error) {
	var out hubtool.Node
	err := c.as.readAt(ctx, c.memory()+"/{}", nil, &out, id)
	return out, err
}

// Remember implements hubtool.Cowork.
func (c cowork) Remember(ctx context.Context, d hubtool.NodeDraft) (hubtool.Node, error) {
	var out hubtool.Node
	err := c.as.writeAt(ctx, http.MethodPost, c.memory(), []string{scopeWrite}, d, &out)
	return out, err
}

// ChangeMemory implements hubtool.Cowork.
func (c cowork) ChangeMemory(ctx context.Context, id string, change hubtool.NodeChange) (hubtool.Node, error) {
	var out hubtool.Node
	err := c.as.writeAt(ctx, http.MethodPatch, c.memory()+"/{}", []string{scopeWrite}, change, &out, id)
	return out, err
}

// Forget implements hubtool.Cowork.
func (c cowork) Forget(ctx context.Context, id string) error {
	return c.as.writeAt(ctx, http.MethodDelete, c.memory()+"/{}", []string{scopeWrite}, nil, nil, id)
}
