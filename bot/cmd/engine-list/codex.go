package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/garamsh/garam/bot/internal/engines"
	"github.com/garamsh/garam/bot/pkg/pinfetch"
)

// The names by which the versions of the two other parts of Codex's engine
// are passed around; Codex's own is the engine's.
const (
	codexACPKey = "codex-acp"
	nodeKey     = "node"
)

// codexPlatforms are the names a GOARCH's builds have: Codex's, which is
// linked statically, and Node's.
var codexPlatforms = map[string]struct{ codex, node string }{
	"arm64": {"aarch64-unknown-linux-musl", "linux-arm64"},
	"amd64": {"x86_64-unknown-linux-musl", "linux-x64"},
}

// keepCodexParts reads from a listed Codex engine the versions of the
// parts that have their own, which its files' addresses name.
func keepCodexParts(e engines.Engine, versions map[string]string) {
	for _, pieces := range e.Platforms {
		for _, p := range pieces {
			var key, version string
			switch p.To {
			case "node":
				_, rest, _ := strings.Cut(p.URL, "/node-v")
				version, _, _ = strings.Cut(rest, "-")
				key = nodeKey
			case "codex-acp.mjs":
				version = strings.TrimSuffix(p.URL[strings.LastIndex(p.URL, "-")+1:], ".tgz")
				key = codexACPKey
			default:
				continue
			}
			if versions[key] == "" {
				versions[key] = version
			}
		}
	}
}

// codeModeHost is the program Codex runs a model's tools in, which it
// looks for beside itself.
const codeModeHost = "codex-code-mode-host"

// codex makes Codex's engine: Codex itself, the program it runs tools in,
// the codex-acp that speaks ACP for it, and the Node that runs codex-acp. codex-acp's package is one
// script with its dependencies in it; the one it does not hold, Codex, is
// the first part, which the daemon's adapter names to it.
func (m makers) codex(ctx context.Context, work, version, acp, node string) (engines.Engine, error) {
	e := engines.Engine{
		Name: "codex", Version: version,
		Maker:     "OpenAI (Codex), Agent Client Protocol (codex-acp), OpenJS Foundation (Node.js)",
		License:   "Apache-2.0 (Codex, codex-acp), MIT (Node.js)",
		Terms:     "https://github.com/openai/codex/blob/rust-v" + version + "/LICENSE",
		Programs:  map[string]string{"codex": "codex", codeModeHost: codeModeHost, "codex-acp": "codex-acp.mjs"},
		RunsWith:  map[string]string{"codex-acp": "node"},
		Platforms: map[string][]engines.Piece{},
	}
	script, err := m.codexACP(ctx, work, acp, version)
	if err != nil {
		return engines.Engine{}, fmt.Errorf("codex-acp: %w", err)
	}
	body, err := m.get(ctx, m.github+"/repos/openai/codex/releases/tags/rust-v"+version)
	if err != nil {
		return engines.Engine{}, err
	}
	var held release
	if err := json.Unmarshal(body, &held); err != nil {
		return engines.Engine{}, err
	}
	sums, err := m.nodeSums(ctx, node)
	if err != nil {
		return engines.Engine{}, fmt.Errorf("node: %w", err)
	}
	for arch, platform := range codexPlatforms {
		codex, err := m.releasePiece(ctx, work, held, "codex-"+platform.codex, "codex")
		if err != nil {
			return engines.Engine{}, err
		}
		host, err := m.releasePiece(ctx, work, held, codeModeHost+"-"+platform.codex, codeModeHost)
		if err != nil {
			return engines.Engine{}, err
		}
		runtime, err := m.nodePiece(ctx, work, node, platform.node, sums)
		if err != nil {
			return engines.Engine{}, fmt.Errorf("node: %w", err)
		}
		e.Platforms[arch] = []engines.Piece{codex, host, script, runtime}
	}
	return e, nil
}

// releasePiece is the program name.tar.gz of a release holds, placed as to.
func (m makers) releasePiece(ctx context.Context, work string, held release, name, to string) (engines.Piece, error) {
	for _, asset := range held.Assets {
		if asset.Name != name+".tar.gz" {
			continue
		}
		piece := engines.Piece{
			URL: asset.URL, Size: asset.Size, Digest: asset.Digest,
			Unpack: engines.UnpackTarGz, From: name, To: to,
		}
		size, err := m.memberSize(ctx, work, piece)
		if err != nil {
			return engines.Piece{}, fmt.Errorf("%s: %w", name, err)
		}
		piece.UnpackedSize = size
		return piece, nil
	}
	return engines.Piece{}, fmt.Errorf("the release has no %s.tar.gz", name)
}

// maxFetched bounds a file whose size its maker does not publish.
const maxFetched = 1 << 30

// sized fetches the file at address, which must match digest, and answers
// it, open at its start, with its size.
func (m makers) sized(ctx context.Context, work, address, digest string) (*os.File, int64, error) {
	want, err := pinfetch.ParseDigest(digest)
	if err != nil {
		return nil, 0, err
	}
	file, err := os.Create(filepath.Join(work, "sized"))
	if err != nil {
		return nil, 0, err
	}
	var size int64
	err = pinfetch.Download(ctx, m.client, address, file, maxFetched, want, nil)
	if err == nil {
		size, err = file.Seek(0, io.SeekCurrent)
	}
	if err == nil {
		_, err = file.Seek(0, io.SeekStart)
	}
	if err != nil {
		_ = file.Close()
		return nil, 0, err
	}
	return file, size, nil
}

