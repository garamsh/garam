package daemonapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"

	"github.com/garamsh/garam-bot/api/daemon/v1alpha1"
	declared "github.com/garamsh/garam-bot/api/declaration/v1alpha1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/garamsh/garam/connector/internal/declaration"
	"github.com/garamsh/garam/lib/errorx"
)

var _ declaration.Place = (*Client)(nil)

// Namespace answers the one namespace the place holds.
func (c *Client) Namespace(ctx context.Context) (string, error) {
	var place v1alpha1.Place
	err := c.call(ctx, http.MethodGet, "/place", nil, &place)
	if err != nil {
		return "", errorx.Wrap(err, "read the place")
	}
	return place.Namespace, nil
}

// Objects lists the place's objects.
func (c *Client) Objects(ctx context.Context) ([]declaration.Object, error) {
	var listed v1alpha1.List[v1alpha1.Entry]
	err := c.call(ctx, http.MethodGet, "/objects", nil, &listed)
	if err != nil {
		return nil, errorx.Wrap(err, "list objects")
	}
	out := make([]declaration.Object, 0, len(listed.Items))
	for _, entry := range listed.Items {
		var read unstructured.Unstructured
		if json.Unmarshal(entry.Object, &read.Object) != nil {
			return nil, errorx.New(errorx.KindInternal,
				"an object of the daemon's does not parse")
		}
		object := declaration.Object{Kind: read.GetKind(),
			Name: read.GetName(), Owner: entry.Owner,
			FromFile: entry.Origin == v1alpha1.OriginFile,
			Revision: entry.Revision, Stamp: Stamp(entry.Object)}
		// An object whose marker does not parse is nobody's of garam's.
		if management, err := declared.ManagementOf(&read); err == nil {
			if from, ok := management.Garam(); ok {
				object.Marker = &declaration.Marker{Record: from.Cluster,
					ID: from.ID, Generation: from.Generation}
			}
		}
		out = append(out, object)
	}
	return out, nil
}

// Put creates kind/name where revision is empty, and otherwise
// replaces that revision (OBJ-7), and answers the Stamp of what was
// written.
func (c *Client) Put(ctx context.Context, kind, name, revision string,
	object []byte) (string, error) {
	header := map[string]string{"If-None-Match": "*"}
	if revision != "" {
		header = ifMatch(revision)
	}
	if err := c.discover(ctx); err != nil {
		return "", err
	}
	body, err := stamped(object)
	if err != nil {
		return "", err
	}
	var entry v1alpha1.Entry
	err = c.send(ctx, request{method: http.MethodPut,
		path: objectPath(kind, name), body: body,
		header: header}, &entry)
	return Stamp(entry.Object), written(err)
}

// Delete deletes owner's kind/name, at revision where it is set
// (CLI-5). An object already gone is deleted.
func (c *Client) Delete(ctx context.Context,
	owner, kind, name, revision string) error {
	var header map[string]string
	if revision != "" {
		header = ifMatch(revision)
	}
	if err := c.discover(ctx); err != nil {
		return err
	}
	err := c.send(ctx, request{method: http.MethodDelete,
		path:   objectPath(kind, name) + "?owner=" + url.QueryEscape(owner),
		header: header}, nil)
	var refused *refusal
	if errors.As(err, &refused) && refused.code == v1alpha1.ErrNotFound {
		return nil
	}
	return written(err)
}

func ifMatch(revision string) map[string]string {
	return map[string]string{"If-Match": `"` + revision + `"`}
}

func objectPath(kind, name string) string {
	return v1alpha1.Prefix + "/objects/" + url.PathEscape(kind) + "/" +
		url.PathEscape(name)
}

// written reads an object write's refusal by its code (T-8).
func written(err error) error {
	var refused *refusal
	if !errors.As(err, &refused) {
		return err
	}
	var read error
	switch refused.code {
	case v1alpha1.ErrUnknownBinding:
		read = declaration.ErrUnbound
	case v1alpha1.ErrOwnerConflict, v1alpha1.ErrReadOnly:
		read = declaration.ErrHeld
	case v1alpha1.ErrInvalidObject, v1alpha1.ErrInvalidRequest,
		v1alpha1.ErrRequestTooLarge:
		read = declaration.ErrInvalidObject
	case v1alpha1.ErrNamespaceMismatch:
		read = declaration.ErrNamespace
	case v1alpha1.ErrPreconditionFailed:
		read = declaration.ErrChanged
	default:
		return err
	}
	return errorx.Wrap(read, refused.Error())
}
