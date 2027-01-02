package githubread

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// workflowPath is where a workflow of a repository's own stands.
var workflowPath = regexp.MustCompile(`^\.github/workflows/[A-Za-z0-9._-]{1,200}\.ya?ml$`)

// events begin a run that nobody who may not write words: a run of any
// other event keeps its log (ADR-0506 decision 3).
var events = []string{"push", "pull_request", "merge_group", "schedule", "workflow_dispatch"}

// quiet answers the workflows of repository that those events alone
// begin, which are the ones allowed until the owner chooses.
func (s session) quiet(ctx context.Context, repository string) ([]string, error) {
	var all struct {
		Workflows []struct {
			Path string `json:"path"`
		} `json:"workflows"`
	}
	err := s.read(ctx, &all, of(repository, "actions", "workflows"), url.Values{"per_page": {"100"}})
	if errors.Is(err, errUnshown) || errors.Is(err, errForbidden) {
		return []string{}, nil
	}
	if err != nil {
		return nil, err
	}
	allowed := []string{}
	for _, w := range all.Workflows {
		if !workflowPath.MatchString(w.Path) {
			continue
		}
		file, _, cut, err := s.ask(ctx, http.MethodGet,
			of(repository, append([]string{"contents"}, strings.Split(w.Path, "/")...)...), rawAnswer, nil)
		if errors.Is(err, errUnshown) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !cut && beganQuietly(file) {
			allowed = append(allowed, w.Path)
		}
	}
	return allowed, nil
}

// beganQuietly says whether every event that begins the workflow file
// is one of events. A workflow that another calls runs in that one's
// run.
func beganQuietly(file []byte) bool {
	var workflow struct {
		On yaml.Node `yaml:"on"`
	}
	if err := yaml.Unmarshal(file, &workflow); err != nil {
		return false
	}
	var names []string
	switch on := workflow.On; on.Kind {
	case yaml.ScalarNode:
		names = []string{on.Value}
	case yaml.SequenceNode:
		for _, n := range on.Content {
			names = append(names, n.Value)
		}
	case yaml.MappingNode:
		for i := 0; i < len(on.Content); i += 2 {
			names = append(names, on.Content[i].Value)
		}
	}
	return len(names) > 0 && !slices.ContainsFunc(names, func(n string) bool {
		return n != "workflow_call" && !slices.Contains(events, n)
	})
}
