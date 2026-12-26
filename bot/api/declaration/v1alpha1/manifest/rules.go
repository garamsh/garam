package manifest

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/kube-openapi/pkg/validation/spec"

	"github.com/garamsh/garam/bot/api/declaration/v1alpha1"
)

// rules holds, for each CEL rule the CustomResourceDefinitions carry, a Go function that admits
// what the rule admits. A rule with no entry here refuses every object it applies to.
var rules = map[string]func(self any) bool{
	"has(self.ref) != has(self.template)": func(self any) bool {
		object, _ := self.(map[string]any)
		_, ref := object["ref"]
		_, template := object["template"]

		return ref != template
	},
	"self.indexOf('/') <= 253 && self.size() - self.indexOf('/') - 1 <= 253": func(self any) bool {
		ref, _ := self.(string)
		slash := strings.Index(ref, "/")

		return slash <= 253 && len(ref)-slash-1 <= 253
	},
	"!self.endsWith('/.') && !self.endsWith('/..')": func(self any) bool {
		ref, _ := self.(string)

		return !strings.HasSuffix(ref, "/.") && !strings.HasSuffix(ref, "/..")
	},
	"!has(self.config) || self.config.map(f, size(bytes(f.content))).sum() <= 196608": func(self any) bool {
		object, _ := self.(map[string]any)
		files, _ := object["config"].([]any)
		total := 0
		for _, file := range files {
			entry, _ := file.(map[string]any)
			content, _ := entry["content"].(string)
			total += len(content)
		}

		return total <= 196608
	},
	"size(bytes(self)) <= 65536": func(self any) bool {
		text, _ := self.(string)

		return len(text) <= 65536
	},
	"!has(self.pool) || !has(self.placement) || self.placement != 'Dedicated'": func(self any) bool {
		object, _ := self.(map[string]any)
		_, pool := object["pool"]
		placement, _ := object["placement"].(string)

		return !pool || placement != "Dedicated"
	},
	"!has(self.agent.confined) || !self.agent.confined || (has(self.permissions) && has(self.permissions.egress) && self.permissions.egress.size() > 0)": func(self any) bool {
		object, _ := self.(map[string]any)
		agent, _ := object["agent"].(map[string]any)
		confined, _ := agent["confined"].(bool)
		permissions, _ := object["permissions"].(map[string]any)
		egress, _ := permissions["egress"].([]any)

		return !confined || len(egress) > 0
	},
	"!has(self.agent.confined) || !self.agent.confined || !has(self.screenTargets) || self.screenTargets.size() == 0": func(self any) bool {
		object, _ := self.(map[string]any)
		agent, _ := object["agent"].(map[string]any)
		confined, _ := agent["confined"].(bool)
		screens, _ := object["screenTargets"].([]any)

		return !confined || len(screens) == 0
	},
	"quantity(string(self.cpu)).isGreaterThan(quantity('0')) && quantity(string(self.memory)).isGreaterThan(quantity('0')) && quantity(string(self.disk)).isGreaterThan(quantity('0'))": func(self any) bool {
		object, _ := self.(map[string]any)
		for _, name := range []string{"cpu", "memory", "disk"} {
			value, err := resource.ParseQuantity(fmt.Sprint(object[name]))
			if err != nil || value.Sign() <= 0 {
				return false
			}
		}

		return true
	},
	"!has(self.agent.confined) || !self.agent.confined || !has(self.permissions) || !has(self.permissions.internet) || self.permissions.internet != 'Open'": func(self any) bool {
		object, _ := self.(map[string]any)
		agent, _ := object["agent"].(map[string]any)
		confined, _ := agent["confined"].(bool)
		permissions, _ := object["permissions"].(map[string]any)

		return !confined || permissions["internet"] != "Open"
	},
	"!has(self.cpu) || (type(self.cpu) == int ? self.cpu > 0 : quantity(self.cpu).isGreaterThan(quantity('0')))":             positiveWhereSet("cpu"),
	"!has(self.memory) || (type(self.memory) == int ? self.memory > 0 : quantity(self.memory).isGreaterThan(quantity('0')))": positiveWhereSet("memory"),
	"!has(self.disk) || (type(self.disk) == int ? self.disk > 0 : quantity(self.disk).isGreaterThan(quantity('0')))":         positiveWhereSet("disk"),
	"!(has(self.secretRef) && has(self.federated))": func(self any) bool {
		object, _ := self.(map[string]any)
		_, secretRef := object["secretRef"]
		_, federated := object["federated"]

		return !secretRef || !federated
	},
	"!(has(self.secretRef) || has(self.federated)) || has(self.server)": func(self any) bool {
		object, _ := self.(map[string]any)
		_, secretRef := object["secretRef"]
		_, federated := object["federated"]
		_, server := object["server"]

		return !secretRef && !federated || server
	},
	"!has(self.tools) || self.tools.all(t, !has(t.secretRef) || (has(self.secrets) && t.secretRef in self.secrets))": func(self any) bool {
		object, _ := self.(map[string]any)
		tools, _ := object["tools"].([]any)
		secrets, _ := object["secrets"].([]any)
		for _, tool := range tools {
			entry, _ := tool.(map[string]any)
			ref, ok := entry["secretRef"]
			if ok && !slices.Contains(secrets, ref) {
				return false
			}
		}

		return true
	},
	"!self.matches('^https://(([^/:]*[.])?localhost|[^/:]*[.](svc|cluster[.]local|internal))([:/].*)?$')": func(self any) bool {
		text, _ := self.(string)

		return !placeHost.MatchString(text)
	},
	"self.kind == 'desktop' ? has(self.placement) : !has(self.placement)": func(self any) bool {
		object, _ := self.(map[string]any)
		kind, _ := object["kind"].(string)
		_, placement := object["placement"]

		return placement == (kind == "desktop")
	},
	"self.all(a, self.filter(b, b.kind == a.kind && (has(a.placement) ? a.placement : '') == (has(b.placement) ? b.placement : '')).size() == 1)": func(self any) bool {
		targets, _ := self.([]any)
		seen := map[string]bool{}
		for _, target := range targets {
			entry, _ := target.(map[string]any)
			kind, _ := entry["kind"].(string)
			placement, _ := entry["placement"].(string)
			key := kind + "/" + placement
			if seen[key] {
				return false
			}
			seen[key] = true
		}

		return true
	},
	"duration(self.sleepAfter) > duration('0s')": func(self any) bool {
		object, _ := self.(map[string]any)
		text, _ := object["sleepAfter"].(string)
		sleepAfter, err := time.ParseDuration(text)

		return err == nil && sleepAfter > 0
	},
}