// codexACP is the script of a version of codex-acp, from the package the
// npm registry names with its SHA-512, which is the one a lockfile pins,
// and signs.
// The version of Codex it was made for has to be the one listed with it.
func (m makers) codexACP(ctx context.Context, work, version, codex string) (engines.Piece, error) {
	body, err := m.get(ctx, m.npm+"/"+codexACPPackage+"/"+version)
	if err != nil {
		return engines.Piece{}, err
	}
	var held struct {
		Version      string            `json:"version"`
		Dependencies map[string]string `json:"dependencies"`
		Dist         struct {
			Tarball    string         `json:"tarball"`
			Integrity  string         `json:"integrity"`
			Signatures []npmSignature `json:"signatures"`
		} `json:"dist"`
	}
	if err := json.Unmarshal(body, &held); err != nil {
		return engines.Piece{}, err
	}
	if held.Version != version {
		return engines.Piece{}, fmt.Errorf("the registry answers %q for %s", held.Version, version)
	}
	if !sameMinor(held.Dependencies["@openai/codex"], codex) {
		return engines.Piece{}, fmt.Errorf("it is made for Codex %q, not for %s", held.Dependencies["@openai/codex"], codex)
	}
	// The name and version are the ones asked for, not what the answer says.
	signedText := codexACPPackage + "@" + version + ":" + held.Dist.Integrity
	if err := m.npmSigned(signedText, held.Dist.Signatures); err != nil {
		return engines.Piece{}, err
	}
	encoded, ok := strings.CutPrefix(held.Dist.Integrity, "sha512-")
	sum, err := base64.StdEncoding.DecodeString(encoded)
	if !ok || err != nil {
		return engines.Piece{}, errors.New("the registry names no SHA-512 of it")
	}
	piece := engines.Piece{
		URL: held.Dist.Tarball, Digest: "sha512:" + hex.EncodeToString(sum),
		Unpack: engines.UnpackTarGz, From: "package/dist/index.js", To: "codex-acp.mjs",
	}
	file, size, err := m.sized(ctx, work, piece.URL, piece.Digest)
	if err != nil {
		return engines.Piece{}, err
	}
	defer func() { _ = file.Close() }()
	piece.Size = size
	piece.UnpackedSize, err = member(file, piece.From)
	return piece, err
}

const codexACPPackage = "@agentclientprotocol/codex-acp"

type npmSignature struct {
	KeyID string `json:"keyid"`
	Sig   string `json:"sig"`
}

// npmSigned checks that the registry's key signed text.
func (m makers) npmSigned(text string, signatures []npmSignature) error {
	der, err := base64.StdEncoding.DecodeString(m.npmKey)
	if err != nil {
		return err
	}
	parsed, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return err
	}
	key, ok := parsed.(*ecdsa.PublicKey)
	if !ok {
		return errors.New("the registry's key is not an ECDSA one")
	}
	sum := sha256.Sum256([]byte(text))
	for _, s := range signatures {
		if signature, err := base64.StdEncoding.DecodeString(s.Sig); err == nil &&
			s.KeyID == m.npmKeyID && ecdsa.VerifyASN1(key, sum[:], signature) {
			return nil
		}
	}
	return fmt.Errorf("%w: the registry's key signed no such package", pinfetch.ErrUnverified)
}

// sameMinor reports whether version is one that constraint, a "^0.x.y" of
// npm's, admits: of the same minor and no earlier.
func sameMinor(constraint, version string) bool {
	var major, minor, patch, wantMinor, wantPatch int
	if _, err := fmt.Sscanf(constraint, "^0.%d.%d", &wantMinor, &wantPatch); err != nil {
		return false
	}
	if _, err := fmt.Sscanf(version, "%d.%d.%d", &major, &minor, &patch); err != nil {
		return false
	}
	return major == 0 && minor == wantMinor && patch >= wantPatch
}

// nodeSums are the SHA-256 digests of a version of Node's files, by name,
// from the list its releaser signed.
func (m makers) nodeSums(ctx context.Context, version string) (map[string]string, error) {
	address := m.node + "/v" + version + "/SHASUMS256.txt"
	body, err := m.get(ctx, address)
	if err != nil {
		return nil, err
	}
	signature, err := m.get(ctx, address+".sig")
	if err != nil {
		return nil, err
	}
	if err := signed(m.nodeKeys, m.nodeFingerprints, body, signature); err != nil {
		return nil, fmt.Errorf("%s: %w", address, err)
	}
	sums := map[string]string{}
	for line := range strings.Lines(string(body)) {
		if fields := strings.Fields(line); len(fields) == 2 {
			sums[fields[1]] = "sha256:" + fields[0]
		}
	}
	return sums, nil
}

// nodePiece is the node program of a version for a platform. The names
// signed carry the version, so a list of another version has none of them.
func (m makers) nodePiece(ctx context.Context, work, version, platform string, sums map[string]string) (engines.Piece, error) {
	folder := "node-v" + version + "-" + platform
	digest := sums[folder+".tar.gz"]
	if digest == "" {
		return engines.Piece{}, fmt.Errorf("%w: the signed list names no %s.tar.gz", pinfetch.ErrUnverified, folder)
	}
	piece := engines.Piece{
		URL: m.node + "/v" + version + "/" + folder + ".tar.gz", Digest: digest,
		Unpack: engines.UnpackTarGz, From: folder + "/bin/node", To: "node",
	}
	file, size, err := m.sized(ctx, work, piece.URL, piece.Digest)
	if err != nil {
		return engines.Piece{}, err
	}
	defer func() { _ = file.Close() }()
	piece.Size = size
	piece.UnpackedSize, err = member(file, piece.From)
	return piece, err
}
