package bodyworkspace_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	kubefake "k8s.io/client-go/kubernetes/fake"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/garamsh/adam/contract/kinds"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	k8stesting "k8s.io/client-go/testing"
	"k8s.io/client-go/tools/remotecommand"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/api/workspace/v1alpha1/conformance"
	"github.com/garamsh/garam/bot/pkg/bodyworkspace"
)

const workspace v1alpha1.Name = "workspace-1"

func TestConformance(t *testing.T) {
	c := newCluster(t)
	conformance.Run(t, conformance.Subject{Provider: c.Provider, Image: hostSpec.Image, Resources: hostSpec.Resources})
}

// TestEachContainerHasWhatItsPartNeeds holds the Pod to the table of bot ADR 0153 decision 8.
func TestEachContainerHasWhatItsPartNeeds(t *testing.T) {
	c := newCluster(t)
	_, _, err := c.Create(t.Context(), workspace, hostSpec)
	require.NoError(t, err)
	pod := c.pod(t, workspace)

	type part struct {
		// folders are its mounts of the body's volume: what of it, where, and whether it only reads it.
		folders []string
		key     bool
		// door is the policy of its door, and env the names of its variables.
		door string
		env  []string
	}
	// The adapter alone writes which conversation is open, and the two that follow it read it.
	followed := []string{"conversations: /body/conversations", "hold: /body/hold ro"}
	want := map[string]part{
		"core":     {folders: followed},
		"launcher": {folders: followed},
		"adapter":  {folders: []string{": /body"}, door: "workspace-1.adapter", env: []string{"ADAM_SPEC"}},
		"brain":    {key: true, door: "model-anthropic"},
		"computer": {door: "workspace-1.computer"},
		"answers":  {},
		"tools-0":  {door: "workspace-1.tools-0"},
		"tools-1":  {door: "workspace-1.tools-1"},
	}
	volumes := map[string]corev1.Volume{}
	for _, v := range pod.Spec.Volumes {
		volumes[v.Name] = v
	}
	got := map[string]part{}
	mountedBy := map[string][]string{}
	for _, container := range pod.Spec.Containers {
		var has part
		for _, m := range container.VolumeMounts {
			v := volumes[m.Name]
			mountedBy[m.Name] = append(mountedBy[m.Name], container.Name)
			switch {
			case v.PersistentVolumeClaim != nil:
				mount := m.SubPath + ": " + m.MountPath
				if m.ReadOnly {
					mount += " ro"
				}
				has.folders = append(has.folders, mount)
			case v.Secret != nil:
				assert.Equal(t, "anthropic-key-1", v.Secret.SecretName)
				has.key = true
			case v.CSI != nil:
				has.door = v.CSI.VolumeAttributes["egressPolicy"]
			}
		}
		for _, e := range container.Env {
			has.env = append(has.env, e.Name)
		}
		got[container.Name] = has
	}
	assert.Equal(t, want, got)
	for _, name := range []string{"brain", "computer", "answers", "tools-0", "tools-1"} {
		assert.Equal(t, []string{"launcher", name}, mountedBy[name+"-wrapper"])
		assert.Equal(t, []string{name}, mountedBy[name+"-tmp"])
	}
	// The brain's policy is the place's to make, and each other opens one host for one token.
	assert.Equal(t, map[string]string{
		"workspace-1.adapter":  "map[connections:[map[hosts:[node.example:9443] name:node-api]] hosts:[node.example:9443]]",
		"workspace-1.computer": "map[connections:[map[hosts:[node.example:9443] name:node-api]] hosts:[node.example:9443]]",
		"workspace-1.tools-0":  "map[connections:[map[hosts:[tools.example:8443] name:tool]] hosts:[tools.example:8443]]",
		"workspace-1.tools-1":  "map[connections:[map[hosts:[tools.example:8443] name:tool]] hosts:[tools.example:8443]]",
	}, c.policies(t))
}

