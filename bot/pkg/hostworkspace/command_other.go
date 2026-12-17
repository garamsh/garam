//go:build !linux

package hostworkspace

import (
	"io"
	"time"
)

// run refuses: the host sandbox runs on Linux alone.
func (s *Sandbox) run([]string, io.Writer, time.Duration) (int, error) { return 0, supported() }
