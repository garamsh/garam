package holder

import (
	"errors"

	"golang.org/x/sys/windows"
)

// busy says whether err is of a file that another has open, which Windows
// lets nobody remove.
var busy = func(err error) bool { return errors.Is(err, windows.ERROR_SHARING_VIOLATION) }
