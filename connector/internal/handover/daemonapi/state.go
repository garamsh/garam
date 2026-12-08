package daemonapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	declared "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/garamsh/garam/connector/internal/report"
	"github.com/garamsh/garam/lib/errorx"
)

var _ report.Daemon = (*Client)(nil)

// reportedKinds are the kinds a report carries (REP-2, REP-3).
var reportedKinds = []string{"Bot", "Workspace", "WorkspaceClass", "BotPool"}

// View reads the daemon's state (WATCH-1).
func (c *Client) View(ctx context.Context) (report.View, error) {
	var state v1alpha1.State
	if err := c.call(ctx, http.MethodGet, "/state", nil, &state); err != nil {
		return report.View{}, errorx.Wrap(err, "read the state")
	}
	view := report.View{Namespace: state.Place.Namespace, Cursor: state.Cursor}
	for _, entry := range state.Objects {
		var read unstructured.Unstructured
		var members struct {
			Spec   json.RawMessage `json:"spec"`
			Status json.RawMessage `json:"status"`
		}
		meta, err := metadataOf(entry.Object)
		if err != nil || json.Unmarshal(entry.Object, &read.Object) != nil ||
			json.Unmarshal(entry.Object, &members) != nil {
			return report.View{}, errorx.New(errorx.KindInternal,
				"an object of the daemon's does not parse")
		}
		if !slices.Contains(reportedKinds, read.GetKind()) {
			continue
		}
		object := report.Object{APIVersion: read.GetAPIVersion(),
			Kind: read.GetKind(), Namespace: view.Namespace,
			Name: read.GetName(), UID: string(read.GetUID()),
			Generation: max(meta.Generation, 1), Binding: entry.Owner,
			Spec: members.Spec, Status: members.Status}
		if len(object.Status) == 0 || string(object.Status) == "null" {
			object.Status = json.RawMessage(`{}`)
		}
		// An object whose marker does not parse is nobody's of garam's.
		if management, err := declared.ManagementOf(&read); err == nil {
			if from, ok := management.Garam(); ok {
				object.Marker = report.Marker{Record: from.Cluster, ID: from.ID}
			}
		}
		view.Objects = append(view.Objects, object)
	}
	return view, nil
}

// Await returns once something changed after cursor, or wait passed
// (WATCH-4). wait stays under requestTimeout.
func (c *Client) Await(ctx context.Context, cursor string,
	wait time.Duration) error {
	var changes v1alpha1.Changes
	err := c.call(ctx, http.MethodGet, "/changes?after="+
		url.QueryEscape(cursor)+"&wait="+
		strconv.Itoa(int(wait/time.Second)), nil, &changes)
	if err != nil {
		return errorx.Wrap(err, "await a change")
	}
	return nil
}
