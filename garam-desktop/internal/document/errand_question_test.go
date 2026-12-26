package document

import (
	"encoding/json"
	"testing"
)

// The page tells a list nobody is on from a list that was not told, so
// neither an empty one nor an absent one may turn into the other.
func TestErrandQuestion_KeepsEmptyListsApartFromAbsentOnes(t *testing.T) {
	for _, body := range []string{`{"readers":[],"presses":[]}`, `{}`} {
		var read ErrandQuestion
		if err := json.Unmarshal([]byte(body), &read); err != nil {
			t.Fatal(err)
		}
		written, err := json.Marshal(read)
		if err != nil {
			t.Fatal(err)
		}
		var fields map[string]any
		if err := json.Unmarshal(written, &fields); err != nil {
			t.Fatal(err)
		}
		_, readers := fields["readers"]
		_, presses := fields["presses"]
		if told := body != `{}`; readers != told || presses != told {
			t.Errorf("%s was written back as %s", body, written)
		}
	}
}
