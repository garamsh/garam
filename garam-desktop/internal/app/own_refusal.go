package app

import (
	"net/http"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/lib/errorx"
)

// orgListWait bounds how long a list waits for the organizations before
// it answers the personal part alone.
const orgListWait = 10 * time.Second

// refusedOwn gives a refusal of the personal Cowork the status the
// platform answers it with.
func refusedOwn(err error) error {
	var status int
	switch errorx.KindOf(err) {
	case errorx.KindInvalidArgument:
		status = http.StatusBadRequest
	case errorx.KindPermissionDenied:
		status = http.StatusForbidden
	case errorx.KindNotFound:
		status = http.StatusNotFound
	case errorx.KindAlreadyExists, errorx.KindFailedPrecondition:
		status = http.StatusConflict
	default:
		return err
	}
	return &document.Refused{Status: status, Err: err}
}

// orgsUnread says whether a failed read of the organizations leaves
// their part unread. Signed out, there is no organization to read.
func orgsUnread(err error) bool {
	return err != nil && errorx.KindOf(err) != errorx.KindUnauthenticated
}
