package v1alpha1

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/validation"
)

// The ownership marker an object of a declared kind carries in its metadata.
const (
	// LabelManagedBy is the label naming the object's owner: ManagedByCluster, or the name of the
	// controller binding whose controller applied it. An object without it is the execution place's
	// own, at a cluster, a PC or a mvmd-host place alike.
	LabelManagedBy = "bot.garam.sh/managed-by"
	// AnnotationSource is the controller's own record of a controller-owned object, opaque to the
	// place.
	AnnotationSource = "bot.garam.sh/source"
	// AnnotationSourceGeneration is the generation of that record, a decimal integer from 1.
	AnnotationSourceGeneration = "bot.garam.sh/source-generation"
)

// ManagedByCluster is the LabelManagedBy value of the execution place's own object, whatever kind
// of place it is: the object is written there, by hand, from a file or by GitOps. It names no
// controller binding.
const ManagedByCluster = "cluster"

// ErrInvalidMarker is returned for an object whose ownership marker is malformed.
var ErrInvalidMarker = errors.New("invalid ownership marker")

// maxSourceLength bounds a source.
const maxSourceLength = 256

// Source is where a controller-owned object comes from.
type Source struct {
	// Controller is the name of the controller binding whose controller applied the object, a DNS
	// label other than ManagedByCluster.
	Controller string
	// Record is the controller's own record of the object, opaque to the place.
	Record string
	// Generation is the record's generation, from 1.
	Generation int64
}

// Management is an object's parsed ownership marker.
type Management struct {
	source *Source
}

// Controller returns the name of the controller binding a controller-owned object names, and ""
// for the place's own.
func (m Management) Controller() string {
	if m.source == nil {
		return ""
	}

	return m.source.Controller
}

// Source returns where a controller-owned object comes from, and false for the place's own.
func (m Management) Source() (Source, bool) {
	if m.source == nil {
		return Source{}, false
	}

	return *m.source, true
}

// ManagementOf parses obj's ownership marker. A malformed marker returns an error wrapping
// ErrInvalidMarker.
func ManagementOf(obj metav1.Object) (Management, error) {
	annotations := obj.GetAnnotations()
	owner, labelled := obj.GetLabels()[LabelManagedBy]
	if !labelled || owner == ManagedByCluster {
		for _, key := range []string{AnnotationSource, AnnotationSourceGeneration} {
			if _, ok := annotations[key]; ok {
				return Management{}, fmt.Errorf("%w: a cluster-owned object carries %s", ErrInvalidMarker, key)
			}
		}

		return Management{}, nil
	}
	source, err := parseSource(owner, annotations)
	if err != nil {
		return Management{}, err
	}

	return Management{source: &source}, nil
}

// MarkControlled sets obj's ownership marker to s, replacing any marker it carried.
func MarkControlled(obj metav1.Object, s Source) error {
	if err := s.validate(); err != nil {
		return err
	}
	labels := obj.GetLabels()
	if labels == nil {
		labels = map[string]string{}
	}
	labels[LabelManagedBy] = s.Controller
	obj.SetLabels(labels)
	annotations := obj.GetAnnotations()
	if annotations == nil {
		annotations = map[string]string{}
	}
	annotations[AnnotationSource] = s.Record
	annotations[AnnotationSourceGeneration] = strconv.FormatInt(s.Generation, 10)
	obj.SetAnnotations(annotations)

	return nil
}

func parseSource(controller string, annotations map[string]string) (Source, error) {
	values := make(map[string]string, 2)
	for _, key := range []string{AnnotationSource, AnnotationSourceGeneration} {
		value, ok := annotations[key]
		if !ok {
			return Source{}, fmt.Errorf("%w: a controller-owned object lacks %s", ErrInvalidMarker, key)
		}
		values[key] = value
	}
	generation, err := strconv.ParseInt(values[AnnotationSourceGeneration], 10, 64)
	// The round trip refuses a sign or leading zeros, so one generation has one spelling.
	if err != nil || strconv.FormatInt(generation, 10) != values[AnnotationSourceGeneration] {
		return Source{}, fmt.Errorf("%w: %s is %q, not a decimal integer", ErrInvalidMarker, AnnotationSourceGeneration, values[AnnotationSourceGeneration])
	}
	s := Source{Controller: controller, Record: values[AnnotationSource], Generation: generation}
	if err := s.validate(); err != nil {
		return Source{}, err
	}

	return s, nil
}

func (s Source) validate() error {
	if s.Controller == ManagedByCluster || len(validation.IsDNS1123Label(s.Controller)) > 0 {
		return fmt.Errorf("%w: %s is %q, not %q or a controller binding's name, a DNS label", ErrInvalidMarker, LabelManagedBy, s.Controller, ManagedByCluster)
	}
	if s.Record == "" || len(s.Record) > maxSourceLength || strings.ContainsFunc(s.Record, notVisibleASCII) {
		return fmt.Errorf("%w: %s is %q, not 1 to %d visible ASCII characters", ErrInvalidMarker, AnnotationSource, s.Record, maxSourceLength)
	}
	if s.Generation < 1 {
		return fmt.Errorf("%w: %s is %d, not at least 1", ErrInvalidMarker, AnnotationSourceGeneration, s.Generation)
	}

	return nil
}

func notVisibleASCII(r rune) bool {
	return r <= ' ' || r > '~'
}
