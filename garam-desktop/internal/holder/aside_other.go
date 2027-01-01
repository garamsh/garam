//go:build !unix

package holder

import "io/fs"

// room is the size of a file: garam's Linux is held on a Mac alone.
func room(info fs.FileInfo) int64 { return info.Size() }
