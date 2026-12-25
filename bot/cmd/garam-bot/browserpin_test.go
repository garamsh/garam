package main

import (
	"encoding/json"
	"os"
	"path/filepath"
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
	_, err := startBrowserPin(t.Context(), browserConfig{}, nil, nil, nil)
	require.NoError(t, err)
}

func TestStartBrowserPin_AMissingKeysFileStartsNothingAndAKeysFileThatIsNoKeyIsRefused(t *testing.T) {
	missing := browserConfig{pinURL: "https://example.invalid/browser-pin.json", keysFile: filepath.Join(t.TempDir(), "none.asc")}
	_, err := startBrowserPin(t.Context(), missing, nil, nil, nil)
	assert.NoError(t, err, "the daemon runs on without a pin")

	junk := filepath.Join(t.TempDir(), "keys.asc")
	require.NoError(t, os.WriteFile(junk, []byte("not a key"), 0o600))
	_, err = startBrowserPin(t.Context(), browserConfig{pinURL: missing.pinURL, keysFile: junk}, nil, nil, nil)
	assert.Error(t, err)
}

func TestDaemonFlags_BrowserPinDefaults(t *testing.T) {
	flags := newDaemonCommand().Flags()

	url, err := flags.GetString("browser-pin-url")
	require.NoError(t, err)
	assert.Equal(t, "https://dl.garam.sh/garam/browser/browser-pin.json", url)
	keys, err := flags.GetString("browser-pin-keys")
	require.NoError(t, err)
	assert.Equal(t, "/usr/share/garam/packages-key.asc", keys)
	dir, err := flags.GetString("browser-dir")
	require.NoError(t, err)
	assert.Equal(t, "browser", filepath.Base(dir), "the builds are kept in the daemon's state folder")
}
