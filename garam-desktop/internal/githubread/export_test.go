package githubread

import "time"

// Hasten bounds each request of s to d.
func Hasten(s Service, d time.Duration) { s.(*service).client.Timeout = d }
