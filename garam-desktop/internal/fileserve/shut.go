package fileserve

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// keyHeader carries the key of this start on each call of the app's
// page, as frontend/src/runtimeKey.js sets it.
const keyHeader = "X-Garam-Runtime-Key"

// public are the scripts Wails serves any page, which call nothing by
// being read.
var public = map[string]bool{
	"/wails/runtime.js":   true,
	"/wails/transport.js": true,
	"/wails/custom.js":    true,
}

// Shut shuts the runtime of the app options builds to every document
// but the app's page, and lets that page frame frames alone. It answers
// what the app's window is given to, which hands the window's page the
// key.
//
// Wails answers a bound call from any origin and reads one from a
// query string, so a framed document reaches it by naming its address.
// The key is in no document and no script the app serves: it is
// evaluated in the window's top frame, which no frame reads.
func Shut(options *application.Options, frames string) func(*application.WebviewWindow) {
	var secret [32]byte
	// Read fills the whole slice or ends the process.
	_, _ = rand.Read(secret[:])
	key := hex.EncodeToString(secret[:])
	options.Assets.Middleware = guard(key, frames)
	return func(window *application.WebviewWindow) {
		// Each load of the page says it is ready and is handed the key anew.
		window.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
			window.ExecJS(fmt.Sprintf("window.garamRuntimeKey(%q)", key))
		})
	}
}

// guard refuses a call into Wails that does not carry key, and a bound
// call that is not a POST. It runs ahead of Wails' own handlers.
func guard(key, frames string) application.Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			called := r.URL.Path
			if strings.HasPrefix(called, "/wails/") && !public[called] {
				keyed := subtle.ConstantTimeCompare([]byte(r.Header.Get(keyHeader)), []byte(key)) == 1
				if !keyed || (called == "/wails/runtime" && r.Method != http.MethodPost) {
					http.Error(w, "forbidden", http.StatusForbidden)
					return
				}
			}
			w.Header().Set("Content-Security-Policy", "frame-src "+frames)
			next.ServeHTTP(w, r)
		})
	}
}