func TestTheAdapterIsGivenAdamsSpec(t *testing.T) {
	c := newCluster(t)
	_, _, err := c.Create(t.Context(), workspace, hostSpec)
	require.NoError(t, err)
	var raw string
	for _, container := range c.pod(t, workspace).Spec.Containers {
		if container.Name == "adapter" {
			raw = container.Env[0].Value
		}
	}
	var spec struct {
		Plugins []struct {
			Name      string
			Key       string
			Remembers bool
			Settings  map[string]any
			Box       struct {
				Hosts   []string
				Secrets []struct{ Name, Placeholder string }
			}
		}
		Host struct {
			To             string
			TrustedSources []string
			From           string
		}
		Kinds []struct{ Package []byte }
	}
	require.NoError(t, json.Unmarshal([]byte(raw), &spec))
	require.Len(t, spec.Plugins, 5)
	assert.Equal(t, spec.Plugins[2].Name, spec.Host.From, "the part the brain says its answers by")
	assert.Empty(t, spec.Plugins[2].Box.Hosts)
	assert.Equal(t, []string{"api.anthropic.com:443"}, spec.Plugins[0].Box.Hosts)
	assert.Empty(t, spec.Plugins[0].Box.Secrets, "the brain has its key as a file and no placeholder")
	brain := spec.Plugins[0]
	assert.True(t, brain.Remembers)
	assert.Equal(t, "model", brain.Key)
	assert.Equal(t, "https://api.anthropic.com", brain.Settings["base_url"])
	models, ok := brain.Settings["models"].([]any)
	require.True(t, ok)
	require.NotEmpty(t, models)
	// The brain refuses a name it does not know, so these are the names it takes.
	assert.Subset(t, []string{"provider", "name", "window_tokens", "max_answer_tokens", "price"},
		slices.Collect(maps.Keys(models[0].(map[string]any))))
	assert.Equal(t, map[string]any{
		"url": "https://node.example:9443", "namespace": sandboxes, "sandbox": "workspace-1",
		"secret": "node-api", "folder": "/workspace",
	}, spec.Plugins[1].Settings)
	assert.Equal(t, "{sandbox-route:node-api}", spec.Plugins[1].Box.Secrets[0].Placeholder)
	assert.Equal(t, toolProxy+"docs", spec.Plugins[4].Settings["url"])
	assert.EqualValues(t, 2000, spec.Plugins[4].Settings["retry_most_ms"])
	// The core knows no kind, so the spec brings the package of each one a part of the body gives.
	var brought [][]byte
	for _, kind := range spec.Kinds {
		brought = append(brought, kind.Package)
	}
	var wanted [][]byte
	for _, name := range []string{"text.v1beta2", "command.v1beta2", "files.v1beta2", "tools.v1alpha2"} {
		data, ok := kinds.Package(name)
		require.True(t, ok, name)
		wanted = append(wanted, data)
	}
	assert.ElementsMatch(t, wanted, brought)
	assert.Equal(t, brain.Name, spec.Host.To)
	assert.Equal(t, []string{"person", "garam"}, spec.Host.TrustedSources)
}

// TestNoBodyIsMadeWhereThePolicyIsNotFound answers the dry run as an API server does in each state.
func TestNoBodyIsMadeWhereThePolicyIsNotFound(t *testing.T) {
	forbidden := func(message string) error {
		return &apierrors.StatusError{ErrStatus: metav1.Status{Code: http.StatusForbidden, Reason: metav1.StatusReasonForbidden, Message: message}}
	}
	for name, tc := range map[string]struct {
		answer error
		reason string
	}{
		"no policy":                 {nil, "was let through"},
		"a policy of another text":  {refusal(policyName, strings.Repeat("b", 64)), "(Invalid)"},
		"another policy":            {refusal("other", policyHash), "(Invalid)"},
		"a full quota":              {forbidden("exceeded quota: pods, requested: pods=1, used: pods=0, limited: pods=0"), "(Forbidden)"},
		"Pod Security":              {forbidden(`violates PodSecurity "restricted:latest"`), "(Forbidden)"},
		"a missing right":           {forbidden(`cannot create resource "pods"`), "(Forbidden)"},
		"a name that is taken":      {apierrors.NewAlreadyExists(corev1.Resource("pods"), string(workspace)), "(AlreadyExists)"},
		"an API server that is off": {errors.New("connection refused"), "did not answer"},
	} {
		t.Run(name, func(t *testing.T) {
			c := newCluster(t)
			found := c.probe
			c.probe = tc.answer

			ws, _, err := c.Create(t.Context(), workspace, hostSpec)
			require.NoError(t, err)
			assert.Equal(t, v1alpha1.PhaseUnknown, ws.Status.Phase)
			assert.Contains(t, ws.Status.Reason, tc.reason)
			if tc.answer != nil {
				assert.NotContains(t, ws.Status.Reason, tc.answer.Error(), "the cluster's own words are the log's")
			}
			read, err := c.Get(t.Context(), workspace)
			require.NoError(t, err)
			assert.Equal(t, ws.Status, read.Status, "a read says why too")
			assert.Nil(t, c.pod(t, workspace))
			assert.Empty(t, c.policies(t), "nothing of a body is made")

			// The control: the same call under the policy makes it.
			c.probe = found
			ws, _, err = c.Create(t.Context(), workspace, hostSpec)
			require.NoError(t, err)
			assert.Equal(t, v1alpha1.Status{Phase: v1alpha1.PhaseRunning}, ws.Status)
			assert.NotNil(t, c.pod(t, workspace))
		})
	}
}

