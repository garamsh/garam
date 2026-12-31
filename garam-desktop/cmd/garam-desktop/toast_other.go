//go:build !windows

package main

// Only Windows starts a class for a press on a notification.
func nameToastActivator(string) {}
