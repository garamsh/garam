package app

import "time"

// SetSpeechClock replaces the clock a Speech keeps its read by.
func SetSpeechClock(s *Speech, now func() time.Time) { s.now = now }
