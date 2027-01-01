package update

import (
	"bytes"
	_ "embed"
)

// packagesKey is a copy of packaging/packages-key.asc, which a test
// holds it to.
//
//go:embed packages-key.asc
var packagesKey []byte

// PackagesKey is the public half of the packages key as it is in the
// program, whose signature covers it. A file beside the program is not
// checked as it is read.
func PackagesKey() []byte { return bytes.Clone(packagesKey) }
