package manifest

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"k8s.io/kube-openapi/pkg/validation/spec"

	"github.com/garamsh/garam/bot/api/declaration/v1alpha1"
)

// TestRules_EveryRuleOfTheDefinitionsHasAnImplementation holds the file form to the API server: a
// rule added to a definition without a Go counterpart fails here rather than refusing every object.
func TestRules_EveryRuleOfTheDefinitionsHasAnImplementation(t *testing.T) {
	found := map[string]bool{}
	for _, schema := range kindSchemas {
		collectRules(schema, found)
	}
	// The control: the walk finds the rules the definitions are known to carry.
	assert.True(t, found["has(self.ref) != has(self.template)"])
	assert.True(t, found["!(has(self.secretRef) && has(self.federated))"])
	for rule := range found {
		if !transitions[rule] {
			assert.Contains(t, rules, rule)
		}
	}
	for rule := range transitions {
		assert.True(t, found[rule], "transitions holds %q, which no definition carries", rule)
	}
	for rule := range rules {
		assert.True(t, found[rule], "rules holds %q, which no definition carries", rule)
	}
}

func collectRules(schema *spec.Schema, found map[string]bool) {
	validations, _ := schema.Extensions["x-kubernetes-validations"].([]any)
	for _, validation := range validations {
		entry, _ := validation.(map[string]any)
		rule, _ := entry["rule"].(string)
		found[rule] = true
	}
	for _, property := range schema.Properties {
		collectRules(&property, found)
	}
	if schema.Items != nil && schema.Items.Schema != nil {
		collectRules(schema.Items.Schema, found)
	}
}

func TestCheckChange_KeepsWhetherABotIsConfined_CONF1(t *testing.T) {
	bot := func(confined bool, soul string) *v1alpha1.Bot {
		b := &v1alpha1.Bot{}
		b.Spec.Agent.Confined, b.Spec.Persona.Soul = confined, soul
		return b
	}

	assert.Error(t, CheckChange(bot(false, ""), bot(true, "")))
	assert.Error(t, CheckChange(bot(true, ""), bot(false, "")))
	assert.NoError(t, CheckChange(bot(true, "one"), bot(true, "two")))
	assert.NoError(t, CheckChange(&v1alpha1.Workspace{}, &v1alpha1.Workspace{}))
}

func TestCheckChange_KeepsWhichBotABotWorksFor_WORK1(t *testing.T) {
	bot := func(worksFor *v1alpha1.WorksFor) *v1alpha1.Bot {
		return &v1alpha1.Bot{Spec: v1alpha1.BotSpec{WorksFor: worksFor}}
	}
	worker := v1alpha1.WorksFor{Bot: "ada", As: v1alpha1.WorksAsWorker}
	same, otherBot, otherAs := worker, worker, worker
	otherBot.Bot, otherAs.As = "bob", v1alpha1.WorksAsChat

	assert.NoError(t, CheckChange(bot(&worker), bot(&same)))
	assert.Error(t, CheckChange(bot(&worker), bot(&otherBot)))
	assert.Error(t, CheckChange(bot(&worker), bot(&otherAs)))
	assert.Error(t, CheckChange(bot(&worker), bot(nil)))
	assert.Error(t, CheckChange(bot(nil), bot(&worker)))
}
