// Command imageref refuses an image reference ADR 0078's tag rule forbids a push of (#401). Under
// garam/bot/operator-<image> the tag decides: a release version (0.1.0-dev.N, 0.1.0-rc.N or 0.1.0, ADR 0081)
// only in the repository's .github/workflows/operator-release.yml run for the git tag bot/operator/v<version>,
// or the 12-hex commit hash alone. The connector chart's repository, garam/charts/garam-connector, takes
// a release version in that run and nothing else, since a chart has no development form (ADR 0118).
// Every Makefile target that pushes, and operator-release.yml before its push, runs it on the reference.
//
// It stops mistakes, not a determined pusher: GITHUB_WORKFLOW_REF is set by the Actions runner, and a
// local shell that exports it by hand passes. What stops the rest is IAM: which principals may write
// to garam/bot/ is garamsh/aurora's.
//
// The reference is parsed with github.com/distribution/reference, the parser the docker CLI applies,
// rather than a second reading of its syntax.
package main

import (
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"

	"github.com/distribution/reference"

	"github.com/garamsh/garam/bot/operator/hack/releaseversion"
)

const (
	// publishingRepository is the prefix of the operator's image repositories, each holding its release and
	// development images alike (ADR 0078, garam-bot ADR 0041). garam-bot's other images under garam/bot/
	// follow the root's release rule, not this one.
	publishingRepository = "garam/bot/operator-"
	// chartRepository is the connector chart's repository, which only a release publishes to (ADR 0118).
	chartRepository = "garam/charts/garam-connector"
	// releaseWorkflow is GITHUB_WORKFLOW_REF's value in a release run, up to the tag's version.
	releaseWorkflow = "garamsh/garam/.github/workflows/operator-release.yml@refs/tags/bot/operator/v"
)

var (
	// commitHash is the 12-hex abbreviated hash a development image is tagged with (ADR 0067).
	commitHash = regexp.MustCompile(`^[0-9a-f]{12}$`)
)

func main() {
	os.Exit(run(os.Args[1:], os.Getenv("GITHUB_WORKFLOW_REF"), os.Stdout, os.Stderr))
}

// run checks the one reference in args, and answers the exit code: 0 when a push of it is allowed,
// 1 otherwise.
func run(args []string, workflowRef string, out, errOut io.Writer) int {
	if len(args) != 1 || args[0] == "" {
		_, _ = fmt.Fprintln(errOut, "image reference: pass exactly one reference to check")
		return 1
	}
	verdict, err := check(args[0], workflowRef)
	if err != nil {
		_, _ = fmt.Fprintf(errOut, "image reference: %s: %v\n", args[0], err)
		return 1
	}
	_, _ = fmt.Fprintf(out, "image reference: %s: %s\n", args[0], verdict)
	return 0
}

// check answers why a push of ref is allowed, or an error naming why it is refused. workflowRef is
// GITHUB_WORKFLOW_REF, empty outside GitHub Actions.
func check(ref, workflowRef string) (string, error) {
	named, err := reference.ParseNormalizedNamed(ref)
	if err != nil {
		return "", fmt.Errorf("not an image reference: %v", err)
	}
	path := reference.Path(named)
	tag := ""
	if tagged, ok := named.(reference.Tagged); ok {
		tag = tagged.Tag()
	}
	if path == chartRepository {
		if releaseversion.Valid(tag) && workflowRef == releaseWorkflow+tag {
			return "a release of the chart, pushed by the release workflow", nil
		}
		return "", fmt.Errorf("%s holds the chart of a release alone: a release version (0.1.0-dev.N, 0.1.0-rc.N "+
			"or 0.1.0) pushed by .github/workflows/operator-release.yml in its run for the git tag "+
			"bot/operator/v<version> (ADR 0081, ADR 0118); install a chart you build from a checkout instead",
			chartRepository)
	}
	if !strings.HasPrefix(path, publishingRepository) {
		return "not under " + publishingRepository + " or " + chartRepository + ", so no rule applies", nil
	}
	switch {
	case releaseversion.Valid(tag):
		if workflowRef == releaseWorkflow+tag {
			return "a release, pushed by the release workflow", nil
		}
		return "", fmt.Errorf("a release version tag is pushed only by .github/workflows/operator-release.yml in its run "+
			"for the git tag operator/v%s (ADR 0078, ADR 0081); push a development image as %s:<12-hex commit hash> instead",
			tag, path)
	case commitHash.MatchString(tag):
		return "a development image", nil
	default:
		return "", fmt.Errorf("a tag under %s is a release version (0.1.0-dev.N, 0.1.0-rc.N or 0.1.0) or a "+
			"development image's 12-hex commit hash alone, with no dev- prefix (ADR 0078, ADR 0081), "+
			"not %q; push %s:<12-hex commit hash> instead",
			publishingRepository, tag, path)
	}
}
