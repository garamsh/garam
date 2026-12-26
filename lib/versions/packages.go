package versions

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/garamsh/garam/lib/errorx"
)

// PackagesName is the file of a release that lists its packages, and
// PackagesSignatureName its signature. No package can hold its own
// hash, so it is a file beside `update.json`.
const (
	PackagesName          = "packages.json"
	PackagesSignatureName = "packages.json.sig"
)

// ErrPackages is a `packages.json` that is none, or is of another
// product or another machine.
var ErrPackages = errorx.New(errorx.KindInvalidArgument, "it is no packages.json of garam for this machine")

// The formats a package of garam comes in.
const (
	Deb  = "deb"
	RPM  = "rpm"
	Arch = "arch"
)

// maxPackage bounds what root copies of one package.
const maxPackage = 1 << 30

// Packages is what a `packages.json` says of a release's packages.
// tooling/update-manifest.mjs, which makes it, is authoritative for its
// members. One added later is passed over.
type Packages struct {
	Product      string    `json:"product"`
	System       string    `json:"system"`
	Architecture string    `json:"architecture"`
	Version      string    `json:"version"`
	Packages     []Package `json:"packages"`
}

// Package is one package file of a release.
type Package struct {
	Format string `json:"format"`
	Archive
}

// ParsePackages reads a `packages.json` and refuses one that is not
// garam's for this machine. It says nothing of who wrote it.
func ParsePackages(raw []byte) (Packages, error) {
	var p Packages
	err := json.Unmarshal(raw, &p)
	if err == nil {
		err = p.hold()
	}
	if err != nil {
		return Packages{}, fmt.Errorf("%w: %w", ErrPackages, err)
	}
	return p, nil
}

func (p Packages) hold() error {
	switch {
	case p.Product != product:
		return fmt.Errorf("the product is %q", p.Product)
	case p.System != runtime.GOOS || p.Architecture != runtime.GOARCH:
		return fmt.Errorf("it is for %s on %s", p.System, p.Architecture)
	case !Valid(p.Version):
		return fmt.Errorf("the version is %q", p.Version)
	case len(p.Packages) == 0:
		return errors.New("it lists no package")
	}
	listed := map[string]bool{}
	for _, one := range p.Packages {
		switch {
		case !slices.Contains([]string{Deb, RPM, Arch}, one.Format):
			return fmt.Errorf("a package's format is %q", one.Format)
		case listed[one.Format]:
			return fmt.Errorf("it lists two packages of the format %s", one.Format)
		case one.Name != filepath.Base(one.Name) || strings.HasPrefix(one.Name, "."):
			return fmt.Errorf("%q is no name of a package", one.Name)
		case one.Size < 1 || one.Size > maxPackage || !sha256Hex.MatchString(one.SHA256):
			return fmt.Errorf("%s has no size or no SHA-256", one.Name)
		}
		listed[one.Format] = true
	}
	return nil
}

// Of answers the package of a format.
func (p Packages) Of(format string) (Package, error) {
	for _, one := range p.Packages {
		if one.Format == format {
			return one, nil
		}
	}
	return Package{}, fmt.Errorf("%w: it lists none of the format %q", ErrPackages, format)
}

// Handed is what an app hands root's helper ahead of a package's bytes:
// the `packages.json` as it was signed. Root opens no file that the app
// names.
type Handed struct {
	Statement  []byte `json:"statement"`
	Signatures []byte `json:"signatures"`
}

// Write puts h down as one line.
func (h Handed) Write(w io.Writer) error { return json.NewEncoder(w).Encode(h) }

// ReadHanded reads that line, and answers the reader of what follows
// it.
func ReadHanded(r io.Reader) (Handed, io.Reader, error) {
	// Each of the two is as large as maxManifest, in base64.
	all := bufio.NewReader(r)
	var line []byte
	for {
		part, err := all.ReadSlice('\n')
		line = append(line, part...)
		if err == nil {
			break
		}
		if !errors.Is(err, bufio.ErrBufferFull) {
			return Handed{}, nil, fmt.Errorf("%w: what was handed ends early: %w", ErrPackages, err)
		}
		if len(line) > 3*maxManifest {
			return Handed{}, nil, fmt.Errorf("%w: what was handed is too long", ErrPackages)
		}
	}
	var h Handed
	if err := json.Unmarshal(line, &h); err != nil {
		return Handed{}, nil, fmt.Errorf("%w: %w", ErrPackages, err)
	}
	return h, all, nil
}
