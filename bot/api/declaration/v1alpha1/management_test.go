package v1alpha1_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/garamsh/garam/bot/api/declaration/v1alpha1"
)

func object(labels, annotations map[string]string) *v1alpha1.Bot {
	return &v1alpha1.Bot{ObjectMeta: metav1.ObjectMeta{Name: "mira", Labels: labels, Annotations: annotations}}
}

func controllerMarker() (map[string]string, map[string]string) {
	return map[string]string{v1alpha1.LabelManagedBy: "example"}, map[string]string{
		v1alpha1.AnnotationSource:           "record-42",
		v1alpha1.AnnotationSourceGeneration: "3",
	}
}

func TestManagementOf_OWN1_AnObjectWithoutTheLabelIsTheClusters(t *testing.T) {
	for name, labels := range map[string]map[string]string{
		"no label":      nil,
		"label cluster": {v1alpha1.LabelManagedBy: v1alpha1.ManagedByCluster},
	} {
		t.Run(name, func(t *testing.T) {
			m, err := v1alpha1.ManagementOf(object(labels, nil))
			require.NoError(t, err)
			assert.Empty(t, m.Controller())
			_, controlled := m.Source()
			assert.False(t, controlled)
		})
	}
}

func TestManagementOf_OWN1_ALabelValueThatIsNoDNSLabelIsRefused(t *testing.T) {
	_, annotations := controllerMarker()
	for _, value := range []string{"", "Example", "an example", "example.com", "-example"} {
		t.Run(value, func(t *testing.T) {
			_, err := v1alpha1.ManagementOf(object(map[string]string{v1alpha1.LabelManagedBy: value}, annotations))
			require.ErrorIs(t, err, v1alpha1.ErrInvalidMarker)
		})
	}
}

func TestManagementOf_OWN2_AControllerOwnedObjectNamesItsControllerAndSource(t *testing.T) {
	labels, annotations := controllerMarker()
	m, err := v1alpha1.ManagementOf(object(labels, annotations))
	require.NoError(t, err)
	assert.Equal(t, "example", m.Controller())
	s, controlled := m.Source()
	require.True(t, controlled)
	assert.Equal(t, v1alpha1.Source{Controller: "example", Record: "record-42", Generation: 3}, s)
}

func TestManagementOf_OWN2_TheSourceIsOpaque(t *testing.T) {
	labels, annotations := controllerMarker()
	annotations[v1alpha1.AnnotationSource] = "grn:acme/iam/bot/decl-42"

	m, err := v1alpha1.ManagementOf(object(labels, annotations))

	require.NoError(t, err)
	s, controlled := m.Source()
	require.True(t, controlled)
	assert.Equal(t, "grn:acme/iam/bot/decl-42", s.Record)
}

func TestManagementOf_OWN2_AControllerOwnedObjectWithAMalformedSourceIsRefused(t *testing.T) {
	for _, tc := range []struct {
		name, key, value string
		drop             bool
	}{
		{name: "no source", key: v1alpha1.AnnotationSource, drop: true},
		{name: "no generation", key: v1alpha1.AnnotationSourceGeneration, drop: true},
		{name: "an empty source", key: v1alpha1.AnnotationSource, value: ""},
		{name: "a source with a space", key: v1alpha1.AnnotationSource, value: "record 42"},
		{name: "a source past 256 characters", key: v1alpha1.AnnotationSource, value: string(make([]byte, 257))},
		{name: "generation zero", key: v1alpha1.AnnotationSourceGeneration, value: "0"},
		{name: "a negative generation", key: v1alpha1.AnnotationSourceGeneration, value: "-3"},
		{name: "a generation with a leading zero", key: v1alpha1.AnnotationSourceGeneration, value: "03"},
		{name: "a generation that is not a number", key: v1alpha1.AnnotationSourceGeneration, value: "three"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			labels, annotations := controllerMarker()
			// The control: the marker is accepted before the one change the case makes.
			_, err := v1alpha1.ManagementOf(object(labels, annotations))
			require.NoError(t, err)

			if tc.drop {
				delete(annotations, tc.key)
			} else {
				annotations[tc.key] = tc.value
			}
			_, err = v1alpha1.ManagementOf(object(labels, annotations))
			require.ErrorIs(t, err, v1alpha1.ErrInvalidMarker)
		})
	}
}

func TestManagementOf_OWN3_AClusterOwnedObjectCarryingASourceIsRefused(t *testing.T) {
	_, annotations := controllerMarker()
	for key, value := range annotations {
		t.Run(key, func(t *testing.T) {
			_, err := v1alpha1.ManagementOf(object(nil, map[string]string{key: value}))
			require.ErrorIs(t, err, v1alpha1.ErrInvalidMarker)
		})
	}
}

func TestMarkControlled_WritesTheMarkerManagementOfReads(t *testing.T) {
	bot := object(map[string]string{v1alpha1.LabelManagedBy: v1alpha1.ManagedByCluster, "team": "game"}, nil)
	s := v1alpha1.Source{Controller: "example", Record: "record-42", Generation: 3}
	require.NoError(t, v1alpha1.MarkControlled(bot, s))

	m, err := v1alpha1.ManagementOf(bot)
	require.NoError(t, err)
	got, controlled := m.Source()
	require.True(t, controlled)
	assert.Equal(t, s, got)
	assert.Equal(t, "game", bot.Labels["team"])
}

func TestMarkControlled_RefusesAMalformedSource(t *testing.T) {
	for name, s := range map[string]v1alpha1.Source{
		"no generation":       {Controller: "example", Record: "record-42"},
		"the cluster's name":  {Controller: v1alpha1.ManagedByCluster, Record: "record-42", Generation: 1},
		"a name no DNS label": {Controller: "Example", Record: "record-42", Generation: 1},
	} {
		t.Run(name, func(t *testing.T) {
			bot := object(nil, nil)
			err := v1alpha1.MarkControlled(bot, s)
			require.ErrorIs(t, err, v1alpha1.ErrInvalidMarker)
			assert.Empty(t, bot.Labels)
		})
	}
}
