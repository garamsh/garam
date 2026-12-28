//go:build darwin && cgo

package secretservice_test

import "testing"

// It keeps its values in the Keychain of whoever runs it, under
// references of its own that it forgets.
func TestKeychain(t *testing.T) { keyringSuite(t) }
