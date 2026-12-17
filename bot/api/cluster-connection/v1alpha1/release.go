package v1alpha1

import (
	"strconv"
	"strings"
)

// DefinitionsRelease is REP-12's connector.definitions.release of the releases of interface 1 that the
// declared kinds' definitions carry, one for each kind read: the lowest of them. It answers false where
// carried is empty or any of it is not a release <major>.<minor>.<patch> of whole numbers, written with no
// sign and no leading zero. A client that could not read every declared kind's definition sends none.
func DefinitionsRelease(carried []string) (string, bool) {
	var lowest string
	var lowestParts [3]int
	for _, release := range carried {
		parts, ok := releaseParts(release)
		if !ok {
			return "", false
		}
		if lowest == "" || before(parts, lowestParts) {
			lowest, lowestParts = release, parts
		}
	}
	return lowest, lowest != ""
}

func releaseParts(release string) ([3]int, bool) {
	var parts [3]int
	fields := strings.Split(release, ".")
	if len(fields) != len(parts) {
		return parts, false
	}
	for i, field := range fields {
		n, err := strconv.Atoi(field)
		if err != nil || n < 0 || strconv.Itoa(n) != field {
			return parts, false
		}
		parts[i] = n
	}
	return parts, true
}

func before(a, b [3]int) bool {
	for i := range a {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return false
}
