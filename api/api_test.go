package api_test

import (
	"bytes"
	"encoding/json"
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