func TestABodyIsMadeAnewOnlyInAnotherForm(t *testing.T) {
	c := newCluster(t)
	_, _, err := c.Create(t.Context(), workspace, hostSpec)
	require.NoError(t, err)
	first := c.pod(t, workspace)

	_, _, err = c.Create(t.Context(), workspace, hostSpec)
	require.NoError(t, err)
	assert.Equal(t, first.UID, c.pod(t, workspace).UID, "the same form is left running")

	c.body.Tools = c.body.Tools[:1]
	claim, err := c.kube.CoreV1().PersistentVolumeClaims(bodies).Get(t.Context(), string(workspace), metav1.GetOptions{})
	require.NoError(t, err)
	_, _, err = c.Create(t.Context(), workspace, hostSpec)
	require.NoError(t, err)
	assert.NotEqual(t, first.UID, c.pod(t, workspace).UID)
	assert.NotContains(t, c.policies(t), "workspace-1.tools-1", "the door of a tool that is gone is closed")
	kept, err := c.kube.CoreV1().PersistentVolumeClaims(bodies).Get(t.Context(), string(workspace), metav1.GetOptions{})
	require.NoError(t, err)
	assert.Equal(t, claim, kept)
}

func TestRenewMakesARunningBodyAnewOnlyInAnotherForm(t *testing.T) {
	c := newCluster(t)
	require.NoError(t, c.Renew(t.Context(), workspace), "there is no workspace yet")
	_, _, err := c.Create(t.Context(), workspace, hostSpec)
	require.NoError(t, err)
	first := c.pod(t, workspace)

	require.NoError(t, c.Renew(t.Context(), workspace))
	assert.Equal(t, first.UID, c.pod(t, workspace).UID, "the same form is left running")

	tools := c.body.Tools
	c.body.Tools, c.unmet = tools[:1], &bodyworkspace.UnmetError{Why: "the Bot's model is not one the model route lists"}
	require.NoError(t, c.Renew(t.Context(), workspace))
	assert.Equal(t, first.UID, c.pod(t, workspace).UID, "a body that no other can be made for stays")
	read, err := c.Get(t.Context(), workspace)
	require.NoError(t, err)
	assert.Equal(t, "no body is made: the Bot's model is not one the model route lists", read.Status.Reason)

	c.unmet = nil
	require.NoError(t, c.Renew(t.Context(), workspace))
	assert.NotEqual(t, first.UID, c.pod(t, workspace).UID)
	read, err = c.Get(t.Context(), workspace)
	require.NoError(t, err)
	assert.Empty(t, read.Status.Reason)

	_, err = c.Stop(t.Context(), workspace, 0)
	require.NoError(t, err)
	c.body.Tools = tools
	require.NoError(t, c.Renew(t.Context(), workspace))
	pods, err := c.kube.CoreV1().Pods(bodies).List(t.Context(), metav1.ListOptions{})
	require.NoError(t, err)
	assert.Empty(t, pods.Items, "a body that does not run is not started")
}

// A call that ends a body may run out of time before the Pod is gone, as the connector's pass does within the grace
// of a Pod. A later call makes the body again, and so does the acquire of the next turn.
func TestABodyThatRenewEndedAndDidNotMakeIsMadeLater(t *testing.T) {
	for name, later := range map[string]func(*testing.T, *cluster){
		"by the next Renew": func(t *testing.T, c *cluster) { require.NoError(t, c.Renew(t.Context(), workspace)) },
		"by the next acquire": func(t *testing.T, c *cluster) {
			_, _, err := c.Create(t.Context(), workspace, hostSpec)
			require.NoError(t, err)
		},
	} {
		t.Run(name, func(t *testing.T) {
			c := newCluster(t)
			_, _, err := c.Create(t.Context(), workspace, hostSpec)
			require.NoError(t, err)
			first := c.pod(t, workspace)
			c.body.Tools = c.body.Tools[:1]
			stays := true
			c.kube.PrependReactor("delete", "pods", func(k8stesting.Action) (bool, runtime.Object, error) { return stays, nil, nil })

			short, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
			defer cancel()
			require.ErrorIs(t, c.Renew(short, workspace), context.DeadlineExceeded)
			stays = false
			c.deletePod(t, workspace)
			later(t, c)

			made := c.pod(t, workspace)
			require.NotNil(t, made)
			assert.NotEqual(t, first.UID, made.UID)
		})
	}
}

