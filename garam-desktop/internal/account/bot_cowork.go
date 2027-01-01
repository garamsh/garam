package account

import (
	"context"
	"net/http"

	"github.com/garamsh/garam/bot/api/tasktool"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// BotCowork is the bottool.Cowork of an organization over the platform:
// each call presents the registered bot's delegated token for the read
// or the write its route is, so the platform decides what the bot may
// do under the organization's policy, records the bot as the writer and
// wakes whom a write calls on (ADR-0295, garam-server ADR-0374).
type BotCowork struct {
	Client *Client
	Acting Acting
}

var _ bottool.Cowork = BotCowork{}

// as answers the platform as bot, with the organization it acts in, its
// slug there and its GRN.
func (b BotCowork) as(ctx context.Context, bot string, scope ...string) (*platformsdk.ClientWithResponses, string, string, string, error) {
	api, a, self, err := BotBoard(b).as(ctx, bot, scope...)
	return api, a.Organization, a.Slug, self, taskRefused(err)
}

// readNode reads a node the platform answered with, or why it did not,
// and writtenNode one it answered a write with.
func readNode(resp *http.Response, body []byte, n *platformsdk.CoworkNode) (document.Node, error) {
	if n == nil {
		return document.Node{}, taskRefusal(resp, body)
	}
	return coworkNode(*n)
}

func writtenNode(resp *http.Response, body []byte, n *platformsdk.CoworkNode) (document.Node, error) {
	if n == nil {
		return document.Node{}, unwritten(resp, body)
	}
	return coworkNode(*n)
}

// nodes reads the nodes a list answered, or why it did not.
func nodes(list *platformsdk.CoworkNodeList, refused func() error) ([]document.Node, error) {
	if list == nil {
		return nil, refused()
	}
	out := make([]document.Node, 0, len(list.Nodes))
	for _, n := range list.Nodes {
		node, err := coworkNode(n)
		if err != nil {
			return nil, err
		}
		out = append(out, node)
	}
	return out, nil
}

// Self implements bottool.Cowork: an organization names a bot by its
// GRN.
func (b BotCowork) Self(ctx context.Context, bot string) (string, error) {
	a, err := b.Acting.Acting(ctx, bot)
	if err != nil {
		return "", err
	}
	return RegisteredBotGRN(a.Organization, a.Slug), nil
}

// Children implements bottool.Cowork, page after page.
func (b BotCowork) Children(ctx context.Context, bot, parent string) ([]document.Node, error) {
	api, org, _, _, err := b.as(ctx, bot, actionDocumentRead)
	if err != nil {
		return nil, err
	}
	out := []document.Node{}
	params := &platformsdk.ListCoworkNodesParams{Parent: &parent}
	for {
		resp, err := api.ListCoworkNodesWithResponse(ctx, org, params)
		if err != nil {
			return nil, errorx.Wrap(err, "list the organization's Cowork", errorx.KindUnavailable)
		}
		page, err := nodes(resp.JSON200, func() error { return taskRefusal(resp.HTTPResponse, resp.Body) })
		if err != nil {
			return nil, err
		}
		out = append(out, page...)
		if resp.JSON200.NextPageToken == nil {
			return out, nil
		}
		params.PageToken = resp.JSON200.NextPageToken
	}
}

// Node implements bottool.Cowork.
func (b BotCowork) Node(ctx context.Context, bot, id string) (document.Node, error) {
	api, org, _, _, err := b.as(ctx, bot, actionDocumentRead)
	if err != nil {
		return document.Node{}, err
	}
	resp, err := api.GetCoworkNodeWithResponse(ctx, org, id)
	if err != nil {
		return document.Node{}, errorx.Wrap(err, "read the Cowork node", errorx.KindUnavailable)
	}
	return readNode(resp.HTTPResponse, resp.Body, resp.JSON200)
}

// Search implements bottool.Cowork.
func (b BotCowork) Search(ctx context.Context, bot, under, query string) ([]document.Node, error) {
	api, org, _, _, err := b.as(ctx, bot, actionDocumentRead)
	if err != nil {
		return nil, err
	}
	resp, err := api.SearchCoworkWithResponse(ctx, org, &platformsdk.SearchCoworkParams{Q: query, Under: &under})
	if err != nil {
		return nil, errorx.Wrap(err, "search the organization's Cowork", errorx.KindUnavailable)
	}
	return nodes(resp.JSON200, func() error { return taskRefusal(resp.HTTPResponse, resp.Body) })
}

// Backlinks implements bottool.Cowork.
func (b BotCowork) Backlinks(ctx context.Context, bot, id string) ([]document.Node, error) {
	api, org, _, _, err := b.as(ctx, bot, actionDocumentRead)
	if err != nil {
		return nil, err
	}
	resp, err := api.ListCoworkBacklinksWithResponse(ctx, org, id)
	if err != nil {
		return nil, errorx.Wrap(err, "list the node's backlinks", errorx.KindUnavailable)
	}
	return nodes(resp.JSON200, func() error { return taskRefusal(resp.HTTPResponse, resp.Body) })
}

// Create implements bottool.Cowork.
func (b BotCowork) Create(ctx context.Context, bot string, d document.NodeDraft) (document.Node, error) {
	api, org, _, _, err := b.as(ctx, bot, actionDocumentWrite)
	if err != nil {
		return document.Node{}, err
	}
	var draft platformsdk.CoworkNodeDraft
	if err := convert(d, &draft); err != nil {
		return document.Node{}, err
	}
	resp, err := api.CreateCoworkNodeWithResponse(ctx, org, draft)
	if err != nil {
		return document.Node{}, lost(errorx.Wrap(err, "make the Cowork node", errorx.KindUnavailable))
	}
	return writtenNode(resp.HTTPResponse, resp.Body, resp.JSON201)
}

// Change implements bottool.Cowork.
func (b BotCowork) Change(ctx context.Context, bot, id string, c document.NodeChange) (document.Node, error) {
	api, org, _, _, err := b.as(ctx, bot, actionDocumentWrite)
	if err != nil {
		return document.Node{}, err
	}
	var change platformsdk.CoworkNodeChange
	if err := convert(c, &change); err != nil {
		return document.Node{}, err
	}
	resp, err := api.ChangeCoworkNodeWithResponse(ctx, org, id, change)
	if err != nil {
		return document.Node{}, lost(errorx.Wrap(err, "change the Cowork node", errorx.KindUnavailable))
	}
	return writtenNode(resp.HTTPResponse, resp.Body, resp.JSON200)
}

// Memory implements bottool.Cowork.
func (b BotCowork) Memory(ctx context.Context, bot, parent, query string) ([]document.Node, error) {
	api, org, slug, _, err := b.as(ctx, bot, actionDocumentRead)
	if err != nil {
		return nil, err
	}
	params := &platformsdk.ListCoworkMemoryParams{Parent: &parent}
	if query != "" {
		params.Q = &query
	}
	resp, err := api.ListCoworkMemoryWithResponse(ctx, org, slug, params)
	if err != nil {
		return nil, errorx.Wrap(err, "read the bot's memory", errorx.KindUnavailable)
	}
	return nodes(resp.JSON200, func() error { return taskRefusal(resp.HTTPResponse, resp.Body) })
}

// MemoryNode implements bottool.Cowork.
func (b BotCowork) MemoryNode(ctx context.Context, bot, id string) (document.Node, error) {
	api, org, slug, _, err := b.as(ctx, bot, actionDocumentRead)
	if err != nil {
		return document.Node{}, err
	}
	resp, err := api.GetCoworkMemoryWithResponse(ctx, org, slug, id)
	if err != nil {
		return document.Node{}, errorx.Wrap(err, "read the bot's memory", errorx.KindUnavailable)
	}
	return readNode(resp.HTTPResponse, resp.Body, resp.JSON200)
}

// Remember implements bottool.Cowork.
func (b BotCowork) Remember(ctx context.Context, bot string, d document.NodeDraft) (document.Node, error) {
	api, org, slug, _, err := b.as(ctx, bot, actionDocumentWrite)
	if err != nil {
		return document.Node{}, err
	}
	var draft platformsdk.CoworkNodeDraft
	if err := convert(d, &draft); err != nil {
		return document.Node{}, err
	}
	resp, err := api.RememberCoworkWithResponse(ctx, org, slug, draft)
	if err != nil {
		return document.Node{}, lost(errorx.Wrap(err, "keep it in the bot's memory", errorx.KindUnavailable))
	}
	return writtenNode(resp.HTTPResponse, resp.Body, resp.JSON201)
}

// ChangeMemory implements bottool.Cowork.
func (b BotCowork) ChangeMemory(ctx context.Context, bot, id string, c document.NodeChange) (document.Node, error) {
	api, org, slug, _, err := b.as(ctx, bot, actionDocumentWrite)
	if err != nil {
		return document.Node{}, err
	}
	var change platformsdk.CoworkNodeChange
	if err := convert(c, &change); err != nil {
		return document.Node{}, err
	}
	resp, err := api.ChangeCoworkMemoryWithResponse(ctx, org, slug, id, change)
	if err != nil {
		return document.Node{}, lost(errorx.Wrap(err, "change the bot's memory", errorx.KindUnavailable))
	}
	return writtenNode(resp.HTTPResponse, resp.Body, resp.JSON200)
}

// Forget implements bottool.Cowork.
func (b BotCowork) Forget(ctx context.Context, bot, id string) error {
	api, org, slug, _, err := b.as(ctx, bot, actionDocumentWrite)
	if err != nil {
		return err
	}
	resp, err := api.ForgetCoworkMemoryWithResponse(ctx, org, slug, id)
	if err != nil {
		return lost(errorx.Wrap(err, "forget it from the bot's memory", errorx.KindUnavailable))
	}
	if resp.StatusCode() != 204 {
		return unwritten(resp.HTTPResponse, resp.Body)
	}
	return nil
}

// Cowork is the bottool.Cowork of the bots that act through p's client,
// each as itself.
func (p RegisteredBots) Cowork(acting Acting) bottool.Cowork {
	return BotCowork{Client: p.Client, Acting: acting}
}

// PageQuestions implements bottool.PageQuestions: the questions a page
// of the Cowork holds, which are no task route's.
func (b BotCowork) PageQuestions(ctx context.Context, bot, page string) ([]tasktool.Question, error) {
	api, org, _, _, err := b.as(ctx, bot, actionDocumentRead)
	if err != nil {
		return nil, err
	}
	return taskQuestions(ctx, api, org, page)
}
