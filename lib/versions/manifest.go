package versions

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"runtime"
	"time"

	"github.com/garamsh/garam/lib/errorx"
)

// ErrManifest is an `update.json` that is none, or is of another
// product or another machine.
var ErrManifest = errorx.New(errorx.KindInvalidArgument, "it is no update.json of garam for this machine")

const product = "garam"

// Manifest is what an `update.json` says of a version.
// tooling/update-manifest.mjs, which makes it, is authoritative for its
// members. One added later is passed over.
type Manifest struct {
	Product      string `json:"product"`
	System       string `json:"system"`
	Architecture string `json:"architecture"`
	Version      string `json:"version"`
	// Date is the release's commit time. It proves nothing of what is
	// newest.
	Date time.Time `json:"date"`
	// Follows is the oldest version this one may be started after.
	Follows string `json:"follows"`
	// SystemPart is the number of the package's system part it needs.
	SystemPart int `json:"systemPart"`
	// RunnerProtocols are those its daemon speaks.
	RunnerProtocols struct {
		Oldest int `json:"oldest"`
		Newest int `json:"newest"`
	} `json:"runnerProtocols"`
	// Data are the forms the app and the daemon keep their data in.
	Data struct {
		App    Form `json:"app"`
		Daemon Form `json:"daemon"`
	} `json:"data"`
	// Urgent is why a person is asked not to wait, and "" where they are
	// not.
	Urgent  string  `json:"urgent"`
	Archive Archive `json:"archive"`
	Files   []File  `json:"files"`
}

// Form is a form data is kept in: the one written, and the oldest whose
// readers still read it.
type Form struct {
	OldestReader int `json:"oldestReader"`
	Writes       int `json:"writes"`
}

// ReadBy says whether a program that writes the form f reads data of
// the form d.
func (d Form) ReadBy(f Form) bool { return d.OldestReader <= f.Writes }

// Archive is the file the version is downloaded as.
type Archive struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// File is one program of the version.
type File struct {
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	Mode   string `json:"mode"`
	SHA256 string `json:"sha256"`
}

var sha256Hex = regexp.MustCompile(`^[0-9a-f]{64}$`)

// ParseManifest reads an `update.json` and refuses one that is not
// garam's for this machine. It says nothing of who wrote it.
func ParseManifest(raw []byte) (Manifest, error) {
	var m Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return Manifest{}, fmt.Errorf("%w: %w", ErrManifest, err)
	}
	if err := m.hold(); err != nil {
		return Manifest{}, fmt.Errorf("%w: %w", ErrManifest, err)
	}
	return m, nil
}

func (m Manifest) hold() error {
	switch {
	case m.Product != product:
		return fmt.Errorf("the product is %q", m.Product)
	case m.System != runtime.GOOS || m.Architecture != runtime.GOARCH:
		return fmt.Errorf("it is for %s on %s", m.System, m.Architecture)
	case !Valid(m.Version):
		return fmt.Errorf("the version is %q", m.Version)
	case !Valid(m.Follows) || Compare(m.Follows, m.Version) >= 0:
		return fmt.Errorf("the version to follow is %q", m.Follows)
	case m.SystemPart < 1:
		return fmt.Errorf("the system part is %d", m.SystemPart)
	case m.RunnerProtocols.Oldest < 1 || m.RunnerProtocols.Oldest > m.RunnerProtocols.Newest:
		return fmt.Errorf("the runner protocols are %d to %d", m.RunnerProtocols.Oldest, m.RunnerProtocols.Newest)
	}
	for _, d := range []Form{m.Data.App, m.Data.Daemon} {
		if d.OldestReader < 1 || d.OldestReader > d.Writes {
			return fmt.Errorf("a data form is read from %d and written as %d", d.OldestReader, d.Writes)
		}
	}
	listed := map[string]bool{}
	for _, f := range m.Files {
		switch {
		case f.Path != filepath.Base(f.Path) || f.Path == "." || f.Path == ".." || f.Path == ManifestName || f.Path == SignatureName:
			return fmt.Errorf("%q is no name of a program", f.Path)
		case listed[f.Path]:
			return fmt.Errorf("%s is listed twice", f.Path)
		case f.Size < 1 || !sha256Hex.MatchString(f.SHA256):
			return fmt.Errorf("%s has no size or no SHA-256", f.Path)
		}
		listed[f.Path] = true
	}
	for _, name := range []string{App, Daemon, Gateway, ClaudeAdapter, ACPAdapter} {
		if !listed[name] {
			return fmt.Errorf("it lists no %s", name)
		}
	}
	return nil
}
