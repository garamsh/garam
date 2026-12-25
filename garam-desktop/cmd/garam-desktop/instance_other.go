//go:build !linux

package main

// instanceRunning keeps the single instance to Linux, the one system
// whose package registers the app's addresses (ADR-0426).
func instanceRunning() (bus, running bool) { return false, false }
