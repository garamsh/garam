package sandboxworkspace

import "maps"

// templateChanged says whether the Sandbox's Pod template current differs from next in a field this
// provider writes: one that next holds, or that before, the template of the spec the Sandbox records,
// held. What others put into current, the API server's defaults among them, is not compared, and nor is
// the affinity, which MICA sets to keep a suspended Sandbox on its snapshot's node.
func templateChanged(current, before, next map[string]any) bool {
	return differs(current, withoutAffinity(before), withoutAffinity(next))
}

func withoutAffinity(template map[string]any) map[string]any {
	spec, ok := template["spec"].(map[string]any)
	if !ok {
		return template
	}
	spec = maps.Clone(spec)
	delete(spec, "affinity")
	out := maps.Clone(template)
	out["spec"] = spec

	return out
}

// differs compares current with next over the fields of before and next. A list whose items have names
// is compared item by item under those names, any other list by position.
func differs(current, before, next any) bool {
	switch want := next.(type) {
	case map[string]any:
		have, _ := current.(map[string]any)
		was, _ := before.(map[string]any)
		keys := maps.Clone(want)
		maps.Copy(keys, was)
		for k := range keys {
			if differs(have[k], was[k], want[k]) {
				return true
			}
		}

		return false
	case []any:
		have, _ := current.([]any)
		was, _ := before.([]any)
		if isNamed(want) || isNamed(was) {
			return differs(byName(have), byName(was), byName(want))
		}
		if len(have) != len(want) {
			return true
		}
		for i := range want {
			var old any
			if i < len(was) {
				old = was[i]
			}
			if differs(have[i], old, want[i]) {
				return true
			}
		}

		return false
	case nil:
		// The field is one before held and next does not.
		switch before.(type) {
		case map[string]any:
			return differs(current, before, map[string]any{})
		case []any:
			return differs(current, before, []any{})
		case nil:
			return false
		}

		return current != nil
	default:
		// The API's JSON and the converter give one number different types.
		if want, ok := number(next); ok {
			have, ok := number(current)

			return !ok || have != want
		}

		return current != next
	}
}

func number(v any) (float64, bool) {
	switch n := v.(type) {
	case int:
		return float64(n), true
	case int32:
		return float64(n), true
	case int64:
		return float64(n), true
	case float64:
		return n, true
	}

	return 0, false
}

func isNamed(list []any) bool {
	if len(list) == 0 {
		return false
	}
	item, _ := list[0].(map[string]any)
	_, ok := item["name"].(string)

	return ok
}

func byName(list []any) map[string]any {
	out := make(map[string]any, len(list))
	for _, v := range list {
		item, _ := v.(map[string]any)
		if name, ok := item["name"].(string); ok {
			out[name] = item
		}
	}

	return out
}
