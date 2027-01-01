//go:build !unix

package engineprograms

import "io/fs"

// personsAlone is false where a file names no owning account: no
// workspace is given a file of a home there.
func personsAlone(fs.FileInfo) bool { return false }

// personsFolder is false there too.
func personsFolder(fs.FileInfo) bool { return false }
