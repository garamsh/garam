//go:build !linux

package hostworkspace

// sweepCopies does nothing where no copy is made.
func (p *Provider) sweepCopies() {}
