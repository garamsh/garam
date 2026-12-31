//go:build !linux

package runleft

func adopt() (bool, error) { return false, nil }
