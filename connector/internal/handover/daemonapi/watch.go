package daemonapi

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/garamsh/garam/connector/internal/handover"
)

const (
	// changesHold is how long the daemon may hold changes (WATCH-4).
	changesHold = 50 * time.Second
	// firstBackoff and lastBackoff are T-9's wait.
	firstBackoff = time.Second
	lastBackoff  = 30 * time.Second
	// unknown is how an open enumeration's unknown value reads (VER-5).
	unknown = "unknown"
)

// Sleep waits d, and answers the context's error where ctx ends first.
type Sleep func(ctx context.Context, d time.Duration) error

// View is what a watch holds of the place. It is safe for concurrent
// use.
type View struct {
	mu      sync.Mutex
	place   v1alpha1.Place
	objects map[string]v1alpha1.Entry
}

// Place answers the place as read last.
func (v *View) Place() v1alpha1.Place {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.place
}

// Objects answers the objects held, by "<kind>/<name>".
func (v *View) Objects() map[string]v1alpha1.Entry {
	v.mu.Lock()
	defer v.mu.Unlock()
	return maps.Clone(v.objects)
}

// Check reads discovery again (VER-3).
func (c *Client) Check(ctx context.Context) error {
	c.checked.Store(false)
	return c.discover(ctx)
}

// Watch reads the place and follows its changes until ctx ends
// (WATCH-1 to WATCH-5). It returns at once.
func (c *Client) Watch(ctx context.Context, sleep Sleep) *View {
	view := &View{objects: map[string]v1alpha1.Entry{}}
	go c.follow(ctx, sleep, view)
	return view
}

func (c *Client) follow(ctx context.Context, sleep Sleep, view *View) {
	cursor := ""
	backoff := firstBackoff
	for ctx.Err() == nil {
		next, err := c.read(ctx, cursor, view)
		var refused *refusal
		switch {
		case err == nil:
			// CLI-4: the next request goes at once.
			cursor, backoff = next, firstBackoff
		case errors.As(err, &refused) && refused.status == http.StatusGone:
			// CLI-3: the state is read again.
			cursor = ""
		default:
			wait := backoff
			var asked *handover.RetryAfterError
			if errors.As(err, &asked) {
				wait = max(wait, asked.After)
			}
			backoff = min(2*backoff, lastBackoff)
			if sleep(ctx, wait) != nil {
				return
			}
		}
	}
}

// read takes the state into view where cursor is empty, and otherwise
// the changes after it, and answers the cursor to read from next.
func (c *Client) read(ctx context.Context, cursor string,
	view *View) (string, error) {
	if err := c.discover(ctx); err != nil {
		return "", err
	}
	if cursor == "" {
		var state v1alpha1.State
		err := c.send(ctx, request{method: http.MethodGet,
			path: v1alpha1.Prefix + "/state"}, &state)
		if err != nil {
			return "", err
		}
		view.reset(state)
		return state.Cursor, nil
	}
	var changes v1alpha1.Changes
	err := c.send(ctx, request{method: http.MethodGet,
		path: v1alpha1.Prefix + "/changes?after=" + url.QueryEscape(cursor),
		held: changesHold}, &changes)
	if err != nil {
		return "", err
	}
	view.apply(changes.Changes)
	return changes.Cursor, nil
}

func (v *View) reset(state v1alpha1.State) {
	objects := make(map[string]v1alpha1.Entry, len(state.Objects))
	for _, entry := range state.Objects {
		var read unstructured.Unstructured
		if json.Unmarshal(entry.Object, &read.Object) == nil {
			objects[read.GetKind()+"/"+read.GetName()] = normaliseEntry(entry)
		}
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	v.place, v.objects = normalise(state.Place), objects
}

// apply applies changes, skipping a type it does not hold (CLI-2).
func (v *View) apply(changes []v1alpha1.Change) {
	v.mu.Lock()
	defer v.mu.Unlock()
	for _, change := range changes {
		switch change.Type {
		case v1alpha1.ChangePlace:
			var place v1alpha1.Place
			if !change.Deleted && json.Unmarshal(change.Value, &place) == nil {
				v.place = normalise(place)
			}
		case v1alpha1.ChangeObject:
			var entry v1alpha1.Entry
			switch {
			case change.Deleted:
				delete(v.objects, change.Key)
			case json.Unmarshal(change.Value, &entry) == nil:
				v.objects[change.Key] = normaliseEntry(entry)
			}
		}
	}
}

func normalise(place v1alpha1.Place) v1alpha1.Place {
	switch place.Kind {
	case v1alpha1.PlacePC, v1alpha1.PlaceNaruHost:
	default:
		place.Kind = unknown
	}
	switch place.Host.State {
	case v1alpha1.HostStarting, v1alpha1.HostRunning,
		v1alpha1.HostStopped, v1alpha1.HostFailed:
	default:
		place.Host.State = unknown
	}
	return place
}

// normaliseEntry reads an open enumeration's unknown value as unknown
// (VER-5).
func normaliseEntry(entry v1alpha1.Entry) v1alpha1.Entry {
	switch entry.AuthKind {
	case "", v1alpha1.AuthKindSubscription, v1alpha1.AuthKindAPIKey:
	default:
		entry.AuthKind = unknown
	}
	return entry
}
