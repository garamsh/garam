package install

import "time"

// CopyWithin has a package read for no longer than d, and answers what
// puts the time back.
func CopyWithin(d time.Duration) (back func()) {
	was := copyTime
	copyTime = d
	return func() { copyTime = was }
}
