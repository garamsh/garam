// Package releaseversion decides which versions a release of this project may carry (ADR 0130):
// 0.1.N, and before it 0.1.N-dev.M or 0.1.N-rc.M. It is the one place the three forms are
// spelled; .github/workflows/operator-release.yml (through hack/releasetag) and hack/imageref both read it.
package releaseversion

import (
	"fmt"
	"regexp"
	"strings"
)

// form is a release's version: 0.1.N, or 0.1.N with a -dev.M or -rc.M suffix, where N counts from 0
// and M from 1, neither written with a leading zero.
var form = regexp.MustCompile(`^0\.1\.(0|[1-9][0-9]*)(-(dev|rc)\.[1-9][0-9]*)?$`)

// Valid reports whether version is one of the three forms a release carries, and so one of the three
// an image of that release is tagged with.
func Valid(version string) bool {
	return form.MatchString(version)
}

// tagPrefix is what a release tag carries before its version: the operator's tag namespace in a
// repository whose other components tag v<version> of their own.
const tagPrefix = "bot/operator/v"

// FromTag answers the version a git tag names, which is the tag without its leading bot/operator/v, or an
// error naming why the tag is not a release.
func FromTag(tag string) (string, error) {
	version, ok := strings.CutPrefix(tag, tagPrefix)
	if !ok || !Valid(version) {
		return "", fmt.Errorf("tag %q is not bot/operator/v0.1.N, bot/operator/v0.1.N-dev.M or bot/operator/v0.1.N-rc.M, "+
			"where M counts from 1 and neither number has a leading zero (ADR 0130)", tag)
	}
	return version, nil
}
