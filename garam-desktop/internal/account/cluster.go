package account

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"

	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/grn"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// ClusterBot is a bot the person placed on their own instance of the
// default cluster (ADR-0250).
type ClusterBot struct {
	// Name is the bot's name, which its declaration is found by.
	Name string `json:"name"`
	// Generation is 1 when placed and one more at every write.
	Generation int64 `json:"generation"`
}

// ClusterNamespace is the namespace the person's bots take on the
// default cluster, which the platform requires every object of theirs
// to name: user-<id>.
func (c *Client) ClusterNamespace(ctx context.Context) (string, error) {
	owner, err := c.Identity(ctx)
	if err != nil {
		return "", err
	}
	namespace, err := grn.NamespaceOf(owner)
	if err != nil {
		return "", errorx.Wrap(err, "the person has no namespace on the default cluster", errorx.KindFailedPrecondition)
	}
	return namespace, nil
}

// ClusterBots lists the bots the person placed on the default cluster.
// A person who placed none has no instance and reads an empty list.
func (c *Client) ClusterBots(ctx context.Context) ([]ClusterBot, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	held, err := placedBots(ctx, api)
	if err != nil {
		return nil, err
	}
	bots := make([]ClusterBot, 0, len(held))
	for _, h := range held {
		bots = append(bots, ClusterBot{Name: h.name, Generation: h.generation})
	}
	return bots, nil
}

// PlaceOnCluster places object, a Bot named name in the person's
// namespace, on the person's own default-cluster instance: it is
// written as the next generation of the declaration the bot already
// has there, or as a new one. The platform gives the person their
// instance at the first placement.
//
// A list and then a write is not one step, so a second window placing
// the same bot meanwhile can leave two declarations of the name. Every
// placement therefore ends by settling the name: the declaration with
// the least identifier is the bot's, and the others are deleted, so any
// two writers reach the same one. A bot that has duplicates from before
// is settled by its next placement.
func (c *Client) PlaceOnCluster(ctx context.Context, name string, object json.RawMessage) (ClusterBot, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return ClusterBot{}, err
	}
	held, err := placedBots(ctx, api)
	if err != nil {
		return ClusterBot{}, err
	}
	body := platformsdk.DeclarationWrite{Object: object}
	if i := slices.IndexFunc(held, func(h placedBot) bool { return h.name == name }); i >= 0 {
		resp, err := api.PutMyDeclarationWithResponse(ctx, held[i].id, body)
		if err != nil {
			return ClusterBot{}, errorx.Wrap(err, "place the bot on the default cluster", errorx.KindUnavailable)
		}
		if resp.JSON200 == nil && resp.JSON201 == nil {
			return ClusterBot{}, refusal(resp.HTTPResponse, resp.Body)
		}
	} else {
		resp, err := api.CreateMyDeclarationWithResponse(ctx, body)
		if err != nil {
			return ClusterBot{}, errorx.Wrap(err, "place the bot on the default cluster", errorx.KindUnavailable)
		}
		if resp.JSON201 == nil {
			return ClusterBot{}, refusal(resp.HTTPResponse, resp.Body)
		}
	}
	return settle(ctx, api, name)
}

// settle keeps the bot's declaration with the least identifier and
// deletes the other declarations of name, and answers the kept one.
func settle(ctx context.Context, api *platformsdk.ClientWithResponses, name string) (ClusterBot, error) {
	held, err := placedBots(ctx, api)
	if err != nil {
		return ClusterBot{}, err
	}
	var kept *placedBot
	for i, h := range held {
		switch {
		case h.name != name:
		case kept == nil:
			kept = &held[i]
		default:
			if err := deleteDeclaration(ctx, api, h.id); err != nil {
				return ClusterBot{}, err
			}
		}
	}
	if kept == nil {
		return ClusterBot{}, errorx.New(errorx.KindUnavailable, "the default cluster lists no declaration of the bot just placed")
	}
	return ClusterBot{Name: name, Generation: kept.generation}, nil
}

// deleteDeclaration deletes one declaration, and a declaration that is
// already gone is no error.
func deleteDeclaration(ctx context.Context, api *platformsdk.ClientWithResponses, id string) error {
	resp, err := api.DeleteMyDeclarationWithResponse(ctx, id)
	if err != nil {
		return errorx.Wrap(err, "take the bot off the default cluster", errorx.KindUnavailable)
	}
	if resp.StatusCode() != http.StatusNoContent && resp.StatusCode() != http.StatusNotFound {
		return refusal(resp.HTTPResponse, resp.Body)
	}
	return nil
}

// RemoveFromCluster takes the bot named name off the default cluster,
// every declaration of it. A bot that is not there is already gone, so
// it is no error.
func (c *Client) RemoveFromCluster(ctx context.Context, name string) error {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	held, err := placedBots(ctx, api)
	if err != nil {
		return err
	}
	for _, h := range held {
		if h.name != name {
			continue
		}
		if err := deleteDeclaration(ctx, api, h.id); err != nil {
			return err
		}
	}
	return nil
}

type placedBot struct {
	id         string
	name       string
	generation int64
}

// placedBots reads the person's live declarations that are Bots.
func placedBots(ctx context.Context, api *platformsdk.ClientWithResponses) ([]placedBot, error) {
	resp, err := api.ListMyDeclarationsWithResponse(ctx)
	if err != nil {
		return nil, errorx.Wrap(err, "list the bots on the default cluster", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return nil, refusal(resp.HTTPResponse, resp.Body)
	}
	var out []placedBot
	for _, d := range resp.JSON200.Declarations {
		var object struct {
			Kind     string `json:"kind"`
			Metadata struct {
				Name string `json:"name"`
			} `json:"metadata"`
		}
		if json.Unmarshal(d.Object, &object) != nil || object.Kind != "Bot" {
			continue
		}
		out = append(out, placedBot{id: d.Id, name: object.Metadata.Name, generation: d.Generation})
	}
	slices.SortFunc(out, func(a, b placedBot) int { return strings.Compare(a.id, b.id) })
	return out, nil
}
