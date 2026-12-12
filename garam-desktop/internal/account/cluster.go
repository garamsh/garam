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

// Cluster names a place the person's bots are placed: the default
// cluster, which is the zero value, or a cluster the person registered
// as an installation of their own (ADR-0254).
type Cluster struct {
	// Installation is the slug of the person's installation of the
	// connector, empty for the default cluster.
	Installation string `json:"installation"`
	// Instance is the identifier of the instance, empty for the default
	// cluster.
	Instance string `json:"instance"`
	// Name is what the person calls it.
	Name string `json:"name"`
}

// Registered reports whether c is a cluster the person registered and
// not the default one.
func (c Cluster) Registered() bool { return c.Instance != "" }

// declarations is the person's declarations at one cluster, through the
// routes that reach it.
type declarations struct {
	api *platformsdk.ClientWithResponses
	at  Cluster
}

func (d declarations) list(ctx context.Context) (*platformsdk.DeclarationList, *http.Response, []byte, error) {
	if !d.at.Registered() {
		resp, err := d.api.ListMyDeclarationsWithResponse(ctx)
		if err != nil {
			return nil, nil, nil, err
		}
		return resp.JSON200, resp.HTTPResponse, resp.Body, nil
	}
	resp, err := d.api.ListMyInstanceDeclarationsWithResponse(ctx, d.at.Installation, d.at.Instance)
	if err != nil {
		return nil, nil, nil, err
	}
	return resp.JSON200, resp.HTTPResponse, resp.Body, nil
}

func (d declarations) create(ctx context.Context, body platformsdk.DeclarationWrite) (bool, *http.Response, []byte, error) {
	if !d.at.Registered() {
		resp, err := d.api.CreateMyDeclarationWithResponse(ctx, body)
		if err != nil {
			return false, nil, nil, err
		}
		return resp.JSON201 != nil, resp.HTTPResponse, resp.Body, nil
	}
	resp, err := d.api.CreateMyInstanceDeclarationWithResponse(ctx, d.at.Installation, d.at.Instance, body)
	if err != nil {
		return false, nil, nil, err
	}
	return resp.JSON201 != nil, resp.HTTPResponse, resp.Body, nil
}

func (d declarations) put(ctx context.Context, id string, body platformsdk.DeclarationWrite) (bool, *http.Response, []byte, error) {
	if !d.at.Registered() {
		resp, err := d.api.PutMyDeclarationWithResponse(ctx, id, body)
		if err != nil {
			return false, nil, nil, err
		}
		return resp.JSON200 != nil || resp.JSON201 != nil, resp.HTTPResponse, resp.Body, nil
	}
	resp, err := d.api.PutMyInstanceDeclarationWithResponse(ctx, d.at.Installation, d.at.Instance, id, body)
	if err != nil {
		return false, nil, nil, err
	}
	return resp.JSON200 != nil || resp.JSON201 != nil, resp.HTTPResponse, resp.Body, nil
}

func (d declarations) remove(ctx context.Context, id string) (*http.Response, []byte, error) {
	if !d.at.Registered() {
		resp, err := d.api.DeleteMyDeclarationWithResponse(ctx, id)
		if err != nil {
			return nil, nil, err
		}
		return resp.HTTPResponse, resp.Body, nil
	}
	resp, err := d.api.DeleteMyInstanceDeclarationWithResponse(ctx, d.at.Installation, d.at.Instance, id)
	if err != nil {
		return nil, nil, err
	}
	return resp.HTTPResponse, resp.Body, nil
}

// Clusters lists the clusters the person registered, each instance of
// each of their installations that hosts bots, and not the default
// cluster, which every person has and no list names.
func (c *Client) Clusters(ctx context.Context) ([]Cluster, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	installations, err := api.ListMyInstallationsWithResponse(ctx)
	if err != nil {
		return nil, errorx.Wrap(err, "list the clusters the person registered", errorx.KindUnavailable)
	}
	if installations.JSON200 == nil {
		return nil, refusal(installations.HTTPResponse, installations.Body)
	}
	out := []Cluster{}
	for _, installation := range *installations.JSON200 {
		slug := lastSegment(installation.Grn)
		if !installation.BotHosting || slug == defaultClusterSlug {
			continue
		}
		instances, err := api.ListMyInstancesWithResponse(ctx, slug)
		if err != nil {
			return nil, errorx.Wrap(err, "list the clusters the person registered", errorx.KindUnavailable)
		}
		if instances.JSON200 == nil {
			return nil, refusal(instances.HTTPResponse, instances.Body)
		}
		for _, instance := range *instances.JSON200 {
			out = append(out, Cluster{Installation: slug, Instance: lastSegment(instance.Grn), Name: instance.Name})
		}
	}
	return out, nil
}