func TestABodyThatRunsIsNotEndedWhereThePolicyIsNotFound(t *testing.T) {
	c := newCluster(t)
	_, _, err := c.Create(t.Context(), workspace, hostSpec)
	require.NoError(t, err)
	first, found, tools := c.pod(t, workspace), c.probe, c.body.Tools

	c.probe, c.body.Tools = nil, nil
	created, _, err := c.Create(t.Context(), workspace, hostSpec)
	require.NoError(t, err)
	assert.Equal(t, first.UID, c.pod(t, workspace).UID)
	assert.Equal(t, v1alpha1.PhaseUnknown, created.Status.Phase)
	started, err := c.Start(t.Context(), workspace)
	require.NoError(t, err)
	read, err := c.Get(t.Context(), workspace)
	require.NoError(t, err)
	all, err := c.List(t.Context())
	require.NoError(t, err)
	require.Len(t, all, 1)
	for name, status := range map[string]v1alpha1.Status{"Start": started.Status, "Get": read.Status, "List": all[0].Status} {
		assert.Equal(t, created.Status, status, "%s answers as Create did", name)
	}

	// The control: the form that runs is wanted again.
	c.probe, c.body.Tools = found, tools
	_, _, err = c.Create(t.Context(), workspace, hostSpec)
	require.NoError(t, err)
	read, err = c.Get(t.Context(), workspace)
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.PhaseRunning, read.Status.Phase)
	assert.Equal(t, first.UID, c.pod(t, workspace).UID)
}

// A deletion that comes while a body is made leaves none, also where the making goes on after it came.
func TestNoBodyIsLeftByADeletionThatMeetsItsMaking(t *testing.T) {
	for name, end := range map[string]func(*cluster) error{
		"DeleteBody": func(c *cluster) error { return c.DeleteBody(context.Background(), workspace) },
		"Delete":     func(c *cluster) error { return c.Delete(context.Background(), workspace) },
	} {
		t.Run(name, func(t *testing.T) {
			c := newCluster(t)
			c.asked = make(chan struct{})
			made, ended := make(chan error, 1), make(chan error, 1)
			go func() {
				_, _, err := c.Create(context.Background(), workspace, hostSpec)
				made <- err
			}()
			<-c.asked

			go func() { ended <- end(c) }()
			select {
			case err := <-ended:
				require.NoError(t, err)
				ended <- nil
			case <-time.After(50 * time.Millisecond):
			}
			another, cancel := context.WithCancel(t.Context())
			cancel()
			assert.ErrorIs(t, c.DeleteBody(another, workspace), context.Canceled, "who waits gives up with its call")
			c.asked <- struct{}{}

			require.NoError(t, <-made)
			require.NoError(t, <-ended)
			assert.Nil(t, c.pod(t, workspace))
			assert.Empty(t, c.policies(t))
		})
	}
}

func TestNoBodyIsMadeWhileTheEngineBeforeKeepsItsTokens(t *testing.T) {
	c := newCluster(t)
	c.computers.tokens = map[string]bool{"/run/garam-bot/agent/token": true, "/workspace/notes": true}
	c.computers.keep = true
	_, _, err := c.Create(t.Context(), workspace, hostSpec)
	require.ErrorContains(t, err, "read-only file system")
	assert.Nil(t, c.pod(t, workspace))

	c.computers.keep = false
	_, _, err = c.Create(t.Context(), workspace, hostSpec)
	require.NoError(t, err)
	assert.NotNil(t, c.pod(t, workspace))
	assert.Equal(t, []string{"/workspace/notes"}, slices.Collect(maps.Keys(c.computers.tokens)))
}

func TestNoBodyIsMadeBesideAComputerWhoseHelperCannotEndProcesses(t *testing.T) {
	c := newCluster(t)
	c.computers.old = true

	ws, _, err := c.Create(t.Context(), workspace, hostSpec)
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.PhaseUnknown, ws.Status.Phase)
	assert.Contains(t, ws.Status.Reason, "file helper is older")
	assert.Nil(t, c.pod(t, workspace))

	c.computers.old = false
	_, _, err = c.Create(t.Context(), workspace, hostSpec)
	require.NoError(t, err)
	assert.NotNil(t, c.pod(t, workspace))
	assert.Equal(t, 2, c.computers.ends, "what the engine before left running is ended before each body is made")
}

func TestAWorkspaceRunsWhileItsBodyDoes(t *testing.T) {
	c := newCluster(t)
	_, _, err := c.Create(t.Context(), workspace, hostSpec)
	require.NoError(t, err)
	set := func(status corev1.PodStatus) v1alpha1.Status {
		pod := c.pod(t, workspace)
		pod.Status = status
		_, err := c.kube.CoreV1().Pods(bodies).UpdateStatus(t.Context(), pod, metav1.UpdateOptions{})
		require.NoError(t, err)
		ws, err := c.Get(t.Context(), workspace)
		require.NoError(t, err)
		listed, err := c.List(t.Context())
		require.NoError(t, err)
		assert.Equal(t, ws, listed[0])
		return ws.Status
	}
	assert.Equal(t, v1alpha1.Status{Phase: v1alpha1.PhasePending, Reason: v1alpha1.PendingNoRoom}, set(corev1.PodStatus{
		Phase:      corev1.PodPending,
		Conditions: []corev1.PodCondition{{Type: corev1.PodScheduled, Status: corev1.ConditionFalse, Reason: corev1.PodReasonUnschedulable}},
	}))
	assert.Equal(t, v1alpha1.Status{Phase: v1alpha1.PhasePending, Reason: "the body starts brain: CrashLoopBackOff"}, set(corev1.PodStatus{
		Phase: corev1.PodRunning,
		ContainerStatuses: []corev1.ContainerStatus{{Name: "brain", State: corev1.ContainerState{
			Waiting: &corev1.ContainerStateWaiting{Reason: "CrashLoopBackOff"}}}},
	}))
	assert.Equal(t, v1alpha1.Status{Phase: v1alpha1.PhaseStopped}, set(corev1.PodStatus{Phase: corev1.PodFailed, Reason: "Evicted"}))
	ws, err := c.Start(t.Context(), workspace)
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.PhaseRunning, ws.Status.Phase, "a start makes a body that was put out anew")
}