// positiveWhereSet admits an object whose quantity of name is absent or more than zero.
func positiveWhereSet(name string) func(self any) bool {
	return func(self any) bool {
		object, _ := self.(map[string]any)
		asked, present := object[name]
		if !present {
			return true
		}
		value, err := resource.ParseQuantity(fmt.Sprint(asked))

		return err == nil && value.Sign() > 0
	}
}

// placeHost matches a URL whose host is one of the place's own network: localhost, *.svc,
// *.cluster.local or *.internal.
var placeHost = regexp.MustCompile(`^https://(([^/:]*\.)?localhost|[^/:]*\.(svc|cluster\.local|internal))([:/].*)?$`)

// errNoRule is the refusal of a CEL rule rules does not hold.
var errNoRule = errors.New("the rule has no implementation in this reader")

// transitions are the CEL rules of a change, which hold between an object and the one it takes the place
// of, so no one object breaks them. CheckChange has the same rules.
var transitions = map[string]bool{
	"(has(self.agent.confined) && self.agent.confined) == (has(oldSelf.agent.confined) && oldSelf.agent.confined)": true,
}

// CheckChange refuses next as what becomes of the object old: a Bot is confined from its first
// declaration to its last, since what a workspace holds from before would run in it (CONF-1).
func CheckChange(old, next Object) error {
	was, wasBot := old.(*v1alpha1.Bot)
	is, isBot := next.(*v1alpha1.Bot)
	if wasBot && isBot && was.Spec.Agent.Confined != is.Spec.Agent.Confined {
		return errors.New("spec: whether a bot is confined does not change: make another bot")
	}

	return nil
}

// checkRules applies each CEL rule the schema attaches to a value present in value.
func checkRules(schema *spec.Schema, value any, path string) []error {
	var problems []error
	validations, _ := schema.Extensions["x-kubernetes-validations"].([]any)
	for _, validation := range validations {
		entry, _ := validation.(map[string]any)
		rule, _ := entry["rule"].(string)
		message, _ := entry["message"].(string)
		admit, known := rules[rule]
		switch {
		case transitions[rule]:
		case !known:
			problems = append(problems, fmt.Errorf("%s: %q: %w", path, rule, errNoRule))
		case !admit(value):
			problems = append(problems, fmt.Errorf("%s: %s", path, message))
		}
	}
	switch value := value.(type) {
	case map[string]any:
		for name, property := range schema.Properties {
			if child, present := value[name]; present {
				problems = append(problems, checkRules(&property, child, join(path, name))...)
			}
		}
	case []any:
		if schema.Items != nil && schema.Items.Schema != nil {
			for i, item := range value {
				problems = append(problems, checkRules(schema.Items.Schema, item, path+"["+strconv.Itoa(i)+"]")...)
			}
		}
	}

	return problems
}
