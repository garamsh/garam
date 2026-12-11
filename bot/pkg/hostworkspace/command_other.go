//go:build !linux

package hostworkspace

// Start refuses: the host sandbox runs on Linux alone.
func (s *Sandbox) Start(Command) (*Process, error) { return nil, supported() }
