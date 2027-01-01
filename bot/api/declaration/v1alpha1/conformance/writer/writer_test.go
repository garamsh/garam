package writer_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/garamsh/garam/bot/api/declaration/v1alpha1/conformance/writer"
)

// reference is the smallest writer that keeps a word.
type reference struct{}

func (reference) Rewrite(_ context.Context, held, written []byte) ([]byte, error) {
	var before, next map[string]any
	if err := json.Unmarshal(held, &before); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(written, &next); err != nil {
		return nil, err
	}
	spec := next["spec"].(map[string]any)
	for _, field := range []string{"workspaceStart", "workspaceStop", "workspaceRestart"} {
		value, held := before["spec"].(map[string]any)[field]
		if _, named := spec[field]; held && !named {
			spec[field] = value
		}
	}
	return json.Marshal(next)
}

// The reference writer passes the writer suite: it is the suite's own control.
func TestReferenceWriter(t *testing.T) {
	writer.Run(t, reference{})
}
