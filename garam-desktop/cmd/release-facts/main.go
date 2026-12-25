// Command release-facts prints, as JSON, what a release says of the app
// in its update.json (ADR-0395): the form the hub's database is kept
// in. It is run as a release is made and is no part of one.
package main

import (
	"encoding/json"
	"log"
	"os"

	"github.com/garamsh/garam/garam-desktop/internal/store"
)

func main() {
	writes, oldestReader, err := store.Form()
	if err != nil {
		log.Fatal(err)
	}
	err = json.NewEncoder(os.Stdout).Encode(map[string]any{
		"data": map[string]any{"app": map[string]int{"writes": writes, "oldestReader": oldestReader}},
	})
	if err != nil {
		log.Fatal(err)
	}
}
