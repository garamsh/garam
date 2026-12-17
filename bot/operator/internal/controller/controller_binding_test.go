package controller

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// bindingsFile writes bindings to a file of t's own, and answers its path.
func bindingsFile(t *testing.T, bindings string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "bindings.json")
	if err := os.WriteFile(path, []byte(bindings), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

const exampleBinding = `{"name":"example","messageSourceUrl":"https://messages.example.test",` +
	`"messageOrigin":"https://messages.example.test","trust":{"configMap":"example-trust","key":"ca.crt"}}`

func TestReadControllerBindings_ReadsTheChartsFileAndRendersTheRuntimes(t *testing.T) {
	bindings, err := ReadControllerBindings(bindingsFile(t, "["+exampleBinding+"]"))
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if len(bindings) != 1 || bindings[0].Name != "example" || bindings[0].Trust.ConfigMap != "example-trust" {
		t.Fatalf("bindings = %+v, want example's", bindings)
	}
	file, err := bindings[0].runtimeFile()
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	want := `{"messageOrigin":"https://messages.example.test","messageSourceUrl":"https://messages.example.test",` +
		`"name":"example","trustFile":"/etc/garam-bot/connector/controller-trust.crt"}`
	if string(file) != want {
		t.Errorf("the runtime's file = %s, want %s", file, want)
	}
}

func TestReadControllerBindings_RefusesABindingItCannotGive(t *testing.T) {
	with := func(edit string) string { return strings.Replace(exampleBinding, `"name":"example",`, edit, 1) }
	for name, test := range map[string]struct{ file, want string }{
		"no array":               {exampleBinding, "the controller bindings"},
		"an unknown member":      {"[" + with(`"name":"example","jwks":"x",`) + "]", "unknown field"},
		"named cluster":          {"[" + with(`"name":"cluster",`) + "]", "a DNS label other than"},
		"named by no DNS label":  {"[" + with(`"name":"Example",`) + "]", "a DNS label other than"},
		"named twice":            {"[" + exampleBinding + "," + exampleBinding + "]", "named twice"},
		"a plain message source": {"[" + strings.Replace(exampleBinding, "https://messages.example.test\",\"messageOrigin", "http://messages.example.test\",\"messageOrigin", 1) + "]", "not an https URL"},
		"no origin":              {"[" + strings.Replace(exampleBinding, `"messageOrigin":"https://messages.example.test",`, "", 1) + "]", "are required"},
		"no trust key":           {"[" + strings.Replace(exampleBinding, `,"key":"ca.crt"`, "", 1) + "]", "are required"},
		"noProxy alone":          {"[" + with(`"name":"example","noProxy":".svc",`) + "]", "noProxy needs httpsProxy"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := ReadControllerBindings(bindingsFile(t, test.file))
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("read = %v, want refused with %q", err, test.want)
			}
		})
	}
}
