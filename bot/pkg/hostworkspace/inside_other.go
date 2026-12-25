//go:build !linux

package hostworkspace

// The daemon keeps workspaces on Linux alone, where the mounts are read.
func systemMountPoints() ([]string, error) { return nil, nil }
