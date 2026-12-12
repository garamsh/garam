package main

import (
	"context"
	"os/exec"
	"strings"
	"time"
)

// systemLocale is the locale name the computer is set to: the
// environment's where it holds one, else the one System Settings keeps,
// which an app started from the Dock does not get in its environment.
func systemLocale() string {
	if locale := envLocale(); locale != "" {
		return locale
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "defaults", "read", "-g", "AppleLocale").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
