package controller

import (
	"encoding/json"
	"flag"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	botv1 "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
)

var updateTemplates = flag.Bool("update-templates", false, "rewrite testdata/bot-templates.json")

// A Bot's Pod is replaced when its template changes, which cuts the work it is doing. So a change to
// the template is made on purpose: rewrite the file with -update-templates and say in the pull request
// that every running Bot restarts on the upgrade.
func TestApplyStatefulSet_TheTemplateIsThePreviousVersionsByteForByte(t *testing.T) {
	r := &BotReconciler{
		Image: "registry.test/bot:v1", Release: "v1",
		TrustNamespace: "release", TrustConfigMap: "trust", TrustKey: trustKeyForTest,
		ConnectorURL: "https://connector.release.svc:8443", Audience: "connector", WorkspaceAudience: "workspace",
	}
	bot := &botv1.Bot{ObjectMeta: metav1.ObjectMeta{Name: "writer", Namespace: "work"}}
	bound := &botController{binding: &ControllerBinding{
		Name: "garam", MessageSourceURL: "https://garam.test/messages", MessageOrigin: "https://garam.test",
		HTTPSProxy: "http://proxy.test:3128", NoProxy: "connector.release.svc",
	}}
	templates := map[string]any{}
	for name, c := range map[string]struct {
		connector  bool
		controller *botController
		subjects   []toolSubject
	}{
		"no connector":       {},
		"connector":          {connector: true},
		"bound to a binding": {connector: true, controller: bound, subjects: []toolSubject{{name: "tool", audience: "https://tool.test"}}},
	} {
		set := &appsv1.StatefulSet{}
		r.applyStatefulSet(bot, set, c.connector, c.controller, c.subjects, "digest")
		templates[name] = set.Spec.Template
	}
	got, err := json.MarshalIndent(templates, "", "  ")
	require.NoError(t, err)
	const golden = "testdata/bot-templates.json"
	if *updateTemplates {
		require.NoError(t, os.WriteFile(golden, append(got, '\n'), 0o600))
	}
	want, err := os.ReadFile(golden)
	require.NoError(t, err)
	assert.Equal(t, string(want), string(got)+"\n")
}
