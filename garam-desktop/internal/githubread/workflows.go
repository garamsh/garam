package githubread

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// workflowPath is where a workflow of a repository's own stands.
var workflowPath = regexp.MustCompile(`^\.github/workflows/[A-Za-z0-9._-]{1,200}\.ya?ml$`)

// events begin a run that nobody who may not write words: a run of any
// other event keeps its log (ADR-0506 decision 3).
var events = []string{"push", "pull_request", "merge_group", "schedule", "workflow_dispatch"}

// listed is the most workflows of a repository a pick looks at.
const listed = 100

// quiet answers the workflows of repository that those events alone
// begin, a schedule left out, which are the ones allowed until the owner
// chooses, and how many workflows it did not look at.
func (s session) quiet(ctx context.Context, repository string) (allowed []string, unread int, err error) {
	var all struct {
		Total     int `json:"total_count"`
		Workflows []struct {
			Path string `json:"path"`
		} `json:"workflows"`
	}
	err = s.read(ctx, &all, of(repository, "actions", "workflows"), url.Values{"per_page": {strconv.Itoa(listed)}})
	if errors.Is(err, errUnshown) || errors.Is(err, errForbidden) {
		return []string{}, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	allowed = []string{}
	for _, w := range all.Workflows {
		if !workflowPath.MatchString(w.Path) {
			continue
		}
		file, _, cut, err := s.ask(ctx, http.MethodGet,
			of(repository, append([]string{"contents"}, strings.Split(w.Path, "/")...)...), rawAnswer, nil)
		if errors.Is(err, errUnshown) || errors.Is(err, errForbidden) {
			continue
		}
		if err != nil {
			return nil, 0, err
		}
		if !cut && beganQuietly(file) {
			allowed = append(allowed, w.Path)
		}
	}
	return allowed, max(all.Total-len(all.Workflows), 0), nil
}

// beganQuietly says whether every event that begins the workflow file
// is one of events and none is a schedule, whose runs often print what
// strangers wrote in issues. A workflow that another calls runs in that
// one's run.
func beganQuietly(file []byte) bool {
	var workflow struct {
		On yaml.Node `yaml:"on"`
	}
	if err := yaml.Unmarshal(file, &workflow); err != nil {
		return false
	}
	var named []*yaml.Node
	switch on := workflow.On; on.Kind {
	case yaml.ScalarNode:
		named = []*yaml.Node{&on}
	case yaml.SequenceNode:
		named = on.Content
	case yaml.MappingNode:
		for i := 0; i < len(on.Content); i += 2 {
			named = append(named, on.Content[i])
		}
	}
	return len(named) > 0 && !slices.ContainsFunc(named, func(n *yaml.Node) bool {
		// An alias's value is the name of its anchor, not of an event.
		return n.Kind != yaml.ScalarNode ||
			n.Value != "workflow_call" && (n.Value == "schedule" || !slices.Contains(events, n.Value))
	})
}
