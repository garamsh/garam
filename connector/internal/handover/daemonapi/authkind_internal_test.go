package daemonapi

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
)

// A Bot's auth kind is an open enumeration: a value this client does not
// know is read as unknown, and a known one or none is kept (VER-5).
func TestViewReadsAnUnknownAuthKindAsUnknown(t *testing.T) {
	bot := func(name, kind string) v1alpha1.Entry {
		return v1alpha1.Entry{
			Object:   json.RawMessage(`{"kind":"Bot","metadata":{"name":"` + name + `"}}`),
			AuthKind: kind,
		}
	}
	kinds := map[string]string{
		"sub":    v1alpha1.AuthKindSubscription,
		"key":    v1alpha1.AuthKindAPIKey,
		"none":   "",
		"future": "oauth-from-the-future",
	}
	want := map[string]string{
		"Bot/sub":    v1alpha1.AuthKindSubscription,
		"Bot/key":    v1alpha1.AuthKindAPIKey,
		"Bot/none":   "",
		"Bot/future": "unknown",
	}

	var state v1alpha1.State
	for name, kind := range kinds {
		state.Objects = append(state.Objects, bot(name, kind))
	}
	var view View
	view.reset(state)
	for key, kind := range want {
		assert.Equal(t, kind, view.Objects()[key].AuthKind, "reset: %s", key)
	}

	// A change carries the same entry, and reads the same way.
	view = View{}
	view.reset(v1alpha1.State{})
	for name, kind := range kinds {
		value, err := json.Marshal(bot(name, kind))
		require.NoError(t, err)
		view.apply([]v1alpha1.Change{{Type: v1alpha1.ChangeObject, Key: "Bot/" + name, Value: value}})
	}
	for key, kind := range want {
		assert.Equal(t, kind, view.Objects()[key].AuthKind, "apply: %s", key)
	}
}
