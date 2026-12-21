package main

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
)

func botWith(t *testing.T, targets string) v1alpha1.Entry {
	t.Helper()
	object, err := json.Marshal(map[string]any{
		"apiVersion": "bot.garam.sh/v1alpha1", "kind": "Bot", "metadata": map[string]any{"name": "mira"},
		"spec": map[string]any{"screenTargets": json.RawMessage(targets)},
	})
	require.NoError(t, err)
	return v1alpha1.Entry{Object: object}
}

func TestWantsBrowser_IsTrueOnlyForAnEnabledBrowserTarget(t *testing.T) {
	for name, c := range map[string]struct {
		targets string
		want    bool
	}{
		"an enabled browser":         {`[{"kind":"browser","enabled":true}]`, true},
		"a disabled browser":         {`[{"kind":"browser","enabled":false}]`, false},
		"only a virtual desktop":     {`[{"kind":"desktop","placement":"virtual","enabled":true}]`, false},
		"a browser beside a desktop": {`[{"kind":"desktop","placement":"virtual","enabled":true},{"kind":"browser","enabled":true}]`, true},
		"no target":                  {`[]`, false},
	} {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, c.want, wantsBrowser([]v1alpha1.Entry{botWith(t, c.targets)}))
		})
	}
	assert.False(t, wantsBrowser([]v1alpha1.Entry{{Object: json.RawMessage(`not json`)}}), "an unreadable object wants none")
}

func TestStartBrowserPin_ReadsNothingWhereNoPinAddressIsSet(t *testing.T) {
	require.NoError(t, startBrowserPin(t.Context(), browserConfig{}, nil, nil))
	assert.Error(t, startBrowserPin(t.Context(), browserConfig{pinURL: "https://example.invalid/browser-pin.json", keysFile: "/nonexistent"}, nil, nil),
		"a pin address with no keys to check it by is refused at the start")
}
