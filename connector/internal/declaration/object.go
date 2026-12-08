package declaration

import (
	"encoding/json"

	declared "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"github.com/garamsh/garam/bot/api/declaration/v1alpha1/manifest"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/garamsh/garam/lib/errorx"
)

// desired is a live declaration as received.
type desired struct {
	generation int64
	object     json.RawMessage
}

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
// every other member kept as written.
func mark(object json.RawMessage, marker Marker) ([]byte, error) {
	var read unstructured.Unstructured
	if err := json.Unmarshal(object, &read.Object); err != nil {
		return nil, errorx.Wrap(ErrInvalidObject, "the object does not parse")
	}
	err := declared.MarkGaramOwned(&read, declared.GaramDeclaration{
		Cluster: marker.Record, ID: marker.ID, Generation: marker.Generation})
	if err != nil {
		return nil, errorx.Wrap(ErrInvalidObject, err.Error())
	}
	marked, err := json.Marshal(read.Object)
	if err != nil {
		return nil, errorx.Wrap(err, "encode an object", errorx.KindInternal)
	}
	return marked, nil
}
