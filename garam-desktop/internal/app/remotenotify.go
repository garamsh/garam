package app

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/remote"
)

// RemoteNotices tells the person what a browser of theirs did with the
// bots of this PC.
type RemoteNotices struct {
	send   func(Notification) error
	speech *Speech
}

var _ remote.Notices = (*RemoteNotices)(nil)

// NewRemoteNotices returns RemoteNotices that tell by send, which no
// NotifyGate stands before, in the language speech picks.
func NewRemoteNotices(send func(Notification) error, speech *Speech) *RemoteNotices {
	return &RemoteNotices{send: send, speech: speech}
}

// SendApproved implements remote.Notices.
func (n *RemoteNotices) SendApproved(ctx context.Context, a remote.SendApproved) error {
	title, body := browserSendWords(n.speech.Tongue(ctx), a.Browser, a.Bot, a.Recipient)
	// Each is told, so none takes the place of another.
	return n.send(Notification{ID: "browser send " + a.At.UTC().Format("20060102T150405.000000000"), Title: title, Body: body})
}
