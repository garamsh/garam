//go:build !garam_remote

package main

// newRemoteUse makes nothing: remote use is not released, and only a
// build with the garam_remote tag has it.
func newRemoteUse(remoteGiven) remoteUse { return remoteUse{} }
