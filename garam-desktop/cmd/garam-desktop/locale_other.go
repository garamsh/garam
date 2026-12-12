//go:build !darwin && !windows

package main

// systemLocale is the locale name the computer is set to.
func systemLocale() string { return envLocale() }
