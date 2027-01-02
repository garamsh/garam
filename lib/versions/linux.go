package versions

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
)

// The names of the list of a release's arm64 programs for garam's Linux,
// and of its signatures, among the release's files (ADR-0501).
const (
	ProgramsName          = "linux-programs.json"
	ProgramsSignatureName = ProgramsName + ".sig"
)

// ProgramsList is the names of the list of a release's programs for
// architecture, and of its signatures. That of arm64 is ProgramsName
// (ADR-0507).
func ProgramsList(architecture string) (list, signatures string) {
	list = ProgramsName
	if architecture == "amd64" {
		list = "linux-programs-amd64.json"
	}
	return list, list + ".sig"
}

const programsProduct = "garam-linux-programs"

// largestImage is the largest image of the programs that is taken.
const largestImage = 1 << 30

// Programs is what a release's signed linux-programs.json says of the
// image of garam's programs that garam's Linux runs them from
// (ADR-0501). packaging/linux-system/programs.sh, which makes it, writes
// its members. One added later is passed over.
type Programs struct {
	Product      string `json:"product"`
	Architecture string `json:"architecture"`
	Version      string `json:"version"`
	// Image is the file: a read-only file system with its dm-verity
	// hashes after it.
	Image Archive `json:"image"`
	// RootHash is the root of those hashes, and HashOffset where they
	// begin in the file.
	RootHash   string `json:"rootHash"`
	HashOffset int64  `json:"hashOffset"`
}

// ProgramsImage is the name of the image of a version's programs.
func ProgramsImage(version, architecture string) string {
	return "garam-" + version + "-linux-" + architecture + "-programs.img"
}

// ParsePrograms reads a linux-programs.json and refuses one that is not
// of the version and architecture asked for. It says nothing of who
// wrote it.
func ParsePrograms(raw []byte, version, architecture string) (Programs, error) {
	var p Programs
	if err := json.Unmarshal(raw, &p); err != nil {
		return Programs{}, fmt.Errorf("%w: %w", ErrManifest, err)
	}
	if err := p.hold(version, architecture); err != nil {
		return Programs{}, fmt.Errorf("%w: %w", ErrManifest, err)
	}
	return p, nil
}

func (p Programs) hold(version, architecture string) error {
	switch {
	case p.Product != programsProduct:
		return fmt.Errorf("the product is %q", p.Product)
	case !Valid(version) || p.Version != version:
		return fmt.Errorf("the version is %q and not %q", p.Version, version)
	case p.Architecture != architecture:
		return fmt.Errorf("it is for %q", p.Architecture)
	case p.Image.Name != ProgramsImage(version, architecture):
		return fmt.Errorf("%q is no name of its image", p.Image.Name)
	case p.Image.Size < 1 || p.Image.Size > largestImage || !sha256Hex.MatchString(p.Image.SHA256):
		return fmt.Errorf("the image has no size or no SHA-256")
	case !sha256Hex.MatchString(p.RootHash):
		return fmt.Errorf("the image has no root hash")
	case p.HashOffset < 4096 || p.HashOffset%4096 != 0 || p.HashOffset >= p.Image.Size:
		return fmt.Errorf("its hashes do not begin at %d", p.HashOffset)
	}
	return nil
}

// CheckImage reads the image and answers where it is not the listed one.
func (p Programs) CheckImage(image io.Reader) error {
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(image, p.Image.Size+1))
	if err != nil {
		return fmt.Errorf("read %s: %w", p.Image.Name, err)
	}
	if n != p.Image.Size || hex.EncodeToString(h.Sum(nil)) != p.Image.SHA256 {
		return fmt.Errorf("%w: %s is not the listed image", ErrManifest, p.Image.Name)
	}
	return nil
}

// KernelWords is what the holder adds to the signed command line of
// garam's Linux, which opens the image by this root hash and no other.
func (p Programs) KernelWords() string {
	return fmt.Sprintf("garam.programs=%s garam.programsoffset=%d", p.RootHash, p.HashOffset)
}
