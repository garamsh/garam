//go:build !linux && !darwin

package main

import "context"

// screenLocked says locked where the app cannot tell: remote use is not
// offered there.
func screenLocked(context.Context) bool { return true }
