package daemon

import "time"

// SetRepublish sets how often s puts the list again.
func SetRepublish(s *Server, every time.Duration) { s.republish = every }
