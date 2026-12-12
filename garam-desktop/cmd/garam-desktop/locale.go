package main

import "os"

// envLocale is the locale name the environment holds, empty when it
// holds none.
func envLocale() string {
	for _, name := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if locale := os.Getenv(name); locale != "" {
			return locale
		}
	}
	return ""
}
