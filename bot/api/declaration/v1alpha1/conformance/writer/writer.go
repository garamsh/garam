// Package writer is interface 1's writer suite: the cases a program that takes writes of Bots from other hands
// and declares them to a place must pass, each named for the requirement in ../../README.md it tests. A writer
// plugs in as a Writer and runs the suite with Run.
package writer

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"testing"
)

// Writer is a writer under test.
type Writer interface {
	// Rewrite takes written over held, two objects of one Bot as JSON, as the write of a hand that read the
	// Bot before it, and returns the Bot the writer then declares.
	Rewrite(ctx context.Context, held, written []byte) (declared []byte, err error)
}

// word is a field of a Bot's spec that carries someone's word for its place.
type word struct{ requirement, field string }

// words are the words of the specification, each kept on a write that does not name it.
func words() []word {
	return []word{{"START-1", "workspaceStart"}, {"PAUSE-1", "workspaceStop"}, {"PLUG-3", "workspaceRestart"}}
}

const (
	given = "2027-01-01T00:00:10Z"
	later = "2027-01-01T00:00:20Z"
)

// Run runs every case against writer, each as a subtest named <requirement>/<case>.
func Run(t *testing.T, writer Writer) {
	t.Helper()
	for _, w := range words() {
		t.Run(w.requirement+"/a write of a hand that does not know "+w.field+" keeps it", func(t *testing.T) {
			spec := rewrite(t, writer, map[string]any{w.field: given}, nil)
			if spec[w.field] != given {
				t.Fatalf("%s: the Bot is declared with %s %v, and it held %s", w.requirement, w.field, spec[w.field], given)
			}
		})
		t.Run(w.requirement+"/a write that names "+w.field+" has its own", func(t *testing.T) {
			spec := rewrite(t, writer, map[string]any{w.field: given}, map[string]any{w.field: later})
			if spec[w.field] != later {
				t.Fatalf("%s: the Bot is declared with %s %v, and the write names %s", w.requirement, w.field, spec[w.field], later)
			}
		})
	}
	t.Run("PAUSE-1/a start after the stop leaves both words", func(t *testing.T) {
		spec := rewrite(t, writer, map[string]any{"workspaceStop": given}, map[string]any{"workspaceStart": later})
		if spec["workspaceStop"] != given || spec["workspaceStart"] != later {
			t.Fatalf("PAUSE-1: the Bot is declared with the stop %v and the start %v, want %s and %s",
				spec["workspaceStop"], spec["workspaceStart"], given, later)
		}
	})
}

// rewrite has writer take a Bot of another role naming named over one holding held, and answers the declared spec.
func rewrite(t *testing.T, writer Writer, held, named map[string]any) map[string]any {
	t.Helper()
	const role = "Editor"
	declared, err := writer.Rewrite(t.Context(), bot(t, "Game Lead", held), bot(t, role, named))
	if err != nil {
		t.Fatalf("the write is refused: %v", err)
	}
	var object struct {
		Spec map[string]any `json:"spec"`
	}
	if err := json.Unmarshal(declared, &object); err != nil {
		t.Fatalf("the declared Bot is not JSON: %v: %s", err, declared)
	}
	if persona := fmt.Sprint(object.Spec["persona"]); persona != fmt.Sprint(map[string]any{"role": role}) {
		t.Fatalf("the declared Bot is not the one written: its persona is %s", persona)
	}
	return object.Spec
}

func bot(t *testing.T, role string, words map[string]any) []byte {
	t.Helper()
	spec := map[string]any{
		"persona": map[string]any{"role": role}, "agent": map[string]any{"harness": "claude-code"},
	}
	maps.Copy(spec, words)
	object, err := json.Marshal(map[string]any{
		"apiVersion": "bot.garam.sh/v1alpha1", "kind": "Bot",
		"metadata": map[string]any{"name": "mira"}, "spec": spec,
	})
	if err != nil {
		t.Fatalf("encode the suite's Bot: %v", err)
	}
	return object
}
