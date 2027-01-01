package bodyadapter_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
)

func TestAdapter_ConfiguresTheBrainWithTheBotsInstructionsAndModel(t *testing.T) {
	r := newRig(t)
	r.session("s")
	r.give("s", "one", chat, "say hello")
	r.done("s", "one")
	r.idle("s")

	configured := r.configured()

	settings := configured.GetPlugins()[0].GetBrain().GetSettings()
	assert.Equal(t, "You are a careful bot.\n\nAnswer briefly.", settings.GetInstructions())
	require.Len(t, settings.GetModels(), 2)
	assert.Equal(t, "the-model", settings.GetModels()[0].GetName())
	assert.Equal(t, "another-model", settings.GetModels()[1].GetName())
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
	require.NoError(t, os.Remove(filepath.Clean(r.config.SpecFile)))
	assert.Error(t, r.adapter().Check(r.spec))
}
