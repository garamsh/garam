//go:build !darwin && !windows

package thispc

import (
	"context"
	"errors"
	"net/netip"

	"github.com/garamsh/garam/garam-desktop/internal/bridge"
)

func besideRoutes() ([]netip.Prefix, error) { return nil, errors.ErrUnsupported }

// Memory reads nothing here yet.
func Memory(context.Context) (bridge.Memory, error) { return bridge.Memory{}, errors.ErrUnsupported }
