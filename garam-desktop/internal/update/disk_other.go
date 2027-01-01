//go:build !linux && !darwin

package update

import "github.com/garamsh/garam/lib/errorx"

// Nothing is brought to a folder on Windows: the Store updates the app
// there, and garam's Linux is a distribution of WSL.
var errSystem = errorx.New(errorx.KindUnimplemented, "garam brings nothing to a folder on this system")

func free(string) (uint64, error) { return 0, errSystem }

func full(error) bool { return false }

func lock(string) (func(), error) { return nil, errSystem }

func shared(string) (func(), error) { return nil, errSystem }

func held(error) bool { return false }
