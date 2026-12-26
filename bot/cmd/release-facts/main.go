// Command release-facts prints, as JSON, what a release says of garam-bot in its update.json (garam ADR-0395):
// the protocols the daemon speaks with its runners, and the form its state is kept in. It is run as a release
// is made and is no part of one.
package main

import (
	"encoding/json"
	"log"
	"os"

	"github.com/garamsh/garam/bot/internal/daemon"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

func main() {
	err := json.NewEncoder(os.Stdout).Encode(map[string]any{
		"runnerProtocols": map[string]int{"oldest": hostworkspace.OldestRunnerProtocol, "newest": hostworkspace.RunnerProtocol},
		"data":            map[string]any{"daemon": map[string]int{"writes": daemon.StateForm, "oldestReader": daemon.OldestStateReader}},
	})
	if err != nil {
		log.Fatal(err)
	}
}