func TestTheAdapterHasTheDialAndTheTokenFiles(t *testing.T) {
	c := newCluster(t)
	_, _, err := c.Create(t.Context(), workspace, hostSpec)
	require.NoError(t, err)

	const token, note = "/run/garam-bot/agent/token", "/workspace/note"
	require.NoError(t, c.WriteFile(t.Context(), workspace, token, []byte("for the adapter")))
	require.NoError(t, c.WriteFile(t.Context(), workspace, note, []byte("for the computer")))
	assert.Equal(t, map[string][]byte{token: []byte("for the adapter")}, c.adapter.files)
	_, err = c.computers.ReadFile(t.Context(), workspace, token)
	require.ErrorIs(t, err, v1alpha1.ErrFileNotFound)
	got, err := c.ReadFile(t.Context(), workspace, token)
	require.NoError(t, err)
	assert.Equal(t, "for the adapter", string(got))

	conn, err := c.Dial(t.Context(), workspace, 7700)
	require.NoError(t, err)
	require.NoError(t, conn.Close())
	assert.Zero(t, c.computers.dials)

	require.NoError(t, c.kube.CoreV1().Pods(bodies).Delete(t.Context(), string(workspace), metav1.DeleteOptions{}))
	require.ErrorIs(t, c.WriteFile(t.Context(), workspace, token, nil), v1alpha1.ErrNotRunning)
	_, err = c.Dial(t.Context(), workspace, 7700)
	require.ErrorIs(t, err, v1alpha1.ErrNotRunning)
}

func TestDeleteBodyLeavesTheWorkspace(t *testing.T) {
	c := newCluster(t)
	_, _, err := c.Create(t.Context(), workspace, hostSpec)
	require.NoError(t, err)
	accounts, err := c.kube.CoreV1().ServiceAccounts(bodies).List(t.Context(), metav1.ListOptions{})
	require.NoError(t, err)
	require.Len(t, accounts.Items, 1)

	for range 2 { // it is idempotent
		require.NoError(t, c.DeleteBody(t.Context(), workspace))
	}
	for _, left := range []func() (int, error){
		func() (int, error) {
			l, err := c.kube.CoreV1().Pods(bodies).List(t.Context(), metav1.ListOptions{})
			return len(l.Items), err
		},
		func() (int, error) {
			l, err := c.kube.CoreV1().PersistentVolumeClaims(bodies).List(t.Context(), metav1.ListOptions{})
			return len(l.Items), err
		},
		func() (int, error) {
			l, err := c.kube.CoreV1().ServiceAccounts(bodies).List(t.Context(), metav1.ListOptions{})
			return len(l.Items), err
		},
		func() (int, error) {
			l, err := c.kube.RbacV1().Roles(sandboxes).List(t.Context(), metav1.ListOptions{})
			return len(l.Items), err
		},
		func() (int, error) {
			l, err := c.kube.RbacV1().RoleBindings(sandboxes).List(t.Context(), metav1.ListOptions{})
			return len(l.Items), err
		},
	} {
		n, err := left()
		require.NoError(t, err)
		assert.Zero(t, n)
	}
	assert.Empty(t, c.policies(t))
	ws, err := c.computers.Get(t.Context(), workspace)
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.PhaseRunning, ws.Status.Phase)
}

