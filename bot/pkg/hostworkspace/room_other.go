//go:build !linux

package hostworkspace

import (
	"context"
	"errors"
)

// Serve serves nothing where the wait for room is not built.
func (r *Room) Serve(context.Context, string) error { return errors.ErrUnsupported }
