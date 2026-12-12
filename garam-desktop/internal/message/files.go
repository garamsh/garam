package message

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/errorx"
)

// checkFiles answers the files d carries, each named and typed, or
// ErrFiles. Only the owner's chat carries files, as the owner's page is
// the one that attaches them.
func checkFiles(d Draft) ([]Upload, error) {
	if len(d.Files) == 0 {
		return nil, nil
	}
	if d.Kind != KindChat || d.Sender != participant.OwnerID {
		return nil, errorx.Wrap(ErrFiles, "only the owner's chat carries files")
	}
	if len(d.Files) > MaxFiles {
		return nil, errorx.Wrap(ErrFiles, fmt.Sprintf("%d files", len(d.Files)))
	}
	all := make([]Upload, 0, len(d.Files))
	total := 0
	for _, f := range d.Files {
		name := strings.TrimSpace(f.Name)
		switch {
		case name == "" || utf8.RuneCountInString(name) > MaxFileName || strings.ContainsAny(name, "/\\") || hasControl(name):
			return nil, errorx.Wrap(ErrFiles, fmt.Sprintf("the file name %q", f.Name))
		case len(f.Data) > MaxFileBytes:
			return nil, errorx.Wrap(ErrFiles, fmt.Sprintf("%q is larger than %d bytes", name, MaxFileBytes))
		}
		total += len(f.Data)
		if total > MaxFilesSize {
			return nil, errorx.Wrap(ErrFiles, fmt.Sprintf("the files are larger than %d bytes", MaxFilesSize))
		}
		kind := strings.TrimSpace(f.Type)
		if kind == "" {
			kind = DefaultFileType
		}
		all = append(all, Upload{Name: name, Type: kind, Data: f.Data})
	}
	return all, nil
}

// hasControl says whether name holds a control character, a newline or
// a NUL among them.
func hasControl(name string) bool {
	return strings.IndexFunc(name, unicode.IsControl) >= 0
}
