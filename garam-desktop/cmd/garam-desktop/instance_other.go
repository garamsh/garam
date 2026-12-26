//go:build !linux

package main

import "github.com/garamsh/garam/garam-desktop/internal/app"

// claimInstance keeps the single instance to Linux, the one system whose
// package registers the app's addresses (ADR-0426).
func claimInstance(*app.Links, []string, bool) (handed bool, err error) { return false, nil }

func followInstance(*app.Links) {}

func sayNotAnswering(string) {}
