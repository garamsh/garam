//go:build !windows

package main

// The web view comes with the system, or with the package that installed
// the app.
func requireWebView() {}
