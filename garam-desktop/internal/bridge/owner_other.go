//go:build !unix

package bridge

import "io/fs"

func owner(fs.FileInfo) (int, bool) { return 0, false }
