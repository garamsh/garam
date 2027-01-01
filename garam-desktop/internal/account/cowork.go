package account

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// An organization's Cowork is the platform's (ADR-0287): the signed-in
// account reads and writes its nodes as the person. A node and what is
// written of it are carried in the desktop's own node types, whose JSON
// is the API's, so the page reads the two spaces' nodes alike.

// convert carries v into out through the JSON both share.
func convert(v, out any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return errorx.Wrap(err, "encode a Cowork node")
	}
	if err := json.Unmarshal(data, out); err != nil {
		return errorx.Wrap(err, "decode a Cowork node")
	}
	return nil
}

func coworkNode(n platformsdk.CoworkNode) (document.Node, error) {
	var out document.Node
	if err := convert(n, &out); err != nil {
		return document.Node{}, err
	}
	if out.Properties == nil {
		out.Properties = document.Properties{}
	}
	return out, nil
}

// OrgCoworkChildren reads every node in the drawer at parent of the
// organization's Cowork, empty for the top, page after page.
func (c *Client) OrgCoworkChildren(ctx context.Context, org, parent string) ([]document.Node, error) {
	api, err := c.session.SignedIn(ctx)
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
		if resp.JSON200 == nil {
			return nil, refusal(resp.HTTPResponse, resp.Body)
		}
		for _, n := range resp.JSON200.Nodes {
			node, err := coworkNode(n)
			if err != nil {
				return nil, err
			}
			out = append(out, node)
		}
		if resp.JSON200.NextPageToken == nil {
			return out, nil
		}
		params.PageToken = resp.JSON200.NextPageToken
	}
}

// OrgCoworkTree reads every node of the organization's Cowork outside
// the trash and the bots' memory, a drawer before what it holds, drawer
// by drawer.
func (c *Client) OrgCoworkTree(ctx context.Context, org string) ([]document.Node, error) {
	out := []document.Node{}
	var walk func(parent string) error
	walk = func(parent string) error {
		children, err := c.OrgCoworkChildren(ctx, org, parent)
		if err != nil {
			return err
		}
		for _, n := range children {
			if n.Reserved != "" {
				continue
			}
			out = append(out, n)
			if n.Type == document.NodeDrawer {
				if err := walk(n.Path); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return out, walk("")
}

// OrgCoworkNode reads one node of the organization's Cowork with its
// body.
func (c *Client) OrgCoworkNode(ctx context.Context, org, id string) (document.Node, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return document.Node{}, err
	}
	resp, err := api.GetCoworkNodeWithResponse(ctx, org, id)
	if err != nil {
		return document.Node{}, errorx.Wrap(err, "read the Cowork node", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return document.Node{}, refusal(resp.HTTPResponse, resp.Body)
	}
	return coworkNode(*resp.JSON200)
}

// answered reads a node the platform answered with, or why it did not.
func answered(resp *http.Response, body []byte, node *platformsdk.CoworkNode) (document.Node, error) {
	if node == nil {
		return document.Node{}, refusal(resp, body)
	}
	return coworkNode(*node)
}

// CreateOrgCoworkNode makes a node in the organization's Cowork.
func (c *Client) CreateOrgCoworkNode(ctx context.Context, org string, d document.NodeDraft) (document.Node, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return document.Node{}, err
	}
	var draft platformsdk.CoworkNodeDraft
	if err := convert(d, &draft); err != nil {
		return document.Node{}, err
	}
	resp, err := api.CreateCoworkNodeWithResponse(ctx, org, draft)
	if err != nil {
		return document.Node{}, errorx.Wrap(err, "make the Cowork node", errorx.KindUnavailable)
	}
	return answered(resp.HTTPResponse, resp.Body, resp.JSON201)
}

// ChangeOrgCoworkNode changes a node of the organization's Cowork.
func (c *Client) ChangeOrgCoworkNode(ctx context.Context, org, id string, ch document.NodeChange) (document.Node, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return document.Node{}, err
	}
	var change platformsdk.CoworkNodeChange
	if err := convert(ch, &change); err != nil {
		return document.Node{}, err
	}
	resp, err := api.ChangeCoworkNodeWithResponse(ctx, org, id, change)
	if err != nil {
		return document.Node{}, errorx.Wrap(err, "change the Cowork node", errorx.KindUnavailable)
	}
	return answered(resp.HTTPResponse, resp.Body, resp.JSON200)
}

// MoveOrgCoworkNode moves or renames a node of the organization's
// Cowork.
func (c *Client) MoveOrgCoworkNode(ctx context.Context, org, id string, m document.NodeMove) (document.Node, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return document.Node{}, err
	}
	var move platformsdk.CoworkNodeMove
	if err := convert(m, &move); err != nil {
		return document.Node{}, err
	}
	resp, err := api.MoveCoworkNodeWithResponse(ctx, org, id, move)
	if err != nil {
		return document.Node{}, errorx.Wrap(err, "move the Cowork node", errorx.KindUnavailable)
	}
	return answered(resp.HTTPResponse, resp.Body, resp.JSON200)
}

