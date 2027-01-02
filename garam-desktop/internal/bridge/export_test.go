package bridge

import (
	"net"
	"time"
)

// SetTellAddresses has addresses that did not change told again each
// every, and answers what sets it back.
func SetTellAddresses(every time.Duration) (back func()) {
	was := tellAddresses
	tellAddresses = every
	return func() { tellAddresses = was }
}

// SetStays has a holder look at its lock each every.
func SetStays(every time.Duration) (back func()) {
	was := stays
	stays = every
	return func() { stays = was }
}

// SetLingers has a machine that goes on for wait be one that runs.
func SetLingers(wait time.Duration) (back func()) {
	was := lingers
	lingers = wait
	return func() { lingers = was }
}

// SetTellWait bounds one time that something is told by wait.
func SetTellWait(wait time.Duration) (back func()) {
	was := tellWait
	tellWait = wait
	return func() { tellWait = was }
}

// SetWall has the PC's wall clock be ahead of its own by what ahead says.
func SetWall(ahead func() time.Duration) (back func()) {
	was := wall
	wall = func() time.Duration { return was() + ahead() }
	return func() { wall = was }
}

// SetPeerUID has every connection be of uid.
func SetPeerUID(uid int) (back func()) {
	was := peerUID
	peerUID = func(net.Conn) (int, error) { return uid, nil }
	return func() { peerUID = was }
}

// Pipe is pipe.
var Pipe = pipe
