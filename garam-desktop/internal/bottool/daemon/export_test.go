package daemon

import "time"

// SetRepublish sets how often s puts the list again.
func SetRepublish(s *Server, every time.Duration) { s.republish = every }

// SetCheck sets how often s reads which connectors the bots are given.
func SetCheck(s *Server, every time.Duration) { s.check = every }
