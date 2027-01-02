//go:build !windows

package bridge

import "github.com/garamsh/garam/bot/api/daemon/v1alpha1"

// peerUID is whose process is at the other end. It is a variable for the
// tests.
var peerUID = v1alpha1.PeerUID
