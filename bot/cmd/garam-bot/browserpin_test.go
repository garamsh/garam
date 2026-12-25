package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ProtonMail/go-crypto/openpgp"
	"github.com/ProtonMail/go-crypto/openpgp/armor"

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
	require.NoError(t, startBrowserPin(t.Context(), launcherOf(browserConfig{}), nil))
}

func TestStartBrowserPin_AMissingKeysFileStartsNothingAndAKeysFileThatIsNoKeyIsRefused(t *testing.T) {
	missing := browserConfig{pinURL: "https://example.invalid/browser-pin.json", keysFile: filepath.Join(t.TempDir(), "none.asc")}
	assert.NoError(t, startBrowserPin(t.Context(), launcherOf(missing), nil), "the daemon runs on without a pin")

	junk := filepath.Join(t.TempDir(), "keys.asc")
	require.NoError(t, os.WriteFile(junk, []byte("not a key"), 0o600))
	assert.Error(t, startBrowserPin(t.Context(), launcherOf(browserConfig{pinURL: missing.pinURL, keysFile: junk}), nil))
}

func launcherOf(browser browserConfig) *browserLauncher {
	return newBrowserLauncher(daemonConfig{browser: browser})
}

type noBots struct{}

func (noBots) Objects(string) ([]v1alpha1.Entry, error) { return nil, nil }

// keptPin leaves in cfg what an earlier read of a pin of version leaves: the pin, signed, and its key.
func keptPin(t *testing.T, cfg browserConfig, version string) {
	t.Helper()
	key, err := openpgp.NewEntity("packages", "", "packages@example.invalid", nil)
	require.NoError(t, err)
	var armored bytes.Buffer
	w, err := armor.Encode(&armored, openpgp.PublicKeyType, nil)
	require.NoError(t, err)
	require.NoError(t, key.Serialize(w))
	require.NoError(t, w.Close())
	require.NoError(t, os.WriteFile(cfg.keysFile, armored.Bytes(), 0o600))
	pin := fmt.Appendf(nil, `{"version":%q,"sha256":%q,"notAfter":%q}`, version, strings.Repeat("0", 64),
		time.Now().Add(time.Hour).Format(time.RFC3339))
	var signature bytes.Buffer
	require.NoError(t, openpgp.DetachSign(&signature, key, bytes.NewReader(pin), nil))
	kept, err := json.Marshal(map[string][]byte{"pin": pin, "signature": signature.Bytes()})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(cfg.dir, "browser-pin.kept"), kept, 0o600))
}

func TestStartBrowserPin_PrunesNoBuildABrowserOfTheLauncherRuns(t *testing.T) {
	cfg := browserConfig{
		pinURL:   "https://example.invalid/browser-pin.json",
		keysFile: filepath.Join(t.TempDir(), "keys.asc"),
		dir:      t.TempDir(),
	}
	keptPin(t, cfg, "1.0.0.3")
	for _, version := range []string{"1.0.0.1", "1.0.0.2", "1.0.0.3"} {
		require.NoError(t, os.MkdirAll(filepath.Join(cfg.dir, version), 0o700))
	}
	launcher := launcherOf(cfg)
	_, release, err := launcher.hold(func() (string, string, error) { return "build", "1.0.0.2", nil })
	require.NoError(t, err)
	defer release()

	require.NoError(t, startBrowserPin(t.Context(), launcher, noBots{}))

	// 1.0.0.1 is read before 1.0.0.2, so once 1.0.0.3 alone would be left the running one was passed.
	require.Eventually(t, func() bool {
		_, err := os.Stat(filepath.Join(cfg.dir, "1.0.0.1"))
		return os.IsNotExist(err)
	}, 5*time.Second, 10*time.Millisecond)
	assert.Never(t, func() bool {
		_, err := os.Stat(filepath.Join(cfg.dir, "1.0.0.2"))
		return os.IsNotExist(err)
	}, 200*time.Millisecond, 10*time.Millisecond, "a running browser's build stays")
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
