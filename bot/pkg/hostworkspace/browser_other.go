//go:build !linux

package hostworkspace

import "io"

// Browser is the browser sandbox, which runs on Linux alone.
type Browser struct{}

// StartBrowser refuses: the host sandbox runs on Linux alone.
func (s *Sandbox) StartBrowser(BrowserSpec) (*Browser, error) { return nil, supported() }

func (*Browser) Read([]byte) (int, error)  { return 0, io.EOF }
func (*Browser) Write([]byte) (int, error) { return 0, io.EOF }
func (*Browser) Done() <-chan struct{}     { return nil }
func (*Browser) Err() error                { return nil }
func (*Browser) Close() error              { return nil }
