//go:build !linux

package hostworkspace

import "net"

// CallerBot answers false: the host sandbox runs on Linux alone.
func (p *Provider) CallerBot(net.Conn) (string, bool) { return "", false }