func TestBoxesOfReadsWhatEachContainerMayHaveFromThePod(t *testing.T) {
	c := newCluster(t)
	c.body.Computer.URL, c.body.Tools[1].URL = "https://node.example", "https://tools.example:8443/a$b/docs"
	_, _, err := c.Create(t.Context(), workspace, hostSpec)
	require.NoError(t, err)
	pod := c.pod(t, workspace)
	c.body.Tools = nil // what is declared later is another Pod's

	boxes, err := bodyworkspace.BoxesOf(pod)
	require.NoError(t, err)
	node := bodyworkspace.Box{Connection: "node-api", Host: "node.example"}
	assert.Equal(t, map[string]bodyworkspace.Box{
		"adapter": node, "computer": node,
		"tools-0": {Connection: "tool", Tool: "hub", Host: "tools.example:8443"},
		"tools-1": {Connection: "tool", Tool: "docs", Host: "tools.example:8443"},
	}, boxes, "core, launcher and brain have none")

	for name, change := range map[string]func(*corev1.Pod){
		"another label":          func(p *corev1.Pod) { p.Labels["bot.garam.sh/workspace"] = "workspace-2" },
		"another ServiceAccount": func(p *corev1.Pod) { p.Spec.ServiceAccountName = "default" },
		"no spec":                func(p *corev1.Pod) { p.Spec.Containers = p.Spec.Containers[:2] },
	} {
		changed := pod.DeepCopy()
		change(changed)
		_, err := bodyworkspace.BoxesOf(changed)
		require.ErrorIs(t, err, bodyworkspace.ErrNoBody, name)
	}
}

func TestAToolServerIsAtAnAddressThatEndsWithItsName(t *testing.T) {
	c := newCluster(t)
	c.body.Tools[0].Name = "another"

	_, _, err := c.Create(t.Context(), workspace, hostSpec)

	require.ErrorContains(t, err, `is not the tool server "another"'s`)
	assert.Nil(t, c.pod(t, workspace))
}

func TestABodyWithoutAKeyForItsRouteIsUnsupported(t *testing.T) {
	c := newCluster(t)
	c.body.Route = "other"
	_, _, err := c.Create(t.Context(), workspace, hostSpec)
	require.ErrorIs(t, err, v1alpha1.ErrUnsupported)
}

// stream is a run of the helper's dial in the test's hands.
type stream func(ctx context.Context, options remotecommand.StreamOptions) error

func TestRelay(t *testing.T) {
	t.Run("carries both ways once the command runs, past the dial's context", func(t *testing.T) {
		ended := make(chan struct{})
		echo := stream(func(_ context.Context, o remotecommand.StreamOptions) error {
			defer close(ended)
			_, err := io.Copy(o.Stdout, o.Stdin)
			return err
		})
		ctx, cancel := context.WithCancel(t.Context())
		conn, err := bodyworkspace.Relay(ctx, "pod", echo)
		require.NoError(t, err)
		cancel()
		_, err = conn.Write([]byte("hello"))
		require.NoError(t, err)
		got := make([]byte, 5)
		_, err = io.ReadFull(conn, got)
		require.NoError(t, err)
		assert.Equal(t, "hello", string(got))
		require.NoError(t, conn.Close())
		<-ended
	})
	t.Run("says why the command does not run", func(t *testing.T) {
		_, err := bodyworkspace.Relay(t.Context(), "pod", stream(func(context.Context, remotecommand.StreamOptions) error {
			return errors.New("container not found")
		}))
		require.EqualError(t, err, "dial pod: container not found")
	})
	t.Run("ends with the command", func(t *testing.T) {
		conn, err := bodyworkspace.Relay(t.Context(), "pod", stream(func(_ context.Context, o remotecommand.StreamOptions) error {
			_, err := o.Stdin.Read(make([]byte, 1))
			return err
		}))
		require.NoError(t, err)
		_, err = conn.Write([]byte("x"))
		require.NoError(t, err)
		_, err = conn.Read(make([]byte, 1))
		require.ErrorIs(t, err, io.EOF)
	})
	t.Run("is left when the dial's context ends", func(t *testing.T) {
		ended := make(chan struct{})
		ctx, cancel := context.WithTimeout(t.Context(), time.Millisecond)
		defer cancel()
		_, err := bodyworkspace.Relay(ctx, "pod", stream(func(ctx context.Context, _ remotecommand.StreamOptions) error {
			defer close(ended)
			<-ctx.Done()
			return ctx.Err()
		}))
		require.ErrorIs(t, err, context.DeadlineExceeded)
		<-ended
	})
}

func TestHaltEndsBothPodsAndSaysWhetherTheyAreGone(t *testing.T) {
	c := newCluster(t)
	_, _, err := c.Create(t.Context(), workspace, hostSpec)
	require.NoError(t, err)
	// A Pod on a node that does not answer stays when it is deleted.
	stays := true
	c.kube.PrependReactor("delete", "pods", func(k8stesting.Action) (bool, runtime.Object, error) { return stays, nil, nil })
	c.computers.lingers = true
	halt := func() bool {
		gone, err := c.Halt(t.Context(), workspace)
		require.NoError(t, err)
		return gone
	}

	assert.False(t, halt())
	stays = false
	assert.False(t, halt(), "the computer's is still there")
	assert.Nil(t, c.pod(t, workspace))
	c.computers.lingers, stays = false, true
	assert.True(t, halt())

	claims, err := c.kube.CoreV1().PersistentVolumeClaims(bodies).List(t.Context(), metav1.ListOptions{})
	require.NoError(t, err)
	assert.Len(t, claims.Items, 1, "the body keeps its volume")
	stays = false
	ws, err := c.Start(t.Context(), workspace)
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.PhaseRunning, ws.Status.Phase, "an engine that goes on after all comes back")
	stays, c.computers.lingers = true, false
	assert.False(t, halt(), "the body's is still there")
}

