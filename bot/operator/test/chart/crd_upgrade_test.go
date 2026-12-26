//go:build chart

package chart

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/util/retry"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
	"sigs.k8s.io/yaml"
)

// before017 holds interface 1's definitions of release 0.17.0, the last with four kinds.
const before017 = "testdata/crds-0.17.0"

// sandboxDefinition stands for agent-sandbox's, which no chart of ours installs.
const sandboxDefinition = `
apiVersion: apiextensions.k8s.io/v1
kind: CustomResourceDefinition
metadata: {name: sandboxes.agents.x-k8s.io}
spec:
  group: agents.x-k8s.io
  scope: Namespaced
  names: {kind: Sandbox, listKind: SandboxList, plural: sandboxes, singular: sandbox}
  versions:
  - name: v1beta1
    served: true
    storage: true
    schema:
      openAPIV3Schema: {type: object, x-kubernetes-preserve-unknown-fields: true}
`

// upgraded are the objects a cluster of release 0.17.0 holds before its definitions are replaced: a
// removed kind's object of each kind, a Bot and a Workspace of the old form, and the bot's Sandbox and data.
var upgraded = []string{
	`{apiVersion: bot.garam.sh/v1alpha1, kind: WorkspaceClass, metadata: {name: standard, namespace: default},
	  spec: {provider: agent-sandbox, resources: {cpu: 1, memory: 2Gi, disk: 2Gi}}}`,
	`{apiVersion: bot.garam.sh/v1alpha1, kind: BotPool, metadata: {name: team, namespace: default},
	  spec: {maxBotsPerPod: 5}}`,
	`{apiVersion: bot.garam.sh/v1alpha1, kind: Bot, metadata: {name: mira, namespace: default},
	  spec: {persona: {role: Lead}, agent: {harness: claude-code}, pool: team,
	    workspaces: [{name: main, template: {class: standard, lifetime: Bot}}]}}`,
	`{apiVersion: bot.garam.sh/v1alpha1, kind: Workspace, metadata: {name: repo, namespace: default},
	  spec: {class: standard}}`,
	`{apiVersion: agents.x-k8s.io/v1beta1, kind: Sandbox, metadata: {name: ws-mira, namespace: default}}`,
	`{apiVersion: v1, kind: PersistentVolumeClaim, metadata: {name: workspace-ws-mira, namespace: default},
	  spec: {accessModes: [ReadWriteOnce], resources: {requests: {storage: 2Gi}}}}`,
}

// TestCRDs_ReplacingTheDefinitionsOf017KeepsEveryObject holds garam ADR 0442 decision 15 on a real API
// server: the chart's definitions are applied over release 0.17.0's as an upgrade applies them, no object is
// made again, the Bot takes the new form in place, and what was removed stays for its administrator.
func TestCRDs_ReplacingTheDefinitionsOf017KeepsEveryObject(t *testing.T) {
	ctx := context.Background()
	c := upgradeCluster(t)
	old := definitionsIn(t, before017)
	for _, definition := range append(old, definitionOf(t, []byte(sandboxDefinition))) {
		must(t, c.Create(ctx, definition))
		established(t, c, definition.Name)
	}
	held := map[string]types.UID{}
	for _, manifest := range upgraded {
		object := objectOf(t, manifest)
		must(t, eventuallyDone(func() error { return c.Create(ctx, object) }))
		held[object.GetKind()] = object.GetUID()
	}

	for _, definition := range definitionsIn(t, filepath.Join(chartDir, "crds")) {
		must(t, retry.RetryOnConflict(retry.DefaultRetry, func() error {
			live := &apiextensionsv1.CustomResourceDefinition{}
			if err := c.Get(ctx, client.ObjectKeyFromObject(definition), live); err != nil {
				return err
			}
			live.Annotations, live.Spec = definition.Annotations, definition.Spec
			return c.Update(ctx, live)
		}))
	}

	// The API server serves the new definition once it refuses a field that definition removed.
	renewed := objectOf(t, `{apiVersion: bot.garam.sh/v1alpha1, kind: Bot, metadata: {name: mira, namespace: default},
	  spec: {persona: {role: Lead}, agent: {harness: claude-code},
	    workspaces: [{name: main, template: {resources: {cpu: "1", disk: 2Gi}, lifetime: Bot}}]}}`)
	stale := objectOf(t, `{apiVersion: bot.garam.sh/v1alpha1, kind: Bot, metadata: {name: stale, namespace: default},
	  spec: {persona: {role: Lead}, agent: {harness: claude-code}, pool: team}}`)
	strict := &client.CreateOptions{DryRun: []string{metav1.DryRunAll}, FieldValidation: metav1.FieldValidationStrict}
	must(t, eventuallyDone(func() error {
		if err := c.Create(ctx, stale.DeepCopy(), strict); err == nil {
			return errStillServed
		}
		return nil
	}))
	must(t, c.Patch(ctx, renewed, client.Apply, //nolint:staticcheck // an unstructured apply
		client.FieldOwner("garam"), client.ForceOwnership))

	for _, manifest := range upgraded {
		object := objectOf(t, manifest)
		must(t, c.Get(ctx, client.ObjectKeyFromObject(object), object))
		if object.GetUID() != held[object.GetKind()] {
			t.Errorf("the %s was made again: UID %s, was %s", object.GetKind(), object.GetUID(), held[object.GetKind()])
		}
	}
	workspaces, _, _ := unstructured.NestedSlice(renewed.Object, "spec", "workspaces")
	if len(workspaces) != 1 {
		t.Fatalf("the Bot has %d workspaces, want 1", len(workspaces))
	}
	template, _, _ := unstructured.NestedMap(workspaces[0].(map[string]any), "template")
	if _, kept := template["class"]; kept || template["resources"] == nil {
		t.Errorf("the Bot's template is %v, want the new form alone", template)
	}
	for _, definition := range old {
		must(t, c.Get(ctx, client.ObjectKeyFromObject(definition), definition))
	}
}

