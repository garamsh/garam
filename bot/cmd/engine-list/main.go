// Command engine-list writes internal/engines/engines.json, the files of
// each engine that the daemon fetches (garam ADR-0502), from what the
// makers publish for the versions it names.
//
// Without -check it writes the file, at the versions the flags name or
// else the file's own. With -check it changes nothing and fails unless
// what the makers publish for those versions is the file, byte for byte.
// Either way every file is fetched from its maker, unpacked as the daemon
// does it, and thrown away.
package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/ProtonMail/go-crypto/openpgp"

	"github.com/garamsh/garam/bot/internal/engines"
	"github.com/garamsh/garam/bot/pkg/pinfetch"
)

// anthropicKey is the key Anthropic signs Claude Code's release manifests
// with, as published at
// https://downloads.claude.ai/keys/claude-code.asc.
//
//go:embed anthropic.asc
var anthropicKey []byte

// anthropicFingerprint is the fingerprint Anthropic publishes for it.
const anthropicFingerprint = "31DDDE24DDFAB679F42D7BD2BAA929FF1A7ECACE"

// nodeKeys are the keys of the people who release Node.js, as
// https://github.com/nodejs/release-keys holds those of the active ones.
//
// The one that signed the checksums of Node 26.15.1,
// 890C08DB8579162FEE0DF9DB8BEAB4DFCF555EF4, expires on 2027-06-04, and
// an expired key's signature is refused: from that day -check fails with
// nothing changed. Before then, take the key's new expiry from that
// repository, or list a Node another of them signed.
//
//go:embed node-release-keys.asc
var nodeKeys []byte

// nodeFingerprints are the ones that repository lists for them.
var nodeFingerprints = []string{
	"108F52B48DB57BB0CC439B2997B01419BD92F80A",
	"5BE8A3F6C8A5C01D106C0AD820B1A390B168D356",
	"655F3B5C1FB3FA8D1A0CA6BDE4A7D232B936D2FD",
	"890C08DB8579162FEE0DF9DB8BEAB4DFCF555EF4",
	"A363A499291CBBC940DD62E41F10027AF002F8B0",
	"C82FA3AE1CBEDC6BE46B9360C43CEC45C17AB93C",
	"DD792F5973C6DE52C432CBDAC77ABFA00DDBF2B7",
	"F97B429D4DB00B9643F6A4C645D265CD0412B8B5",
}

// npmKeyID and npmKey are the key the npm registry signs what it
// publishes with, as https://registry.npmjs.org/-/npm/v1/keys names it:
// the key is its base64 DER.
const (
	npmKeyID = "SHA256:DhQ8wR5APBvFHLF/+Tc+AYvPOdTpcIDqOhxsBHRwC7U"
	npmKey   = "MFkwEwYHKoZIzj0CAQYIKoZIzj0DAQcDQgAEY6Ya7W++7aUPzvMTrezH6Ycx3c+HOKYCcNGybJZSCJq/fd7Qa8uuAKtdIkUQtQiEKERhAmE5lMMJhP8OkDOa2g=="
)

// makers are where the makers publish and what some of it is signed with.
type makers struct {
	client *http.Client
	// claude holds Claude Code's releases, one folder a version.
	claude      string
	key         []byte
	fingerprint string
	// github is GitHub's API, and token one it accepts, which only raises
	// how often it may be asked.
	github string
	token  string
	// npm is the npm registry, and node holds Node's releases, one folder
	// a version.
	npm              string
	npmKeyID         string
	npmKey           string
	node             string
	nodeKeys         []byte
	nodeFingerprints []string
}

func published() makers {
	return makers{
		client:      &http.Client{CheckRedirect: pinfetch.HTTPSOnly},
		claude:      "https://downloads.claude.ai/claude-code-releases",
		key:         anthropicKey,
		fingerprint: anthropicFingerprint,
		github:      "https://api.github.com",
		token:       os.Getenv("GITHUB_TOKEN"),
		npm:         "https://registry.npmjs.org",
		npmKeyID:    npmKeyID,
		npmKey:      npmKey,
		node:        "https://nodejs.org/dist",

		nodeKeys:         nodeKeys,
		nodeFingerprints: nodeFingerprints,
	}
}

