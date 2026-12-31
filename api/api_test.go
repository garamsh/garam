package api_test

import (
	"bytes"
	"encoding/json"
	"maps"
	"regexp"
	"strings"
	"testing"

	"github.com/garamsh/garam/api"
)

// Each specification is embedded whole: OpenAPI 3.1 is its first line,
// so a file moved or emptied under its name fails here, not in a
// generator downstream.
func TestSpecificationsAreEmbedded(t *testing.T) {
	for name, spec := range map[string][]byte{"openapi.yaml": api.OpenAPI, "machine.yaml": api.Machine} {
		if !bytes.HasPrefix(spec, []byte("openapi: 3.1.0\n")) {
			t.Errorf("%s does not start with openapi: 3.1.0; read %q", name, spec[:min(len(spec), 40)])
		}
	}
}

// The vectors parse and hold at least one case, each naming what it
// tests and whether the rule accepts it.
func TestReturnPathVectorsParse(t *testing.T) {
	var file struct {
		Vectors []struct {
			Name     string  `json:"name"`
			Input    *string `json:"input"`
			InputHex *string `json:"inputHex"`
			Accepted *bool   `json:"accepted"`
		} `json:"vectors"`
	}
	if err := json.Unmarshal(api.ReturnPathVectors, &file); err != nil {
		t.Fatalf("return-path-vectors.json: %v", err)
	}
	if len(file.Vectors) == 0 {
		t.Fatal("return-path-vectors.json holds no vector")
	}
	for i, v := range file.Vectors {
		if v.Name == "" || (v.Input == nil && v.InputHex == nil) || v.Accepted == nil {
			t.Errorf("vector %d (%q) lacks a name, an input or accepted", i, v.Name)
		}
	}
}

// No operation takes an organization's model key: an organization
// registers its keys and routes on its own cluster, and garam knows
// their names alone (ADR-0341). The routes are read, never written.
func TestNoOperationTakesAnOrganizationsModelKey(t *testing.T) {
	for _, gone := range []string{"/model-keys", "ModelKeyWrite", "putModelKey"} {
		if bytes.Contains(api.OpenAPI, []byte(gone)) {
			t.Errorf("openapi.yaml names %s, a way to hand garam an organization's model key", gone)
		}
	}
	if !bytes.Contains(api.OpenAPI, []byte("operationId: listModelRoutes\n")) {
		t.Error("control: openapi.yaml lists no model routes")
	}
}

// operation is one operation of openapi.yaml: its method and its lines.
type operation struct{ method, text string }

// operations answers every operation of spec by its operationId.
func operations(t *testing.T, spec []byte) map[string]operation {
	t.Helper()
	_, paths, ok := strings.Cut(string(spec), "\npaths:\n")
	if !ok {
		t.Fatal("the specification has no paths")
	}
	paths, _, _ = strings.Cut(paths, "\ncomponents:\n")
	found := map[string]operation{}
	starts := regexp.MustCompile(`(?m)^    (get|post|put|patch|delete):\n`).FindAllStringSubmatchIndex(paths, -1)
	for i, at := range starts {
		end := len(paths)
		if i+1 < len(starts) {
			end = starts[i+1][0]
		}
		text := paths[at[0]:end]
		id := regexp.MustCompile(`(?m)^      operationId: (\w+)$`).FindStringSubmatch(text)
		if id == nil {
			t.Fatalf("an operation has no operationId: %q", text[:min(len(text), 80)])
		}
		found[id[1]] = operation{method: paths[at[2]:at[3]], text: text}
	}
	return found
}

// What decides whose rights a bot works with, and what stops it, is a
// person's alone (ADR-0481 decisions 8, 12 and 15): the operation names
// the two ways a person signs in and no bot's credential.
func TestABotReachesNoOperationThatDecidesItsWork(t *testing.T) {
	all := operations(t, api.OpenAPI)
	const people = "      security:\n        - sessionCookie: []\n        - sessionBearer: []\n      summary:"
	for _, id := range []string{
		"confirmTask", "updateBotWork", "updateOrgBotWork", "restartBotRun", "stopBotRun", "forgetInstanceBotRuns",
		"beginBotRun", "renewBotRun", "endBotRun", "deleteBotAutomation",
	} {
		if op, ok := all[id]; !ok || !strings.Contains(op.text, people) {
			t.Errorf("%s is not an operation of a person's session alone", id)
		}
	}
	if op := all["createBotAutomation"]; !strings.Contains(op.text, "        - botToken: []\n") {
		t.Error("control: createBotAutomation takes no bot's token")
	}
}

// A run that starts by itself is told how many entries a list left out
// for the mark of outside words (garam-server ADR-0475 decision 5), so
// every paged list a bot's token reaches says so.
func TestEveryListABotReadsSaysWhatItLeftOut(t *testing.T) {
	lists := 0
	for id, op := range operations(t, api.OpenAPI) {
		if op.method != "get" || !strings.Contains(op.text, "- botToken: []\n") ||
			!strings.Contains(op.text, "parameters/pageToken'") {
			continue
		}
		lists++
		if !strings.Contains(op.text, "headers/OutsideLeftOut'") {
			t.Errorf("%s takes a bot's token and does not say what it left out", id)
		}
	}
	if lists == 0 {
		t.Error("control: no list takes a bot's token")
	}
}

// garam alone sets the mark of outside words (ADR-0481 decision 17).
// Two requests may raise it, both a desktop's for its owner's bot, and no
// other body names it.
func TestNoRequestLowersTheMarkOfOutsideWords(t *testing.T) {
	_, text, ok := strings.Cut(string(api.OpenAPI), "\n  schemas:\n")
	if !ok {
		t.Fatal("openapi.yaml has no schemas")
	}
	schemas := map[string]string{}
	starts := regexp.MustCompile(`(?m)^    (\w+):\n`).FindAllStringSubmatchIndex(text, -1)
	for i, at := range starts {
		end := len(text)
		if i+1 < len(starts) {
			end = starts[i+1][0]
		}
		schemas[text[at[2]:at[3]]] = text[at[0]:end]
	}
	bodies := regexp.MustCompile(`(?s)requestBody:.*?schemas/(\w+)'`)
	raising := map[string]bool{}
	for id, op := range operations(t, api.OpenAPI) {
		request, _, _ := strings.Cut(op.text, "\n      responses:\n")
		body := bodies.FindStringSubmatch(request)
		if body == nil || !strings.Contains(schemas[body[1]], "\n        outside:\n") {
			continue
		}
		raising[id] = true
	}
	if want := map[string]bool{"beginBotRun": true, "renewBotRun": true}; !maps.Equal(raising, want) {
		t.Errorf("the operations whose body names outside words are %v, want %v", raising, want)
	}
	if !strings.Contains(schemas["Task"], "\n        outside:\n") {
		t.Error("control: a task does not say whether outside words are in it")
	}
}
