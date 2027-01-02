// Command adapter is the engine of the side Bots in the daemon's tests:
// the agent interface's fake, served where a sandbox's provider asks for
// it under the name of the bots' engine. It answers a task with its words, and holds one of
// agentfake.HoldText until it is stopped.
package main

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"time"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/api/agent/v1alpha1/agentfake"
)

func main() {
	network, address := "unix", os.Getenv(v1alpha1.SocketVariable)
	if address == "" {
		network, address = "tcp", fmt.Sprintf("127.0.0.1:%d", v1alpha1.Port)
	}
	if network == "unix" {
		if err := os.MkdirAll(filepath.Dir(address), 0o700); err != nil {
			panic(err)
		}
	}
	listener, err := net.Listen(network, address)
	if err != nil {
		panic(err)
	}
	server := &http.Server{
		Handler:           as("opencode", agentfake.New(func() ([]byte, error) { return os.ReadFile(v1alpha1.TokenPath) })),
		ReadHeaderTimeout: time.Minute,
	}
	panic(server.Serve(listener))
}

// as is fake saying it is the harness of the test's bots, which the
// daemon gives no session otherwise.
func as(harness string, fake http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != v1alpha1.PathPrefix+"info" {
			fake.ServeHTTP(w, r)
			return
		}
		said := httptest.NewRecorder()
		fake.ServeHTTP(said, r)
		var info v1alpha1.Info
		if said.Code != http.StatusOK || json.Unmarshal(said.Body.Bytes(), &info) != nil {
			w.WriteHeader(said.Code)
			return
		}
		info.Harness = harness
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(info)
	})
}
