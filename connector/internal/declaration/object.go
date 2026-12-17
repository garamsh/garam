package declaration

import (
	"encoding/json"

	declared "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"github.com/garamsh/garam/bot/api/declaration/v1alpha1/manifest"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/garamsh/garam/lib/errorx"
)

// target is where a declaration's object goes.
type target struct{ kind, namespace, name string }

// admit holds a declared object to DECL-7 to DECL-9 by interface 1's
// own parser, and answers where it goes.
func admit(object json.RawMessage) (target, error) {
	parsed, err := manifest.Parse(object)
	if err != nil {
		return target{}, errorx.Wrap(ErrInvalidObject, err.Error())
	}
	if parsed.GetNamespace() == "" {
		return target{}, errorx.Wrap(ErrInvalidObject,
			"metadata.namespace is missing")
	}
	return target{kind: parsed.GetObjectKind().GroupVersionKind().Kind,
		namespace: parsed.GetNamespace(), name: parsed.GetName()}, nil
}

// mark answers object owned by garam under marker (DECL-11), with
// every other member kept as written: interface 1's marker naming the
// controller binding garam and the object's record at garam, and
// garam's record annotation.
func mark(object json.RawMessage, marker Marker) ([]byte, error) {
	var read unstructured.Unstructured
	if err := json.Unmarshal(object, &read.Object); err != nil {
		return nil, errorx.Wrap(ErrInvalidObject, "the object does not parse")
	}
	source, err := sourceOf(read.GetKind(), marker)
	if err != nil {
		return nil, err
	}
	err = declared.MarkControlled(&read, declared.Source{
		Controller: Controller, Record: source, Generation: marker.Generation})
	if err != nil {
		return nil, errorx.Wrap(ErrInvalidObject, err.Error())
	}
	annotations := read.GetAnnotations()
	annotations[AnnotationRecord] = marker.Record
	read.SetAnnotations(annotations)
	marked, err := json.Marshal(read.Object)
	if err != nil {
		return nil, errorx.Wrap(err, "encode an object", errorx.KindInternal)
	}
	return marked, nil
}