// TrashOrgCoworkNode moves a node of the organization's Cowork to its
// trash.
func (c *Client) TrashOrgCoworkNode(ctx context.Context, org, id string) (document.Node, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return document.Node{}, err
	}
	resp, err := api.TrashCoworkNodeWithResponse(ctx, org, id)
	if err != nil {
		return document.Node{}, errorx.Wrap(err, "trash the Cowork node", errorx.KindUnavailable)
	}
	return answered(resp.HTTPResponse, resp.Body, resp.JSON200)
}

// RestoreOrgCoworkNode moves a node of the organization's trash back.
func (c *Client) RestoreOrgCoworkNode(ctx context.Context, org, id string) (document.Node, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return document.Node{}, err
	}
	resp, err := api.RestoreCoworkNodeWithResponse(ctx, org, id)
	if err != nil {
		return document.Node{}, errorx.Wrap(err, "restore the Cowork node", errorx.KindUnavailable)
	}
	return answered(resp.HTTPResponse, resp.Body, resp.JSON200)
}

// PurgeOrgCoworkNode deletes for good a node of the organization's
// trash.
func (c *Client) PurgeOrgCoworkNode(ctx context.Context, org, id string) error {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.PurgeCoworkNodeWithResponse(ctx, org, id)
	if err != nil {
		return errorx.Wrap(err, "delete the Cowork node", errorx.KindUnavailable)
	}
	if resp.StatusCode() != http.StatusNoContent {
		return refusal(resp.HTTPResponse, resp.Body)
	}
	return nil
}

// coworkNodes reads a list of nodes the platform answered with, or why
// it did not.
func coworkNodes(resp *http.Response, body []byte, list *platformsdk.CoworkNodeList) ([]document.Node, error) {
	if list == nil {
		return nil, refusal(resp, body)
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

// OrgCoworkMySchedule reads the schedules of the organization's Cowork
// the signed-in person attends that are not over yet (ADR-0294).
func (c *Client) OrgCoworkMySchedule(ctx context.Context, org string) ([]document.Node, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	resp, err := api.ListMyCoworkScheduleWithResponse(ctx, org)
	if err != nil {
		return nil, errorx.Wrap(err, "list my schedule", errorx.KindUnavailable)
	}
	return coworkNodes(resp.HTTPResponse, resp.Body, resp.JSON200)
}

// OrgCoworkMyTodos reads the to-dos of the organization's Cowork the
// signed-in person is assigned or accountable for that are not done.
func (c *Client) OrgCoworkMyTodos(ctx context.Context, org string) ([]document.Node, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	resp, err := api.ListMyCoworkTodosWithResponse(ctx, org)
	if err != nil {
		return nil, errorx.Wrap(err, "list my to-dos", errorx.KindUnavailable)
	}
	return coworkNodes(resp.HTTPResponse, resp.Body, resp.JSON200)
}

// OrgTaskPeople reads who a task may be given to and a page may call:
// OrgCoworkPeople, then the bots on a cluster that the signed-in person
// may chat with, since whoever may chat with a bot may give it work
// (ADR-0481 decision 12). Those bots not read leave the others listed.
func (c *Client) OrgTaskPeople(ctx context.Context, org string) ([]document.Person, error) {
	people, err := c.OrgCoworkPeople(ctx, org)
	if err != nil {
		return nil, err
	}
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	resp, err := api.ListChatBotsWithResponse(ctx, org)
	if err == nil && resp.JSON200 == nil {
		err = refusal(resp.HTTPResponse, resp.Body)
	}
	if err != nil {
		slog.WarnContext(ctx, "the bots on a cluster are not listed", "org", org, "error", err)
		return people, nil
	}
	listed := make(map[string]bool, len(people))
	for _, p := range people {
		listed[p.ID] = true
	}
	for _, b := range resp.JSON200.Bots {
		if !listed[b.Grn] {
			people = append(people, document.Person{ID: b.Grn, Name: b.Name, Bot: true, Look: answeredLook(b.Look)})
		}
	}
	return people, nil
}

// answeredLook is the look garam answered with a bot, nil for none.
func answeredLook(l *platformsdk.BotLook) *document.Look {
	if l == nil {
		return nil
	}
	return &document.Look{Color: l.Color, Head: text(l.Head), Face: text(l.Face), Tool: text(l.Tool)}
}

// OrgCoworkPeople reads who a schedule's attendees and a to-do's
// assignee are picked from: the organization's members, the signed-in
// person marked, then its active registered bots.
func (c *Client) OrgCoworkPeople(ctx context.Context, org string) ([]document.Person, error) {
	members, err := c.Members(ctx, org)
	if err != nil {
		return nil, err
	}
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	resp, err := api.ListRegisteredBotsWithResponse(ctx, org)
	if err != nil {
		return nil, errorx.Wrap(err, "list the organization's bots", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return nil, refusal(resp.HTTPResponse, resp.Body)
	}
	out := make([]document.Person, 0, len(members)+len(resp.JSON200.Bots))
	for _, m := range members {
		out = append(out, document.Person{ID: m.ID, Name: m.Name, You: m.You})
	}
	for _, b := range resp.JSON200.Bots {
		out = append(out, document.Person{ID: b.Grn, Name: b.Name, Bot: true, Look: answeredLook(b.Look)})
	}
	return out, nil
}
