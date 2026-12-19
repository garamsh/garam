package main

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	dynamicfake "k8s.io/client-go/dynamic/fake"

	"github.com/garamsh/garam/bot/operator/internal/tokenbroker"
	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess"
)

// The Bot and agent-sandbox namespace the connector's token broker tests name.
const (
	brokerBot              = "mira"
	brokerBotUID           = "mira-uid"
	brokerSandboxNamespace = "garam-sandboxes"
	brokerBotNamespace     = "team-a"
)

// brokerSandbox is a Sandbox of namespace/name whose labels name release and the Bot team-a/mira.
func brokerSandbox(namespace, name string, release workspaceaccess.Release) *unstructured.Unstructured {
	sandbox := &unstructured.Unstructured{}
	sandbox.SetAPIVersion(sandboxResource.GroupVersion().String())
	sandbox.SetKind("Sandbox")
	sandbox.SetNamespace(namespace)
	sandbox.SetName(name)
	sandbox.SetUID(types.UID(name + "-uid"))
	sandbox.SetLabels(map[string]string{
		workspaceaccess.LabelReleaseNamespace: release.Namespace, workspaceaccess.LabelReleaseName: release.Name,
		workspaceaccess.LabelBotNamespace: brokerBotNamespace, workspaceaccess.LabelBotName: brokerBot,
		workspaceaccess.LabelBotUID: brokerBotUID,
	})
	return sandbox
}

func TestBrokerWorkspace_NamesTheBotOfASandboxThisReleaseMadeInTheAgentSandboxNamespace(t *testing.T) {
	release := workspaceaccess.Release{Namespace: offRelease, Name: offReleaseName}
	client := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(),
		map[schema.GroupVersionResource]string{sandboxResource: "SandboxList"})
	for _, sandbox := range []*unstructured.Unstructured{
		brokerSandbox(brokerSandboxNamespace, "ws", release),
		brokerSandbox(brokerSandboxNamespace, "theirs", workspaceaccess.Release{Namespace: "other", Name: offReleaseName}),
		brokerSandbox(brokerBotNamespace, "ws", release),
	} {
		_, err := client.Resource(sandboxResource).Namespace(sandbox.GetNamespace()).
			Create(context.Background(), sandbox, metav1.CreateOptions{})
		require.NoError(t, err)
	}
	workspace := brokerWorkspace(client, brokerSandboxNamespace, release)

	got, ok, err := workspace(context.Background(), brokerSandboxNamespace, "ws")
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, tokenbroker.Workspace{
		UID: "ws-uid", BotNamespace: brokerBotNamespace, BotName: brokerBot, BotUID: brokerBotUID,
	}, got)

	for name, at := range map[string][2]string{
		"another release's Sandbox":                 {brokerSandboxNamespace, "theirs"},
		"a Sandbox outside the agent-sandbox place": {brokerBotNamespace, "ws"},
		"no such Sandbox":                           {brokerSandboxNamespace, "none"},
	} {
		t.Run(name, func(t *testing.T) {
			_, ok, err := workspace(context.Background(), at[0], at[1])
			require.NoError(t, err)
			assert.False(t, ok)
		})
	}
}
