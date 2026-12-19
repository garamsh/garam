package declaration_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	botv1 "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"github.com/garamsh/garam/bot/operator/internal/declaration"
)

// declarationID is the declaration each case marks an object of.
const declarationID = "decl-7"

func TestMark_NamesTheBindingGaramAndTheBotsGRNAsItsSource(t *testing.T) {
	o := &unstructured.Unstructured{}
	origin := declaration.Origin{Cluster: "grn:acme/iam/instance/c1", ID: declarationID, Generation: 3}

	require.NoError(t, declaration.Mark(o, kindBot, origin))

	assert.Equal(t, "garam", o.GetLabels()[botv1.LabelManagedBy])
	assert.Equal(t, "grn:acme/iam/bot/"+declarationID, o.GetAnnotations()[botv1.AnnotationSource],
		"a Bot's source is the GRN garam addresses its messages to")
	assert.Equal(t, "grn:acme/iam/instance/c1", o.GetAnnotations()[declaration.AnnotationRecord])
	marker, err := declaration.MarkerOf(o)
	require.NoError(t, err)
	got, garamOwned := marker.Garam()
	require.True(t, garamOwned)
	assert.Equal(t, origin, got)
}

func TestMarkerOf_ReadsAnotherBindingsObjectAsItsAndNotGarams(t *testing.T) {
	o := &unstructured.Unstructured{}
	require.NoError(t, botv1.MarkControlled(o, botv1.Source{Controller: "example", Record: "anything", Generation: 1}))

	marker, err := declaration.MarkerOf(o)

	require.NoError(t, err)
	assert.Equal(t, "example", marker.Owner())
	_, garamOwned := marker.Garam()
	assert.False(t, garamOwned)
}

func TestMarkerOf_RefusesAGaramOwnedObjectWhoseRecordOrSourceDoesNotRead(t *testing.T) {
	for name, edit := range map[string]func(o *unstructured.Unstructured){
		"no record annotation": func(o *unstructured.Unstructured) {
			a := o.GetAnnotations()
			delete(a, declaration.AnnotationRecord)
			o.SetAnnotations(a)
		},
		"a source of another organization": func(o *unstructured.Unstructured) {
			a := o.GetAnnotations()
			a[botv1.AnnotationSource] = "grn:other/iam/bot/" + declarationID
			o.SetAnnotations(a)
		},
		"a source that is no record": func(o *unstructured.Unstructured) {
			a := o.GetAnnotations()
			a[botv1.AnnotationSource] = declarationID
			o.SetAnnotations(a)
		},
	} {
		t.Run(name, func(t *testing.T) {
			o := &unstructured.Unstructured{}
			require.NoError(t, declaration.Mark(o, kindBot, declaration.Origin{Cluster: "grn:acme/iam/instance/c1", ID: declarationID, Generation: 1}))
			// The control: the marker reads before the one change the case makes.
			_, err := declaration.MarkerOf(o)
			require.NoError(t, err)

			edit(o)
			_, err = declaration.MarkerOf(o)
			require.ErrorIs(t, err, botv1.ErrInvalidMarker)
		})
	}
}