var errStillServed = errors.New("the API server still serves the old definition")

// upgradeCluster is a client of an API server that holds no definition.
func upgradeCluster(t *testing.T) client.Client {
	t.Helper()
	c, _ := upgradeClusterAndConfig(t)
	return c
}

func upgradeClusterAndConfig(t *testing.T) (client.Client, *rest.Config) {
	t.Helper()
	environment := &envtest.Environment{}
	config, err := environment.Start()
	must(t, err)
	t.Cleanup(func() { must(t, environment.Stop()) })
	scheme := runtime.NewScheme()
	must(t, clientgoscheme.AddToScheme(scheme))
	must(t, apiextensionsv1.AddToScheme(scheme))
	c, err := client.New(config, client.Options{Scheme: scheme})
	must(t, err)
	return c, config
}

func definitionsIn(t *testing.T, dir string) []*apiextensionsv1.CustomResourceDefinition {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "*.yaml"))
	must(t, err)
	if len(files) == 0 {
		t.Fatalf("%s holds no definition", dir)
	}
	out := make([]*apiextensionsv1.CustomResourceDefinition, 0, len(files))
	for _, file := range files {
		data, err := os.ReadFile(file)
		must(t, err)
		out = append(out, definitionOf(t, data))
	}
	return out
}

func definitionOf(t *testing.T, data []byte) *apiextensionsv1.CustomResourceDefinition {
	t.Helper()
	definition := &apiextensionsv1.CustomResourceDefinition{}
	must(t, yaml.Unmarshal(data, definition))
	return definition
}

func objectOf(t *testing.T, manifest string) *unstructured.Unstructured {
	t.Helper()
	object := &unstructured.Unstructured{}
	must(t, yaml.Unmarshal([]byte(manifest), &object.Object))
	return object
}

func established(t *testing.T, c client.Client, name string) {
	t.Helper()
	must(t, eventuallyDone(func() error {
		definition := &apiextensionsv1.CustomResourceDefinition{}
		if err := c.Get(context.Background(), client.ObjectKey{Name: name}, definition); err != nil {
			return err
		}
		for _, condition := range definition.Status.Conditions {
			if condition.Type == apiextensionsv1.Established && condition.Status == apiextensionsv1.ConditionTrue {
				return nil
			}
		}
		return apierrors.NewNotFound(schema.GroupResource{Resource: definitionsResource}, name)
	}))
}

// eventuallyDone runs try until it answers nil, or answers its last error after 30 seconds.
func eventuallyDone(try func() error) error {
	deadline := time.Now().Add(30 * time.Second)
	for {
		err := try()
		if err == nil || time.Now().After(deadline) {
			return err
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
