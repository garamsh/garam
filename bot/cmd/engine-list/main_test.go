package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ProtonMail/go-crypto/openpgp"
	"github.com/ProtonMail/go-crypto/openpgp/armor"
	"github.com/klauspost/compress/zstd"

	"github.com/garamsh/garam/bot/internal/engines"
)

func hexOf(body []byte) string {
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}

type fixture struct {
	files  map[string][]byte
	makers makers
	signer *openpgp.Entity
	url    string
}

// newFixture publishes both engines at version 1.0.0 as their makers do.
func newFixture(t *testing.T) *fixture {
	t.Helper()
	signer, err := openpgp.NewEntity("A maker", "", "maker@example.test", nil)
	if err != nil {
		t.Fatal(err)
	}
	var key bytes.Buffer
	armored, err := armor.Encode(&key, openpgp.PublicKeyType, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := signer.Serialize(armored); err != nil {
		t.Fatal(err)
	}
	if err := armored.Close(); err != nil {
		t.Fatal(err)
	}
	f := &fixture{files: map[string][]byte{}, signer: signer}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := f.files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(body)
	}))
	t.Cleanup(server.Close)
	f.url = server.URL
	f.makers = makers{
		client: server.Client(), claude: server.URL + "/claude", key: key.Bytes(),
		fingerprint: fmt.Sprintf("%X", signer.PrimaryKey.Fingerprint), github: server.URL + "/api",
	}
	f.publish(t)
	return f
}

func (f *fixture) sign(t *testing.T, path, body string) {
	t.Helper()
	f.files[path] = []byte(body)
	var signature bytes.Buffer
	if err := openpgp.DetachSign(&signature, f.signer, strings.NewReader(body), nil); err != nil {
		t.Fatal(err)
	}
	f.files[path+".sig"] = signature.Bytes()
}

func (f *fixture) publish(t *testing.T) {
	t.Helper()
	program := []byte("claude")
	encoder, err := zstd.NewWriter(nil)
	if err != nil {
		t.Fatal(err)
	}
	compressed := encoder.EncodeAll(program, nil)
	entries := func(binary string, body []byte) string {
		one := fmt.Sprintf(`{"binary":%q,"checksum":%q,"size":%d}`, binary, hexOf(body), len(body))
		return fmt.Sprintf(`{"version":"1.0.0","platforms":{"linux-arm64":%s,"linux-x64":%s}}`, one, one)
	}
	f.sign(t, "/claude/1.0.0/manifest.json", entries("claude", program))
	f.sign(t, "/claude/1.0.0/manifest.zst.json", entries("claude.zst", compressed))
	f.files["/claude/1.0.0/linux-arm64/claude.zst"] = compressed
	f.files["/claude/1.0.0/linux-x64/claude.zst"] = compressed

	var out bytes.Buffer
	zipped := gzip.NewWriter(&out)
	archive := tar.NewWriter(zipped)
	if err := archive.WriteHeader(&tar.Header{Name: "opencode", Mode: 0o755, Size: 8, Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	if _, err := archive.Write([]byte("opencode")); err != nil {
		t.Fatal(err)
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zipped.Close(); err != nil {
		t.Fatal(err)
	}
	var assets []string
	for _, name := range opencodeAssets {
		f.files["/download/"+name] = out.Bytes()
		assets = append(assets, fmt.Sprintf(`{"name":%q,"size":%d,"digest":"sha256:%s","browser_download_url":"%s/download/%s"}`,
			name, out.Len(), hexOf(out.Bytes()), f.url, name))
	}
	f.files["/api/repos/anomalyco/opencode/releases/tags/v1.0.0"] = []byte(`{"assets":[` + strings.Join(assets, ",") + `]}`)
}

// sums adds a SHA256SUMS asset to the release.
func (f *fixture) sums(content string) {
	const release = "/api/repos/anomalyco/opencode/releases/tags/v1.0.0"
	f.files["/download/SHA256SUMS"] = []byte(content)
	f.files[release] = []byte(strings.Replace(string(f.files[release]), `{"assets":[`,
		`{"assets":[{"name":"SHA256SUMS","browser_download_url":"`+f.url+`/download/SHA256SUMS"},`, 1))
}

func versions() map[string]string {
	return map[string]string{"claude-code": "1.0.0", "opencode": "1.0.0"}
}

func TestWriteThenCheck(t *testing.T) {
	f := newFixture(t)
	file := filepath.Join(t.TempDir(), "engines.json")
	if err := run(t.Context(), f.makers, file, false, versions()); err != nil {
		t.Fatal(err)
	}
	written, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	list, err := engines.Parse(written)
	if err != nil || len(list.Engines) != 2 {
		t.Fatalf("wrote %s: %v", written, err)
	}
	// The check takes the versions from the file.
	none := map[string]string{"claude-code": "", "opencode": ""}
	if err := run(t.Context(), f.makers, file, true, none); err != nil {
		t.Fatal(err)
	}
	edited := bytes.Replace(written, []byte(`"MIT"`), []byte(`"ISC"`), 1)
	if err := os.WriteFile(file, edited, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := run(t.Context(), f.makers, file, true, map[string]string{}); err == nil {
		t.Fatal("a file that is not what is published passed the check")
	}
	if after, _ := os.ReadFile(file); !bytes.Equal(after, edited) {
		t.Fatal("the check wrote the file")
	}
}

func TestRefuses(t *testing.T) {
	const manifest = "/claude/1.0.0/manifest.json"
	for name, change := range map[string]func(*testing.T, *fixture){
		"a manifest changed after it was signed": func(_ *testing.T, f *fixture) {
			f.files[manifest] = append(f.files[manifest], ' ')
		},
		"a compressed manifest with no signature": func(_ *testing.T, f *fixture) {
			delete(f.files, "/claude/1.0.0/manifest.zst.json.sig")
		},
		"a key of another fingerprint": func(_ *testing.T, f *fixture) { f.makers.fingerprint = anthropicFingerprint },
		"a signed manifest of another version": func(t *testing.T, f *fixture) {
			f.sign(t, manifest, strings.Replace(string(f.files[manifest]), "1.0.0", "0.9.0", 1))
		},
		"a download that is not what the manifest names": func(_ *testing.T, f *fixture) {
			f.files["/claude/1.0.0/linux-arm64/claude.zst"] = []byte("evil")
		},
		"sums that differ from GitHub's digest": func(_ *testing.T, f *fixture) {
			f.sums(strings.Repeat("0", 64) + "  opencode-linux-arm64.tar.gz\n")
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			change(t, f)
			file := filepath.Join(t.TempDir(), "engines.json")
			if err := run(t.Context(), f.makers, file, false, versions()); err == nil {
				t.Fatal("accepted")
			}
			if _, err := os.Stat(file); !os.IsNotExist(err) {
				t.Fatal("the list was written")
			}
		})
	}
}

// The key in the repository is the one of the fingerprint Anthropic
// publishes.
func TestAnthropicKey(t *testing.T) {
	keys, err := openpgp.ReadArmoredKeyRing(bytes.NewReader(anthropicKey))
	if err != nil {
		t.Fatal(err)
	}
	if len(keys) != 1 || fmt.Sprintf("%X", keys[0].PrimaryKey.Fingerprint) != anthropicFingerprint {
		t.Fatal("the key is another")
	}
}
