package app

import "time"

// SetSpeechClock replaces the clock a Speech keeps its read by.
func SetSpeechClock(s *Speech, now func() time.Time) { s.now = now }

// ConcurrentBotCapWords words a refusal past the plan's cap of concurrent bots.
var ConcurrentBotCapWords = concurrentBotCapWords

// DiskFullWords words a stop of a workspace that filled its disk.
var DiskFullWords = diskFullWords
