//go:build !darwin || !cgo

package main

import "context"

// thisMac is false: this system holds no Linux of garam's.
func thisMac(context.Context) (mac, bool, error) { return mac{}, false, nil }
