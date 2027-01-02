package update

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"path"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/ProtonMail/go-crypto/openpgp"
	"github.com/ProtonMail/go-crypto/openpgp/armor"
	"github.com/klauspost/compress/zstd"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/versions"
	"github.com/garamsh/garam/lib/versions/versionstest"
)

const (
	december = "20261220T000000Z"
	january  = "20270110T000000Z"
)

// linuxes is the storage of garam's Linux and a PC that has none.
type linuxes struct {
	*world
	s       *LinuxSystems
	release string
}

func newLinuxes(t *testing.T) *linuxes {
	t.Helper()
	w := newWorld(t)
	s := &LinuxSystems{u: w.u, folder: filepath.Join(t.TempDir(), "linux"), app: "0.1.6", unpacked: largestUnpacked, keys: func() (openpgp.EntityList, error) { return versions.ReadKeys(w.u.keys) }}
	w.u.free = func(string) (uint64, error) { return 1 << 40, nil }
	return &linuxes{w, s, "0.1.0"}
}

// list is one of the system of snapshot, whose files it puts in the storage.
func (w *linuxes) list(number int64, snapshot string) map[string]any {
	var files []map[string]any
	for _, name := range []string{"cmdline", "initrd.img", "system.img", "vmlinuz"} {
		content := []byte(name + " of " + snapshot + "\n")
		at := path.Join(snapshot+"-"+w.release, runtime.GOARCH, "macos", name)
		w.files["/"+at] = content
		sum := sha256.Sum256(content)
		files = append(files, map[string]any{"system": "macos", "name": name, "path": at, "size": len(content), "sha256": hex.EncodeToString(sum[:])})
	}
	files = append(files, map[string]any{"system": "windows", "name": "system.tar.zst", "path": "x", "size": 1, "sha256": "x"})
	return map[string]any{
		"form": 1, "product": "garam-linux-system", "oldestApp": "0.1.6-dev.10", "number": number, "expires": now.Add(24 * time.Hour), "snapshot": snapshot, "oldest": december, "release": w.release,
		"architectures": map[string]any{runtime.GOARCH: map[string]any{"files": files}},
	}
}

func (w *linuxes) publish(list map[string]any, key *openpgp.Entity) {
	w.t.Helper()
	raw, err := json.Marshal(list)
	require.NoError(w.t, err)
	var signature bytes.Buffer
	a, err := armor.Encode(&signature, openpgp.SignatureType, nil)
	require.NoError(w.t, err)
	_, err = a.Write(versionstest.Sign(w.t, key, raw, now.Add(-time.Hour)))
	require.NoError(w.t, err)
	require.NoError(w.t, a.Close())
	published, err := json.Marshal(map[string]any{"signed": raw, "signature": signature.String()})
	require.NoError(w.t, err)
	w.files["/list.json"] = published
}

// windowsList is a list of the system of snapshot for a Windows PC, whose
// tar unpacks to content.
func (w *linuxes) windowsList(number int64, snapshot, content string) map[string]any {
	w.t.Helper()
	z, err := zstd.NewWriter(nil)
	require.NoError(w.t, err)
	packed := z.EncodeAll([]byte(content), nil)
	at := path.Join(snapshot+"-"+w.release, runtime.GOARCH, "windows", "system.tar.zst")
	w.files["/"+at] = packed
	sum := sha256.Sum256(packed)
	l := w.list(number, snapshot)
	l["architectures"] = map[string]any{runtime.GOARCH: map[string]any{"files": []map[string]any{
		{"system": "windows", "name": "system.tar.zst", "path": at, "size": len(packed), "sha256": hex.EncodeToString(sum[:])},
	}}}
	return l
}
