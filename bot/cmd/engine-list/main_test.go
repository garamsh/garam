package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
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
	npm    *ecdsa.PrivateKey
	url    string
}

// newFixture publishes the engines as their makers do: Claude Code and
// opencode at version 1.0.0, Codex at 0.1.0 with codex-acp 1.0.0 and Node
// 2.0.0.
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
	npm, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	npmPublic, err := x509.MarshalPKIXPublicKey(&npm.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{files: map[string][]byte{}, signer: signer, npm: npm}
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
		npm: server.URL + "/npm", npmKeyID: "a key", npmKey: base64.StdEncoding.EncodeToString(npmPublic), node: server.URL + "/node", nodeKeys: key.Bytes(),
		nodeFingerprints: []string{fmt.Sprintf("%X", signer.PrimaryKey.Fingerprint)},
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

	archive := targz(t, "opencode", "opencode")
	var assets []string
	for _, name := range opencodeAssets {
		assets = append(assets, f.asset(name, archive))
	}
	f.files["/api/repos/anomalyco/opencode/releases/tags/v1.0.0"] = []byte(`{"assets":[` + strings.Join(assets, ",") + `]}`)
	f.publishCodex(t)
}

// asset serves body as a release's file of that name and describes it.
func (f *fixture) asset(name string, body []byte) string {
	f.files["/download/"+name] = body
	return fmt.Sprintf(`{"name":%q,"size":%d,"digest":"sha256:%s","browser_download_url":"%s/download/%s"}`,
		name, len(body), hexOf(body), f.url, name)
}

func (f *fixture) publishCodex(t *testing.T) {
	t.Helper()
	var assets, sums []string
	for _, platform := range codexPlatforms {
		name := "codex-" + platform.codex
		assets = append(assets, f.asset(name+".tar.gz", targz(t, name, "codex")))
		host := codeModeHost + "-" + platform.codex
		assets = append(assets, f.asset(host+".tar.gz", targz(t, host, "host")))
		folder := "node-v2.0.0-" + platform.node
		node := targz(t, folder+"/bin/node", "node")
		f.files["/node/v2.0.0/"+folder+".tar.gz"] = node
		sums = append(sums, hexOf(node)+"  "+folder+".tar.gz\n")
	}
	f.files["/api/repos/openai/codex/releases/tags/rust-v0.1.0"] = []byte(`{"assets":[` + strings.Join(assets, ",") + `]}`)
	slices.Sort(sums)
	f.sign(t, "/node/v2.0.0/SHASUMS256.txt", strings.Join(sums, ""))
	script := targz(t, "package/dist/index.js", "script")
	f.files["/npm/codex-acp-1.0.0.tgz"] = script
	sum := sha512.Sum512(script)
	integrity := "sha512-" + base64.StdEncoding.EncodeToString(sum[:])
	signed := sha256.Sum256([]byte("@agentclientprotocol/codex-acp@1.0.0:" + integrity))
	signature, err := ecdsa.SignASN1(rand.Reader, f.npm, signed[:])
	if err != nil {
		t.Fatal(err)
	}
	f.files[registry] = []byte(fmt.Sprintf(
		`{"version":"1.0.0","dependencies":{"@openai/codex":"^0.1.0"},"dist":{"tarball":"%s/npm/codex-acp-1.0.0.tgz","integrity":%q,`+
			`"signatures":[{"keyid":"a key","sig":%q}]}}`,
		f.url, integrity, base64.StdEncoding.EncodeToString(signature)))
}

const registry = "/npm/@agentclientprotocol/codex-acp/1.0.0"