// specBrain is the brain of the spec the adapter of the body of workspace is given.
func specBrain(t *testing.T, c *cluster) (settings map[string]any, hosts []string) {
	t.Helper()
	var raw string
	for _, container := range c.pod(t, workspace).Spec.Containers {
		if container.Name == "adapter" {
			raw = container.Env[0].Value
		}
	}
	var spec struct {
		Plugins []struct {
			Settings map[string]any
			Box      struct{ Hosts []string }
		}
	}
	require.NoError(t, json.Unmarshal([]byte(raw), &spec))
	require.NotEmpty(t, spec.Plugins)

	return spec.Plugins[0].Settings, spec.Plugins[0].Box.Hosts
}

func TestTheBrainCallsTheAddressOfItsRoute(t *testing.T) {
	for address, route := range map[string]bodyworkspace.Route{
		"https://api.anthropic.com":        {Host: "api.anthropic.com:443"},
		"https://models.example.com":       {Host: "models.example.com:443"},
		"https://models.example.com/api":   {Host: "models.example.com:443", BasePath: "/api"},
		"https://models.internal:8443/a/b": {Host: "models.internal:8443", BasePath: "/a/b"},
	} {
		t.Run(address, func(t *testing.T) {
			route.Secret, route.EgressPolicy = "anthropic-key-1", "model-anthropic"
			c := newCluster(t, route)

			_, _, err := c.Create(t.Context(), workspace, hostSpec)
			require.NoError(t, err)

			settings, hosts := specBrain(t, c)
			assert.Equal(t, address, settings["base_url"])
			assert.Equal(t, []string{route.Host}, hosts, "the box opens the route's host and no other")
		})
	}
}

func TestABodyLiesWhereItsPlaceSays(t *testing.T) {
	selector := map[string]string{"kubernetes.io/hostname": "node-b"}
	tolerations := []corev1.Toleration{{Key: "example.com/bot", Operator: corev1.TolerationOpExists,
		Effect: corev1.TaintEffectNoSchedule}}
	c := newCluster(t)
	c.configure(t, func(config *bodyworkspace.Config) {
		config.NodeSelector, config.Tolerations, config.StorageClass = selector, tolerations, "local"
	})

	_, _, err := c.Create(t.Context(), workspace, hostSpec)
	require.NoError(t, err)

	assert.Equal(t, selector, c.pod(t, workspace).Spec.NodeSelector)
	assert.Equal(t, tolerations, c.pod(t, workspace).Spec.Tolerations)
	claim, err := c.kube.CoreV1().PersistentVolumeClaims(bodies).Get(t.Context(), string(workspace), metav1.GetOptions{})
	require.NoError(t, err)
	require.NotNil(t, claim.Spec.StorageClassName)
	assert.Equal(t, "local", *claim.Spec.StorageClassName)
}

func TestAVolumeIsKeptWhenTheStorageClassChanges(t *testing.T) {
	c := newCluster(t)
	c.configure(t, func(config *bodyworkspace.Config) { config.StorageClass = "first" })
	_, _, err := c.Create(t.Context(), workspace, hostSpec)
	require.NoError(t, err)
	claims := c.kube.CoreV1().PersistentVolumeClaims(bodies)
	claim, err := claims.Get(t.Context(), string(workspace), metav1.GetOptions{})
	require.NoError(t, err)
	first := c.pod(t, workspace)

	// A changed toleration has the body made anew, which is when its volume is looked at.
	c.configure(t, func(config *bodyworkspace.Config) {
		config.StorageClass = "second"
		config.Tolerations = []corev1.Toleration{{Operator: corev1.TolerationOpExists}}
	})
	_, _, err = c.Create(t.Context(), workspace, hostSpec)
	require.NoError(t, err)

	require.NotEqual(t, first.UID, c.pod(t, workspace).UID)
	kept, err := claims.Get(t.Context(), string(workspace), metav1.GetOptions{})
	require.NoError(t, err)
	assert.Equal(t, claim, kept)
}

