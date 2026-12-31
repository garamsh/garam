//go:build !linux

package pcaddress

import "net/netip"

// besideRoutes are none where no Bot works on the machine itself.
func besideRoutes() ([]netip.Prefix, error) { return nil, nil }