func main() {
	file := flag.String("file", "internal/engines/engines.json", "the list")
	check := flag.Bool("check", false, "fail unless the list is what the makers publish")
	claude := flag.String("claude", "", "Claude Code's version, in place of the list's")
	opencode := flag.String("opencode", "", "opencode's version, in place of the list's")
	codex := flag.String("codex", "", "Codex's version, in place of the list's")
	codexACP := flag.String("codex-acp", "", "codex-acp's version, in place of the list's")
	node := flag.String("node", "", "the version of the Node that runs codex-acp, in place of the list's")
	flag.Parse()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	if err := run(ctx, published(), *file, *check, map[string]string{
		"claude-code": *claude, "opencode": *opencode, "codex": *codex, codexACPKey: *codexACP, nodeKey: *node,
	}); err != nil {
		fmt.Fprintln(os.Stderr, "engine-list:", err)
		os.Exit(1)
	}
}

// run writes or checks the list at file.
func run(ctx context.Context, m makers, file string, check bool, versions map[string]string) error {
	current, err := os.ReadFile(file) //nolint:gosec // the caller's own path
	if err != nil && (check || !errors.Is(err, os.ErrNotExist)) {
		return err
	}
	if err == nil {
		held, err := engines.Parse(current)
		if err != nil {
			return err
		}
		for _, e := range held.Engines {
			if versions[e.Name] == "" {
				versions[e.Name] = e.Version
			}
			if e.Name == "codex" {
				keepCodexParts(e, versions)
			}
		}
	}
	work, err := os.MkdirTemp("", "engine-list-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(work) }()
	list, err := m.list(ctx, work, versions)
	if err != nil {
		return err
	}
	written, err := encode(list)
	if err != nil {
		return err
	}
	if _, err := engines.Parse(written); err != nil {
		return err
	}
	if check && !bytes.Equal(written, current) {
		return fmt.Errorf("%s is not what the makers publish; run make engine-list. They publish:\n%s", file, written)
	}
	if err := unpackAll(ctx, m.client, work, list); err != nil {
		return err
	}
	if check {
		return nil
	}
	return os.WriteFile(file, written, 0o644) //nolint:gosec // a file of the repository
}

func encode(list engines.List) ([]byte, error) {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	err := encoder.Encode(list)
	return out.Bytes(), err
}

// unpackAll installs every engine for every architecture as the daemon
// does, so that a list the daemon would refuse is not written.
func unpackAll(ctx context.Context, client *http.Client, work string, list engines.List) error {
	for _, e := range list.Engines {
		for arch := range e.Platforms {
			dir, err := os.MkdirTemp(work, "unpacked-*")
			if err != nil {
				return err
			}
			manager := engines.New(engines.Options{Dir: dir, List: list, Arch: arch, Client: client})
			if err := manager.Install(ctx, e.Name, nil); err != nil {
				return fmt.Errorf("%s: %w", arch, err)
			}
			if err := os.RemoveAll(dir); err != nil {
				return err
			}
		}
	}
	return nil
}

// list makes the list from what the makers publish for versions.
func (m makers) list(ctx context.Context, work string, versions map[string]string) (engines.List, error) {
	for name, version := range versions {
		if version == "" {
			return engines.List{}, fmt.Errorf("no version of %s is named", name)
		}
	}
	claude, err := m.claudeCode(ctx, versions["claude-code"])
	if err != nil {
		return engines.List{}, fmt.Errorf("claude-code: %w", err)
	}
	opencode, err := m.opencode(ctx, work, versions["opencode"])
	if err != nil {
		return engines.List{}, fmt.Errorf("opencode: %w", err)
	}
	codex, err := m.codex(ctx, work, versions["codex"], versions[codexACPKey], versions[nodeKey])
	if err != nil {
		return engines.List{}, fmt.Errorf("codex: %w", err)
	}
	return engines.List{Engines: []engines.Engine{claude, codex, opencode}}, nil
}

// claudePlatforms are the names Anthropic's manifests give a GOARCH's
// glibc build for Linux.
var claudePlatforms = map[string]string{"arm64": "linux-arm64", "amd64": "linux-x64"}

type claudeManifest struct {
	Version   string `json:"version"`
	Platforms map[string]struct {
		Binary   string `json:"binary"`
		Checksum string `json:"checksum"`
		Size     int64  `json:"size"`
	} `json:"platforms"`
}

// claudeCode reads a version's two manifests, each signed by Anthropic:
// one names the compressed file that is fetched and the other the program
// in it.
func (m makers) claudeCode(ctx context.Context, version string) (engines.Engine, error) {
	base := m.claude + "/" + version
	plain, err := m.manifest(ctx, base+"/manifest.json", version)
	if err != nil {
		return engines.Engine{}, err
	}
	compressed, err := m.manifest(ctx, base+"/manifest.zst.json", version)
	if err != nil {
		return engines.Engine{}, err
	}
	e := engines.Engine{
		Name: "claude-code", Version: version,
		Maker:     "Anthropic",
		License:   "Proprietary: © Anthropic PBC, all rights reserved",
		Terms:     "https://code.claude.com/docs/en/legal-and-compliance",
		Programs:  map[string]string{"claude": "claude"},
		Platforms: map[string][]engines.Piece{},
	}
	for arch, platform := range claudePlatforms {
		program, ok := plain.Platforms[platform]
		file, also := compressed.Platforms[platform]
		if !ok || !also || program.Binary != "claude" || file.Binary != "claude.zst" {
			return engines.Engine{}, fmt.Errorf("the manifests of %s name no %s file as expected", version, platform)
		}
		e.Platforms[arch] = []engines.Piece{{
			URL:  base + "/" + platform + "/" + file.Binary,
			Size: file.Size, Digest: "sha256:" + file.Checksum,
			Unpack: engines.UnpackZstd, To: "claude",
			UnpackedSize: program.Size, UnpackedDigest: "sha256:" + program.Checksum,
		}}
	}
	return e, nil
}

func (m makers) manifest(ctx context.Context, address, version string) (claudeManifest, error) {
	var manifest claudeManifest
	body, err := m.get(ctx, address)
	if err != nil {
		return manifest, err
	}
	signature, err := m.get(ctx, address+".sig")
	if err != nil {
		return manifest, err
	}
	if err := signed(m.key, []string{m.fingerprint}, body, signature); err != nil {
		return manifest, fmt.Errorf("%s: %w", address, err)
	}
	if err := json.Unmarshal(body, &manifest); err != nil {
		return manifest, fmt.Errorf("%s: %w", address, err)
	}
	if manifest.Version != version {
		return manifest, fmt.Errorf("%s is the manifest of %q, not of %s", address, manifest.Version, version)
	}
	return manifest, nil
}

// signed checks that a key of ring, each of a published fingerprint, signed body.
func signed(ring []byte, fingerprints []string, body, signature []byte) error {
	keys, err := openpgp.ReadArmoredKeyRing(bytes.NewReader(ring))
	if err != nil {
		return err
	}
	if len(keys) == 0 || slices.ContainsFunc(keys, func(key *openpgp.Entity) bool {
		fingerprint := fmt.Sprintf("%X", key.PrimaryKey.Fingerprint)
		return !slices.ContainsFunc(fingerprints, func(f string) bool { return strings.EqualFold(f, fingerprint) })
	}) {
		return errors.New("a key is not one of the published fingerprints")
	}
	check := openpgp.CheckDetachedSignature
	if bytes.HasPrefix(signature, []byte("-----BEGIN")) {
		check = openpgp.CheckArmoredDetachedSignature
	}
	if _, err := check(keys, bytes.NewReader(body), bytes.NewReader(signature), nil); err != nil {
		return fmt.Errorf("%w: the signature: %w", pinfetch.ErrUnverified, err)
	}
	return nil
}

// opencodeAssets are the release files for a GOARCH. The x64 one is the
// build that needs no AVX2, which a Mac's virtual machine may not offer.
var opencodeAssets = map[string]string{
	"arm64": "opencode-linux-arm64.tar.gz",
	"amd64": "opencode-linux-x64-baseline.tar.gz",
}

type release struct {
	Assets []struct {
		Name   string `json:"name"`
		Size   int64  `json:"size"`
		Digest string `json:"digest"`
		URL    string `json:"browser_download_url"`
	} `json:"assets"`
}

// opencode takes a release's files from GitHub. Its maker signs nothing:
// the digest is the one GitHub computed of the upload, which is compared
// with the release's SHA256SUMS where it has one.
func (m makers) opencode(ctx context.Context, work, version string) (engines.Engine, error) {
	body, err := m.get(ctx, m.github+"/repos/anomalyco/opencode/releases/tags/v"+version)
	if err != nil {
		return engines.Engine{}, err
	}
	var held release
	if err := json.Unmarshal(body, &held); err != nil {
		return engines.Engine{}, err
	}
	sums := map[string]string{}
	for _, asset := range held.Assets {
		if asset.Name != "SHA256SUMS" {
			continue
		}
		data, err := m.get(ctx, asset.URL)
		if err != nil {
			return engines.Engine{}, err
		}
		for line := range strings.Lines(string(data)) {
			if fields := strings.Fields(line); len(fields) == 2 {
				sums[strings.TrimPrefix(fields[1], "*")] = "sha256:" + fields[0]
			}
		}
		if len(sums) == 0 {
			return engines.Engine{}, errors.New("its SHA256SUMS names nothing")
		}
	}
	e := engines.Engine{
		Name: "opencode", Version: version,
		Maker:     "Anomaly",
		License:   "MIT",
		Terms:     "https://github.com/anomalyco/opencode/blob/v" + version + "/LICENSE",
		Programs:  map[string]string{"opencode": "opencode"},
		Platforms: map[string][]engines.Piece{},
	}
	for arch, name := range opencodeAssets {
		var piece engines.Piece
		for _, asset := range held.Assets {
			if asset.Name == name {
				piece = engines.Piece{
					URL: asset.URL, Size: asset.Size, Digest: asset.Digest,
					Unpack: engines.UnpackTarGz, From: "opencode", To: "opencode",
				}
			}
		}
		if piece.URL == "" {
			return engines.Engine{}, fmt.Errorf("the release has no %s", name)
		}
		if len(sums) > 0 && sums[name] != piece.Digest {
			return engines.Engine{}, fmt.Errorf("%w: SHA256SUMS and GitHub differ on %s", pinfetch.ErrUnverified, path.Base(name))
		}
		size, err := m.memberSize(ctx, work, piece)
		if err != nil {
			return engines.Engine{}, fmt.Errorf("%s: %w", name, err)
		}
		piece.UnpackedSize = size
		e.Platforms[arch] = []engines.Piece{piece}
	}
	return e, nil
}

// memberSize fetches an archive and answers the size of the member the
// piece takes.
func (m makers) memberSize(ctx context.Context, work string, p engines.Piece) (int64, error) {
	digest, err := pinfetch.ParseDigest(p.Digest)
	if err != nil {
		return 0, err
	}
	file, err := os.Create(filepath.Join(work, "archive"))
	if err != nil {
		return 0, err
	}
	defer func() { _ = file.Close() }()
	if err := pinfetch.Download(ctx, m.client, p.URL, file, p.Size, digest, nil); err != nil {
		return 0, err
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return 0, err
	}
	return member(file, p.From)
}

// member answers the size of the member of that name in the archive.
func member(file io.Reader, name string) (int64, error) {
	compressed, err := gzip.NewReader(file)
	if err != nil {
		return 0, err
	}
	archive := tar.NewReader(compressed)
	for {
		header, err := archive.Next()
		if err != nil {
			return 0, fmt.Errorf("no %q in the archive: %w", name, err)
		}
		if strings.TrimPrefix(header.Name, "./") == name {
			return header.Size, nil
		}
	}
}

// maxDocument bounds a manifest, a signature or a release's description.
const maxDocument = 4 << 20

func (m makers) get(ctx context.Context, address string) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	if m.token != "" && strings.HasPrefix(address, m.github+"/") {
		request.Header.Set("Authorization", "Bearer "+m.token)
	}
	response, err := m.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("fetch %s: %w", address, err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetch %s: %s", address, response.Status)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, maxDocument+1))
	if err == nil && len(data) > maxDocument {
		err = errors.New("it is larger than a document of this kind")
	}
	if err != nil {
		return nil, fmt.Errorf("fetch %s: %w", address, err)
	}
	return data, nil
}