func TestARouteWhosePathChangesHasAnotherForm(t *testing.T) {
	route := bodyworkspace.Route{Secret: "anthropic-key-1", EgressPolicy: "model-anthropic", Host: "models.example.com:443"}
	form := func(path string) string {
		route.BasePath = path
		c := newCluster(t, route)
		_, _, err := c.Create(t.Context(), workspace, hostSpec)
		require.NoError(t, err)

		return c.pod(t, workspace).Annotations["bot.garam.sh/body-form"]
	}

	without, with := form(""), form("/api")

	require.NotEmpty(t, without)
	assert.NotEqual(t, without, with)
}

func TestARouteWhoseAddressWouldBeOfAnotherHostIsRefused(t *testing.T) {
	const host = "models.example.com:443"
	for _, route := range []bodyworkspace.Route{
		{Host: host, BasePath: "@other.example"},
		{Host: host, BasePath: ".other.example"},
		{Host: host, BasePath: ":8443"},
		{Host: host, BasePath: "8"},
		{Host: host, BasePath: "/"},
		{Host: host, BasePath: "/api/"},
		{Host: host, BasePath: "//other.example"},
		{Host: host, BasePath: "/a//b"},
		{Host: host, BasePath: "/."},
		{Host: host, BasePath: "/a/../b"},
		{Host: host, BasePath: "/a?b"},
		{Host: host, BasePath: "/a#b"},
		{Host: host, BasePath: "/$(HOME)"},
		{Host: host, BasePath: "/a(b)"},
		{Host: host, BasePath: "/a@b"},
		{Host: host, BasePath: "/a%2fb"},
		{Host: host, BasePath: `/a\b`},
		{Host: host, BasePath: "/a b"},
		{Host: host, BasePath: "/a\nb"},
		{Host: host, BasePath: "/" + strings.Repeat("a", 1024)},
		{Host: "models.example.com"},
		{Host: "models.example.com:0"},
		{Host: "models.example.com:70000"},
		{Host: "user@models.example.com:443"},
		{Host: "models.example.com/x:443"},
	} {
		route.Secret, route.EgressPolicy = "anthropic-key-1", "model-anthropic"

		_, err := bodyworkspace.NewWith(clusterConfig(route), kubefake.NewClientset(), nil, nil)

		assert.Error(t, err, "host %q basePath %q", route.Host, route.BasePath)
	}
}

func TestABodyItsBotLeavesStaysAsItIs(t *testing.T) {
	c := newCluster(t)
	_, _, err := c.Create(t.Context(), workspace, hostSpec)
	require.NoError(t, err)
	first := c.pod(t, workspace)
	// The Bot declares another engine and another model, which no route of a body lists.
	c.leaving, c.unmet = true, &bodyworkspace.UnmetError{Why: "the Bot's model is not one the model route lists"}

	ws, _, err := c.Create(t.Context(), workspace, hostSpec)

	require.NoError(t, err)
	assert.Equal(t, v1alpha1.Status{Phase: v1alpha1.PhaseRunning}, ws.Status)
	assert.Equal(t, first.UID, c.pod(t, workspace).UID)

	// Its Pod lost, no body can be made from what is declared now, and the status says what to do.
	c.deletePod(t, workspace)
	ws, _, err = c.Create(t.Context(), workspace, hostSpec)
	require.NoError(t, err)
	assert.Contains(t, ws.Status.Reason, "set its engine back")
	assert.Nil(t, c.pod(t, workspace))

	// The control: the Bot does not leave, and the same answer holds its body.
	c.leaving = false
	ws, _, err = c.Create(t.Context(), workspace, hostSpec)
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.PhaseUnknown, ws.Status.Phase)
}

func TestNoBodyIsMadeWhereThePolicyIsGoneByTheTimeItWouldBe(t *testing.T) {
	c := newCluster(t)
	c.probes = []error{c.probe, nil}

	ws, _, err := c.Create(t.Context(), workspace, hostSpec)

	require.NoError(t, err)
	assert.Equal(t, v1alpha1.PhaseUnknown, ws.Status.Phase)
	assert.Nil(t, c.pod(t, workspace))
}

func TestAnIPAddressIsInAPolicysHostsWithItsPort(t *testing.T) {
	for url, host := range map[string]string{
		"https://192.0.2.7:7443":   "192.0.2.7:7443",
		"https://192.0.2.7":        "192.0.2.7:443",
		"https://[2001:db8::7]":    "[2001:db8::7]:443",
		"https://node.example.com": "node.example.com",
	} {
		c := newCluster(t)
		c.body.Computer.URL = url
		_, _, err := c.Create(t.Context(), workspace, hostSpec)
		require.NoError(t, err, url)
		assert.Equal(t, "map[connections:[map[hosts:["+host+"] name:node-api]] hosts:["+host+"]]",
			c.policies(t)["workspace-1.computer"], url)
		boxes, err := bodyworkspace.BoxesOf(c.pod(t, workspace))
		require.NoError(t, err, url)
		assert.Equal(t, host, boxes["computer"].Host, url)
	}
}
