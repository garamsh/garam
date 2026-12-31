package v1alpha1

import (
	"bytes"
	"encoding/json"
	"maps"
	"reflect"
	"slices"
	"strings"

	declaration "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
)

// ChangedFields names what differs between the labels, annotations and spec of two Bots, and what their old
// forms hold beside them, by the names of the schema alone (CHG-2): it stops at a map and at a list, whose
// keys and values are what someone wrote.
func ChangedFields(was, is *declaration.Bot, wasOld, isOld OldForm) []string {
	var fields []string
	for name, pair := range map[string][2]map[string]string{
		"metadata.labels":      {was.Labels, is.Labels},
		"metadata.annotations": {was.Annotations, is.Annotations},
	} {
		if !maps.Equal(pair[0], pair[1]) {
			fields = append(fields, name)
		}
	}
	diffFields("spec", reflect.ValueOf(was.Spec), reflect.ValueOf(is.Spec), &fields)
	// The classes and the pool are named beside the Bot (oldform.go).
	if !maps.Equal(wasOld.Classes, isOld.Classes) {
		fields = append(fields, "spec.workspaces")
	}
	if wasOld.Pool != isOld.Pool {
		fields = append(fields, "spec.pool")
	}
	slices.Sort(fields)

	return slices.Compact(fields)
}

// diffFields adds to fields each field under path at which was and is differ.
func diffFields(path string, was, is reflect.Value, fields *[]string) {
	t := was.Type()
	marshaler := reflect.TypeFor[json.Marshaler]()
	whole := t.Implements(marshaler) || reflect.PointerTo(t).Implements(marshaler)
	switch {
	case !whole && t.Kind() == reflect.Pointer && !was.IsNil() && !is.IsNil():
		diffFields(path, was.Elem(), is.Elem(), fields)
	case !whole && t.Kind() == reflect.Struct:
		for i := range t.NumField() {
			field := t.Field(i)
			name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
			switch {
			case !field.IsExported() || name == "-":
				continue
			case name == "" && field.Anonymous:
				diffFields(path, was.Field(i), is.Field(i), fields)
				continue
			case name == "":
				name = field.Name
			}
			diffFields(path+"."+name, was.Field(i), is.Field(i), fields)
		}
	case !bytes.Equal(fieldValue(was), fieldValue(is)):
		*fields = append(*fields, path)
	}
}

// fieldValue is v as JSON, with everything empty the same.
func fieldValue(v reflect.Value) []byte {
	held := reflect.New(v.Type())
	held.Elem().Set(v)
	raw, err := json.Marshal(held.Interface())
	if err != nil {
		return []byte(err.Error())
	}
	switch string(raw) {
	case "null", "[]", "{}", `""`:
		return nil
	}

	return raw
}
