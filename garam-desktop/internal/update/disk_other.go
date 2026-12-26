//go:build !linux

package update

import "github.com/garamsh/garam/lib/errorx"

// A release has an update for linux alone
// (tooling/update-manifest.mjs), so nothing is brought anywhere else.
var errSystem = errorx.New(errorx.KindUnimplemented, "garam updates itself on Linux alone")

func free(string) (uint64, error) { return 0, errSystem }

func full(error) bool { return false }

func lock(string) (func(), error) { return nil, errSystem }
