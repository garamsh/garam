package bodyadapter_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/internal/bodyadapter"
)

func TestAdapter_ConfiguresTheBrainWithTheBotsInstructionsAndModel(t *testing.T) {
	r := newRig(t)
	r.session("s")
	r.give("s", "one", chat, "say hello")
	r.done("s", "one")
	r.idle("s")

	configured := r.configured()

	settings := configured.GetPlugins()[0].GetSettings().GetFields()
	told := settings["instructions"].GetStringValue()
	assert.True(t, strings.HasSuffix(told, "\n\nYou are a careful bot.\n\nAnswer briefly."), "its own come last: %s", told)
	models := settings["models"].GetListValue().GetValues()
	require.Len(t, models, 2)
	assert.Equal(t, "the-model", models[0].GetStructValue().GetFields()["name"].GetStringValue())
	assert.Equal(t, "another-model", models[1].GetStructValue().GetFields()["name"].GetStringValue())
}

func TestAdapter_RefusesASessionThatAsksForWhatABodyHasNot(t *testing.T) {
	r := newRig(t)
	for name, change := range map[string]func(*v1alpha1.SessionSpec){
		"confined":      func(s *v1alpha1.SessionSpec) { s.Confined = true },
		"a login":       func(s *v1alpha1.SessionSpec) { s.Model = v1alpha1.Model{UserLogin: true} },
		"config files":  func(s *v1alpha1.SessionSpec) { s.Home.Config = []v1alpha1.HomeFile{{Path: "skills/a", Content: "a"}} },
		"unknown model": func(s *v1alpha1.SessionSpec) { s.Model.Name = "a-model-the-body-has-not" },
	} {
		spec := r.spec
		home := *spec.Home
		spec.Home = &home
		change(&spec)
		assert.Error(t, r.adapter().Check(spec), name)
	}
	// The control: the session as it is, is taken.
	assert.NoError(t, r.adapter().Check(r.spec))
}

func TestReadSpec_RefusesWhatIsNoSpecOfABody(t *testing.T) {
	for name, text := range map[string]string{
		"no JSON":  "name: example",
		"no brain": `{"name":"example","plugins":[{"name":"desk"}]}`,
	} {
		_, err := bodyadapter.ReadSpec(text)
		assert.Error(t, err, name)
	}
}
