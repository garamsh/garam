package declaration

import (
	"encoding/json"
	"maps"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMark_NamesGaramsBindingTheRecordAndTheClusterRecord(t *testing.T) {
	marked, err := Mark(json.RawMessage(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot",`+
		`"metadata":{"name":"mira","namespace":"org-a"},"spec":{}}`),
		Marker{Record: "grn:acme/iam/instance/c-1", ID: "decl-1", Generation: 3})
	require.NoError(t, err)

	var read struct {
		Metadata struct {
			Labels      map[string]string `json:"labels"`
			Annotations map[string]string `json:"annotations"`
		} `json:"metadata"`
	}
	require.NoError(t, json.Unmarshal(marked, &read))
	assert.Equal(t, map[string]string{"bot.garam.sh/managed-by": "garam"}, read.Metadata.Labels)
	assert.Equal(t, map[string]string{
		"bot.garam.sh/source": "grn:acme/iam/bot/decl-1", "bot.garam.sh/source-generation": "3",
		"garam.sh/cluster": "grn:acme/iam/instance/c-1",
	}, read.Metadata.Annotations, "a Bot's source is its GRN")

	record, id, ok := OriginOf(read.Metadata.Labels, read.Metadata.Annotations)
	assert.True(t, ok)
	assert.Equal(t, "grn:acme/iam/instance/c-1", record)
	assert.Equal(t, "decl-1", id)
}

func TestMark_RefusesARecordOrIdentifierItCannotName(t *testing.T) {
	object := json.RawMessage(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot","metadata":{"name":"mira"}}`)
	for name, marker := range map[string]Marker{
		"a record that is no GRN":          {Record: "c-1", ID: "decl-1", Generation: 1},
		"an empty identifier":              {Record: "grn:acme/iam/instance/c-1", Generation: 1},
		"an identifier holding a slash":    {Record: "grn:acme/iam/instance/c-1", ID: "a/b", Generation: 1},
		"a generation interface 1 refuses": {Record: "grn:acme/iam/instance/c-1", ID: "decl-1"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Mark(object, marker)
			assert.ErrorIs(t, err, ErrInvalidObject)
		})
	}
}

func TestOriginOf_ReadsGaramsObjectsAlone(t *testing.T) {
	labels := map[string]string{"bot.garam.sh/managed-by": "garam"}
	annotations := map[string]string{
		"bot.garam.sh/source": "grn:acme/iam/bot/decl-1", "garam.sh/cluster": "grn:acme/iam/instance/c-1",
	}
	_, _, ok := OriginOf(labels, annotations)
	require.True(t, ok, "control: garam's object reads")

	for name, edit := range map[string]func(labels, annotations map[string]string){
		"another binding's":          func(l, _ map[string]string) { l["bot.garam.sh/managed-by"] = "example" },
		"the cluster's":              func(l, _ map[string]string) { l["bot.garam.sh/managed-by"] = "cluster" },
		"no cluster record":          func(_, a map[string]string) { delete(a, "garam.sh/cluster") },
		"a source of another org":    func(_, a map[string]string) { a["bot.garam.sh/source"] = "grn:other/iam/bot/decl-1" },
		"a source that is no record": func(_, a map[string]string) { a["bot.garam.sh/source"] = "decl-1" },
	} {
		t.Run(name, func(t *testing.T) {
			l, a := maps.Clone(labels), maps.Clone(annotations)
			edit(l, a)
			_, _, ok := OriginOf(l, a)
			assert.False(t, ok)
		})
	}
}
