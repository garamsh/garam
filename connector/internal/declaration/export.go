package declaration

import "encoding/json"

// Admit holds a declared object to DECL-7 to DECL-9 and answers its
// kind, namespace and name. A refusal wraps ErrInvalidObject.
func Admit(object json.RawMessage) (kind, namespace, name string, err error) {
	t, err := admit(object)
	return t.kind, t.namespace, t.name, err
}

// Mark answers object owned by garam under marker (DECL-11). A refusal
// wraps ErrInvalidObject.
func Mark(object json.RawMessage, marker Marker) ([]byte, error) {
	return mark(object, marker)
}
