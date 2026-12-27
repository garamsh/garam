package app

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/lib/errorx"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// codedError is what a bound call's error carries to the page as its
// cause: the stable code the page words in the person's language, the
// values its words fill in, and the refusal the shared screens tell
// apart, as the HTTP status that names it.
type codedError struct {
	Code   string            `json:"code,omitempty"`
	Params map[string]string `json:"params,omitempty"`
	Status *int              `json:"status,omitempty"`
}

// statusOf answers the status the shared screens' port reads: 403 where
// the person may not, 404 where there is no such thing to read, 409 where
// the page has moved on, 0 where the platform was not reached, and nil for any other error.
func statusOf(err error) *int {
	var status int
	// A task's refusal keeps the status its Cowork answered.
	var refused *document.Refused
	if errors.As(err, &refused) {
		status = refused.Status
		return &status
	}
	switch errorx.KindOf(err) {
	case errorx.KindPermissionDenied:
		status = http.StatusForbidden
	case errorx.KindFailedPrecondition:
		status = http.StatusConflict
	case errorx.KindNotFound:
		// Only a Cowork read is told by it: a coded error of another
		// domain says itself what was not found.
		if code, _, ok := errorx.CodeOf(err); ok && !strings.HasPrefix(code, "cowork.") {
			return nil
		}
		status = http.StatusNotFound
	case errorx.KindUnavailable:
		status = 0
	default:
		if code, _, _ := errorx.CodeOf(err); code != "cowork.stale" {
			return nil
		}
		status = http.StatusConflict
	}
	return &status
}

// MarshalError is the error marshaler of the Wails application. An
// error with a code reaches the page with that code and its params, and
// a refusal the screens tell apart with its status; any other keeps
// Wails' default, which carries only its text.
func MarshalError(err error) []byte {
	logUnreached(err)
	code, params, ok := errorx.CodeOf(err)
	status := statusOf(err)
	if !ok && status == nil {
		return nil
	}
	out, jsonErr := json.Marshal(codedError{Code: code, Params: params, Status: status})
	if jsonErr != nil {
		return nil
	}
	return out
}

// unreached holds the errors logUnreached has written, so that a call
// the page makes again and again is written once.
var unreached = struct {
	sync.Mutex
	said map[string]bool
}{said: map[string]bool{}}

// logUnreached writes what kept a call from its server. The page words
// it without the address, so the log is where the whole of it stays.
func logUnreached(err error) {
	var request *url.Error
	var socket *net.OpError
	if !errors.As(err, &request) && !errors.As(err, &socket) {
		return
	}
	unreached.Lock()
	defer unreached.Unlock()
	text := err.Error()
	if unreached.said[text] {
		return
	}
	// A socket's error names its port, so the texts have no end.
	if len(unreached.said) >= 100 {
		clear(unreached.said)
	}
	unreached.said[text] = true
	slog.Warn("a call did not reach its server", "error", err)
}

// Bound binds service to the page with MarshalError. Wails gives a bound
// method's error only to its service's marshaler, never to the
// application's, so a service bound without it reaches the page with
// neither code nor status.
func Bound[T any](service *T) application.Service {
	return application.NewServiceWithOptions(service, application.ServiceOptions{MarshalError: MarshalError})
}
