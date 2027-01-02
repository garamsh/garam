// Package engines fetches the engines the daemon runs where its PC has
// none of its own, as in garam's Linux on a Mac (garam ADR-0502).
//
// No file of an engine is garam's. engines.json names each engine's
// version and, for each architecture, the files its maker publishes with
// their sizes and digests; cmd/engine-list writes it and this program is
// built with it. A file is taken from its maker's address as it is, and
// nothing of one that does not match the list is ever run.
package engines

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/garamsh/garam/bot/pkg/pinfetch"
)

//go:embed engines.json
var embedded []byte

// The ways a Piece's file is put into an engine's folder.
const (
	// UnpackFile keeps the file as it is.
	UnpackFile = "file"
	// UnpackZstd decompresses the file into one file.
	UnpackZstd = "zstd"
	// UnpackTarGz takes From out of the archive.
	UnpackTarGz = "tar.gz"
)

// List is the content of engines.json.
type List struct {
	Engines []Engine `json:"engines"`
}

// Engine is one engine at the one version this release of garam fetches.
type Engine struct {
	// Name is the harness's name, such as "claude-code", and the engine's
	// folder.
	Name string `json:"name"`
	// Version is the maker's, and the folder below the engine's.
	Version string `json:"version"`
	// Maker, License and Terms are what a person is shown before they ask
	// for the engine. Terms is the address of what its use is under.
	Maker   string `json:"maker"`
	License string `json:"license"`
	Terms   string `json:"terms"`
	// Programs are the commands the engine gives, each the path of its
	// file in the version's folder.
	Programs map[string]string `json:"programs"`
	// RunsWith names, for a program that is a script, the file in the
	// version's folder that runs it. That file is no command of the
	// engine's and is on no PATH.
	RunsWith map[string]string `json:"runsWith,omitempty"`
	// Platforms are the files to fetch, by GOARCH, all of them for Linux.
	Platforms map[string][]Piece `json:"platforms"`
}

// Piece is one file of an engine.
type Piece struct {
	// URL is the maker's address of the file.
	URL string `json:"url"`
	// Size and Digest are the file's as it is fetched.
	Size   int64  `json:"size"`
	Digest string `json:"digest"`
	// Unpack is UnpackFile, UnpackZstd or UnpackTarGz.
	Unpack string `json:"unpack"`
	// From, for UnpackTarGz alone, is the member of the archive that is
	// taken, or with a trailing slash the folder whose files all are.
	From string `json:"from,omitempty"`
	// To is the path in the version's folder the file is put at, or with
	// a trailing slash, as From has one, the folder.
	To string `json:"to"`
	// UnpackedSize is the bytes UnpackZstd and UnpackTarGz write.
	UnpackedSize int64 `json:"unpackedSize,omitempty"`
	// UnpackedDigest is the digest of the file UnpackZstd writes.
	UnpackedDigest string `json:"unpackedDigest,omitempty"`
}

// Download is the bytes that are fetched for the engine on arch.
func (e Engine) Download(arch string) int64 {
	var total int64
	for _, p := range e.Platforms[arch] {
		total += p.Size
	}
	return total
}

// Disk is the most room fetching the engine for arch takes: the files as
// they are fetched and what they are unpacked to.
func (e Engine) Disk(arch string) int64 {
	total := e.Download(arch)
	for _, p := range e.Platforms[arch] {
		total += p.UnpackedSize
		if p.Unpack == UnpackFile {
			// The file and its copy are there together.
			total += p.Size
		}
	}
	return total
}

var (
	namePattern    = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)
	versionPattern = regexp.MustCompile(`^[0-9][0-9A-Za-z.+-]{0,63}$`)
	folderPattern  = regexp.MustCompile(`^[0-9][0-9A-Za-z.+-]{0,63}-[0-9a-f]{12}$`)
)

// maxPiece bounds what a list may say one file is or unpacks to.
const maxPiece = 2 << 30