// targz is an archive of one file.
func targz(t *testing.T, name, body string) []byte {
	t.Helper()
	var out bytes.Buffer
	zipped := gzip.NewWriter(&out)
	archive := tar.NewWriter(zipped)
	if err := archive.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	if _, err := archive.Write([]byte(body)); err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(archive.Close(), zipped.Close()); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// sums adds a SHA256SUMS asset to the release.
func (f *fixture) sums(content string) {
	const release = "/api/repos/anomalyco/opencode/releases/tags/v1.0.0"
	f.files["/download/SHA256SUMS"] = []byte(content)
	f.files[release] = []byte(strings.Replace(string(f.files[release]), `{"assets":[`,
		`{"assets":[{"name":"SHA256SUMS","browser_download_url":"`+f.url+`/download/SHA256SUMS"},`, 1))
}

func versions() map[string]string {
	return map[string]string{
		"claude-code": "1.0.0", "opencode": "1.0.0", "codex": "0.1.0", codexACPKey: "1.0.0", nodeKey: "2.0.0",
	}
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
	if err != nil || len(list.Engines) != 3 {
		t.Fatalf("wrote %s: %v", written, err)
	}
	// The check takes the versions from the file.
	none := map[string]string{}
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
		"Node's digests changed after they were signed": func(_ *testing.T, f *fixture) {
			f.files["/node/v2.0.0/SHASUMS256.txt"] = append(f.files["/node/v2.0.0/SHASUMS256.txt"], '\n')
		},
		"Node's digests signed by a key that is not listed": func(_ *testing.T, f *fixture) {
			f.makers.nodeFingerprints = []string{anthropicFingerprint}
		},
		"a Node that is not the one signed": func(t *testing.T, f *fixture) {
			f.files["/node/v2.0.0/node-v2.0.0-linux-x64.tar.gz"] = targz(t, "node-v2.0.0-linux-x64/bin/node", "evil")
		},
		"a package the registry did not sign": func(t *testing.T, f *fixture) {
			// The registry's answer and the file agree, and the signature is of another.
			evil := targz(t, "package/dist/index.js", "evil")
			f.files["/npm/codex-acp-1.0.0.tgz"] = evil
			sum := sha512.Sum512(evil)
			before := string(f.files[registry])
			from := strings.Index(before, "sha512-")
			to := from + strings.Index(before[from:], `"`)
			f.files[registry] = []byte(before[:from] + "sha512-" + base64.StdEncoding.EncodeToString(sum[:]) + before[to:])
		},
		"a codex-acp that is not what the registry names": func(t *testing.T, f *fixture) {
			f.files["/npm/codex-acp-1.0.0.tgz"] = targz(t, "package/dist/index.js", "evil")
		},
		"a release without the program Codex runs tools in": func(_ *testing.T, f *fixture) {
			const path = "/api/repos/openai/codex/releases/tags/rust-v0.1.0"
			f.files[path] = []byte(strings.ReplaceAll(string(f.files[path]), `"name":"`+codeModeHost, `"name":"other`))
		},
		"a registry that answers another version": func(_ *testing.T, f *fixture) {
			f.files[registry] = []byte(strings.Replace(string(f.files[registry]), `"version":"1.0.0"`, `"version":"1.0.1"`, 1))
		},
		"a codex-acp made for a later Codex of the same minor": func(_ *testing.T, f *fixture) {
			f.files[registry] = []byte(strings.Replace(string(f.files[registry]), "^0.1.0", "^0.1.1", 1))
		},
		"a codex-acp made for another Codex": func(_ *testing.T, f *fixture) {
			f.files[registry] = []byte(strings.Replace(string(f.files[registry]), "^0.1.0", "^0.2.0", 1))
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

// The keys in the repository are those of the fingerprints Node's releasers
// publish, each of them.
func TestNodeKeys(t *testing.T) {
	keys, err := openpgp.ReadArmoredKeyRing(bytes.NewReader(nodeKeys))
	if err != nil {
		t.Fatal(err)
	}
	var held []string
	for _, key := range keys {
		held = append(held, fmt.Sprintf("%X", key.PrimaryKey.Fingerprint))
	}
	slices.Sort(held)
	if !slices.Equal(held, nodeFingerprints) {
		t.Fatalf("the keys are %q", held)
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
