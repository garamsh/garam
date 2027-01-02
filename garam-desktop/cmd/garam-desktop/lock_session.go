package main

// sessionLock is what macOS said of the login session.
type sessionLock struct {
	// read says that there is a session to read.
	read bool
	// named says that the session has the screen's lock among its members,
	// which macOS leaves out while the screen is not locked.
	named bool
	// known says that the member was a truth or a number, and set what it
	// was.
	known, set bool
}

// locked says whether the screen is locked. What cannot be read is locked.
func (l sessionLock) locked() bool {
	if !l.read {
		return true
	}
	return l.named && (!l.known || l.set)
}
