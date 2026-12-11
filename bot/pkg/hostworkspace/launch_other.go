//go:build !linux

package hostworkspace

import (
	"errors"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// supported reports whether the host can run the sandbox: only Linux can (ADR 0220 leaves macOS
// and Windows open).
func supported() error {
	return errors.New("hostworkspace: the host sandbox runs on Linux alone")
}

func (p *Provider) launch(v1alpha1.Name, v1alpha1.Spec) (*process, error) {
	return nil, supported()
}
