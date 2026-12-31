package bridge

import "time"

// SetTellAddresses has addresses that did not change told again each
// every, and answers what sets it back.
func SetTellAddresses(every time.Duration) (back func()) {
	was := tellAddresses
	tellAddresses = every
	return func() { tellAddresses = was }
}
