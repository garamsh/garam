// Package releaseversion decides which versions a release of this project may carry (ADR 0133):
// H.M.L, and before it H.M.L-dev.N or H.M.L-rc.N. It is the one place the three forms are
// spelled; .github/workflows/operator-release.yml (through hack/releasetag) and hack/imageref both read it.
package releaseversion

import (
	"fmt"
	"regexp"
	"strings"
)

// form is a release's version: H.M.L, or H.M.L with a -dev.N or -rc.N suffix, where H, M and L count
// from 0 and N from 1, none written with a leading zero.
var form = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-(dev|rc)\.[1-9][0-9]*)?$`)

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
		return "", fmt.Errorf("tag %q is not bot/operator/vH.M.L, bot/operator/vH.M.L-dev.N or bot/operator/vH.M.L-rc.N, "+
			"where N counts from 1 and no number has a leading zero (ADR 0133)", tag)
	}
	return version, nil
}
