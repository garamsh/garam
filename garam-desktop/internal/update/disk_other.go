//go:build !linux && !darwin && !windows

package update

import (
	"os"

	"github.com/garamsh/garam/lib/errorx"
)

// Nothing is brought to a folder on another system.
var errSystem = errorx.New(errorx.KindUnimplemented, "garam brings nothing to a folder on this system")

func free(string) (uint64, error) { return 0, errSystem }

func full(error) bool { return false }

func lock(string) (func(), error) { return nil, errSystem }

func shared(string) (func(), error) { return nil, errSystem }

func held(error) bool { return false }

func syncDir(string) error { return errSystem }

func openUnchanging(string) (*os.File, error) { return nil, errSystem }
