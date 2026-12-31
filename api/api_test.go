package api_test

import (
	"bytes"
	"encoding/json"
	"slices"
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

// operationSecurity reads the `security` each named operation states,
// and nil for one that takes the document's sessions. The specification
// is read as text: this module takes no YAML parser for its tests.
func operationSecurity(t *testing.T, ids []string) map[string][]string {
	t.Helper()
	found := map[string][]string{}
	var id string
	inSecurity := false
	for _, line := range strings.Split(string(api.OpenAPI), "\n") {
		if len(line) > 4 && strings.HasPrefix(line, "    ") && line[4] != ' ' {
			id = ""
		}
		if id == "" && strings.HasPrefix(line, "      security:") {
			t.Errorf("security stands before its operationId: %q", line)
		}
		if name, ok := strings.CutPrefix(line, "      operationId: "); ok {
			id = name
			if slices.Contains(ids, id) {
				found[id] = nil
			}
		}
		if inSecurity {
			scheme, ok := strings.CutPrefix(line, "        - ")
			if ok {
				if _, named := found[id]; named {
					found[id] = append(found[id], scheme)
				}
				continue
			}
			inSecurity = false
		}
		if inline, ok := strings.CutPrefix(line, "      security: "); ok {
			if _, named := found[id]; named {
				found[id] = append(found[id], inline)
			}
		}
		inSecurity = line == "      security:"
	}
	for _, id := range ids {
		if _, ok := found[id]; !ok {
			t.Errorf("openapi.yaml has no operation %s", id)
		}
	}
	return found
}

// Preparing and downloading a company's data, and allowing what garam's
// staff read, take a browser's session alone; the rest of each takes any
// session, and none takes a bot's token (ADR-0484).
func TestCompanyDataAndStaffAccessTakeNoBotsToken(t *testing.T) {
	browser := []string{"prepareOrgExport", "downloadOrgExport", "allowStaffAccess", "changeStaffAccess"}
	anySession := []string{
		"listOrgExports", "cancelOrgExport", "deleteOrgExport", "listOrgExportPassed",
		"listStaffGrants", "endStaffAccess",
	}
	security := operationSecurity(t, append(slices.Clone(browser), anySession...))
	for _, id := range browser {
		if got := security[id]; !slices.Equal(got, []string{"sessionCookie: []"}) {
			t.Errorf("%s takes %q, want a browser's session alone", id, got)
		}
	}
	for _, id := range anySession {
		if got := security[id]; got != nil {
			t.Errorf("%s states its own security %q, want the sessions every operation takes", id, got)
		}
	}
	// Control: the reader sees a bot's token where an operation takes one.
	if got := operationSecurity(t, []string{"listBotSkills"})["listBotSkills"]; len(got) == 0 {
		t.Error("control: no security read for listBotSkills")
	}
	if !bytes.Contains(api.OpenAPI, []byte("security:\n  - sessionCookie: []\n  - sessionBearer: []\n")) {
		t.Error("control: the document's sessions are not the two expected")
	}
}

// A grant to garam's staff cannot be written without an end: the
// request names one of three lengths and the answer carries the date.
func TestAStaffGrantHasAnEnd(t *testing.T) {
	for _, want := range []string{
		"      required: [reason, days]\n",
		"          enum: [1, 3, 7]\n",
		"      required: [id, state, endsAt]\n",
	} {
		if !bytes.Contains(api.OpenAPI, []byte(want)) {
			t.Errorf("openapi.yaml lacks %q", want)
		}
	}
}
