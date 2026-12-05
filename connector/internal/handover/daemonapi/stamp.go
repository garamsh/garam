package daemonapi

import (
	"crypto/rand"
	"encoding/json"
	"strconv"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/garamsh/garam/connector/internal/declaration"
	"github.com/garamsh/garam/lib/errorx"
)

// writeAnnotation holds a value made for each write of an object. The
// place answers no uid (interface 12), so this is what tells the object
// written here from one made again under its name.
const writeAnnotation = "connector.garam.sh/write"

// stamped answers object carrying a new write annotation.
func stamped(object []byte) (json.RawMessage, error) {
	var read unstructured.Unstructured
	if err := json.Unmarshal(object, &read.Object); err != nil {
		return nil, errorx.Wrap(declaration.ErrInvalidObject,
			"the object does not parse")
	}
	annotations := read.GetAnnotations()
	if annotations == nil {
		annotations = map[string]string{}
	}
	annotations[writeAnnotation] = rand.Text()
	read.SetAnnotations(annotations)
	out, err := json.Marshal(read.Object)
	if err != nil {
		return nil, errorx.Wrap(err, "encode an object", errorx.KindInternal)
	}
	return out, nil
}

// Stamp answers what stays the same of an object of the place's until
// it is written or made again: its generation, which moves on a change
// of spec alone (interface 12 DMN-1), and its write annotation. It is
// empty for an object that carries no such annotation.
func Stamp(object json.RawMessage) string {
	// An unstructured decode through encoding/json reads a number as a
	// float, which its GetGeneration answers 0 for.
	var read struct {
		Metadata struct {
			Generation  int64             `json:"generation"`
			Annotations map[string]string `json:"annotations"`
		} `json:"metadata"`
	}
	if json.Unmarshal(object, &read) != nil {
		return ""
	}
	write := read.Metadata.Annotations[writeAnnotation]
	if write == "" {
		return ""
	}
	return strconv.FormatInt(read.Metadata.Generation, 10) + "/" + write
}
