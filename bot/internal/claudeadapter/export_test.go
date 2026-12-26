package claudeadapter

import "time"

// SetSuggestWait sets how long a task's end waits for the suggestion, and answers what puts it back.
func SetSuggestWait(d time.Duration) (restore func()) {
	was := suggestWait
	suggestWait = d

	return func() { suggestWait = was }
}