// defaultClusterSlug is the slug of the installation every person holds
// of the default cluster.
const defaultClusterSlug = "garam-default-cluster"

func lastSegment(g string) string { return g[strings.LastIndex(g, "/")+1:] }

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
	return c.ClusterBotsAt(ctx, Cluster{})
}

// ClusterBotsAt lists the bots the person placed at at.
func (c *Client) ClusterBotsAt(ctx context.Context, at Cluster) ([]ClusterBot, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	held, err := placedBots(ctx, declarations{api, at})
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
	return c.PlaceOnClusterAt(ctx, Cluster{}, name, object)
}

// PlaceOnClusterAt places object as PlaceOnCluster does, at at: the
// default cluster for the zero Cluster, or a cluster the person
// registered, whose instance the declaration is written under.
func (c *Client) PlaceOnClusterAt(ctx context.Context, at Cluster, name string, object json.RawMessage) (ClusterBot, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return ClusterBot{}, err
	}
	d := declarations{api, at}
	held, err := placedBots(ctx, d)
	if err != nil {
		return ClusterBot{}, err
	}
	body := platformsdk.DeclarationWrite{Object: object}
	if i := slices.IndexFunc(held, func(h placedBot) bool { return h.name == name }); i >= 0 {
		ok, resp, raw, err := d.put(ctx, held[i].id, body)
		if err != nil {
			return ClusterBot{}, errorx.Wrap(err, "place the bot on the cluster", errorx.KindUnavailable)
		}
		if !ok {
			return ClusterBot{}, refusal(resp, raw)
		}
	} else {
		ok, resp, raw, err := d.create(ctx, body)
		if err != nil {
			return ClusterBot{}, errorx.Wrap(err, "place the bot on the cluster", errorx.KindUnavailable)
		}
		if !ok {
			return ClusterBot{}, refusal(resp, raw)
		}
	}
	return settle(ctx, d, name)
}

// settle keeps the bot's declaration with the least identifier and
// deletes the other declarations of name, and answers the kept one.
func settle(ctx context.Context, d declarations, name string) (ClusterBot, error) {
	held, err := placedBots(ctx, d)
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
			if err := deleteDeclaration(ctx, d, h.id); err != nil {
				return ClusterBot{}, err
			}
		}
	}
	if kept == nil {
		return ClusterBot{}, errorx.New(errorx.KindUnavailable, "the cluster lists no declaration of the bot just placed")
	}
	return ClusterBot{Name: name, Generation: kept.generation}, nil
}

// deleteDeclaration deletes one declaration, and a declaration that is
// already gone is no error.
func deleteDeclaration(ctx context.Context, d declarations, id string) error {
	resp, raw, err := d.remove(ctx, id)
	if err != nil {
		return errorx.Wrap(err, "take the bot off the cluster", errorx.KindUnavailable)
	}
	if resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusNotFound {
		return refusal(resp, raw)
	}
	return nil
}

// RemoveFromCluster takes the bot named name off the default cluster,
// every declaration of it. A bot that is not there is already gone, so
// it is no error.
func (c *Client) RemoveFromCluster(ctx context.Context, name string) error {
	return c.RemoveFromClusterAt(ctx, Cluster{}, name)
}

// RemoveFromClusterAt takes the bot named name off at.
func (c *Client) RemoveFromClusterAt(ctx context.Context, at Cluster, name string) error {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	d := declarations{api, at}
	held, err := placedBots(ctx, d)
	if err != nil {
		return err
	}
	for _, h := range held {
		if h.name != name {
			continue
		}
		if err := deleteDeclaration(ctx, d, h.id); err != nil {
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
func placedBots(ctx context.Context, at declarations) ([]placedBot, error) {
	list, resp, raw, err := at.list(ctx)
	if err != nil {
		return nil, errorx.Wrap(err, "list the bots on the cluster", errorx.KindUnavailable)
	}
	if list == nil {
		return nil, refusal(resp, raw)
	}
	var out []placedBot
	for _, d := range list.Declarations {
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
