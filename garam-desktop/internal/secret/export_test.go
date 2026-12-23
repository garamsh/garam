package secret

import "time"

// SetAskLimit bounds what one step of s asks the permission check.
func SetAskLimit(s Service, d time.Duration) { s.(*service).askLimit = d }
