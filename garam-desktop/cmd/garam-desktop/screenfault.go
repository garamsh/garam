package main

import (
	"log/slog"
	"regexp"
)

// screenFaultEvent is what the page emits where one of its screens could
// not be drawn (frontend/src/components/ScreenBoundary.tsx).
const screenFaultEvent = "screen:fault"

// A screen's name or an error's kind, and nothing that holds a sentence.
var faultWord = regexp.MustCompile(`^[A-Za-z][A-Za-z./-]{0,39}$`)

// logScreenFault names in the app's log the screen that could not be drawn
// and the kind of error alone: an error's message may hold a person's
// words or a secret.
func logScreenFault(data any) {
	said, _ := data.(map[string]any)
	word := func(key string) string {
		if one, _ := said[key].(string); faultWord.MatchString(one) {
			return one
		}
		return "other"
	}
	slog.Error("a screen could not be drawn", "screen", word("screen"), "kind", word("kind"))
}