// folder is the name of the folder that holds the engine as listed for
// arch: its version and a short digest of its files, so that files that
// change under one version are put beside the ones a Bot may be running.
func (e Engine) folder(arch string) string {
	pieces, err := json.Marshal(e.Platforms[arch])
	if err != nil {
		panic(err) // strings and numbers
	}
	sum := sha256.Sum256(pieces)
	return e.Version + "-" + hex.EncodeToString(sum[:6])
}

// Embedded is the list this program was built with.
func Embedded() (List, error) { return Parse(embedded) }

// Parse reads a list strictly: a list it answers names every file with a
// size and a digest and keeps every path inside its version's folder.
func Parse(data []byte) (List, error) {
	var list List
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&list); err != nil {
		return List{}, fmt.Errorf("read the list of engines: %w", err)
	}
	if decoder.More() {
		return List{}, errors.New("read the list of engines: more than one document")
	}
	var names []string
	for _, e := range list.Engines {
		if err := e.check(); err != nil {
			return List{}, fmt.Errorf("the engine %q of the list: %w", e.Name, err)
		}
		if slices.Contains(names, e.Name) {
			return List{}, fmt.Errorf("the engine %q is listed twice", e.Name)
		}
		names = append(names, e.Name)
	}
	return list, nil
}

func (e Engine) check() error {
	switch {
	case !namePattern.MatchString(e.Name):
		return errors.New("its name is not a folder's")
	case !versionPattern.MatchString(e.Version):
		return fmt.Errorf("its version %q is not a folder's", e.Version)
	case e.Maker == "" || e.License == "" || !strings.HasPrefix(e.Terms, "https://"):
		return errors.New("it names no maker, licence or terms")
	case len(e.Programs) == 0 || len(e.Platforms) == 0:
		return errors.New("it gives no program or no platform")
	}
	for name, path := range e.Programs {
		if _, err := pinfetch.Inside(path); err != nil || !namePattern.MatchString(name) {
			return fmt.Errorf("the program %q at %q", name, path)
		}
	}
	for program, path := range e.RunsWith {
		if _, err := pinfetch.Inside(path); err != nil || e.Programs[program] == "" {
			return fmt.Errorf("%q is run with %q", program, path)
		}
	}
	for arch, pieces := range e.Platforms {
		if len(pieces) == 0 {
			return fmt.Errorf("%s has no file", arch)
		}
		for _, p := range pieces {
			if err := p.check(); err != nil {
				return fmt.Errorf("%s: %s: %w", arch, p.URL, err)
			}
		}
	}
	return nil
}

func (p Piece) check() error {
	if address, err := url.Parse(p.URL); err != nil || address.Scheme != "https" || address.Host == "" || address.User != nil {
		return errors.New("no https address")
	}
	if p.Size <= 0 || p.Size > maxPiece {
		return errors.New("no size")
	}
	if _, err := pinfetch.ParseDigest(p.Digest); err != nil {
		return err
	}
	if _, err := pinfetch.Inside(p.To); err != nil {
		return err
	}
	unpacked := p.UnpackedSize > 0 && p.UnpackedSize <= maxPiece
	switch p.Unpack {
	case UnpackFile:
		if p.From != "" || p.UnpackedSize != 0 || p.UnpackedDigest != "" || strings.HasSuffix(p.To, "/") {
			return errors.New("a file kept as it is has only a destination")
		}
	case UnpackZstd:
		if _, err := pinfetch.ParseDigest(p.UnpackedDigest); err != nil || !unpacked || p.From != "" || strings.HasSuffix(p.To, "/") {
			return errors.New("a compressed file has the size and digest of what it holds, and one destination")
		}
	case UnpackTarGz:
		if _, err := pinfetch.Inside(p.From); err != nil || !unpacked || p.UnpackedDigest != "" ||
			strings.HasSuffix(p.From, "/") != strings.HasSuffix(p.To, "/") {
			return errors.New("an archive names what is taken from it, how large that is, and where it goes")
		}
	default:
		return fmt.Errorf("unknown unpack %q", p.Unpack)
	}
	return nil
}
