// Package remotedevices holds the test vectors of the remote-devices
// spec. It is a Go module in the spec's folder so that the tests of an
// implementation in Go can take the vectors at a pinned version. It is
// for tests alone: no program embeds test data.
package remotedevices

import "embed"

// Vectors holds the files vectors/*.json, which vectors/README.md
// describes.
//
//go:embed vectors/*.json
var Vectors embed.FS
