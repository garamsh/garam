package main

import (
	"encoding/pem"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

// The release namespace and the connector's Deployment the tests name.
const (
	namespace  = "garam-system"
	deployment = "garam-connector"
)

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// completeMvmd is a whole mvmd configuration, its root a PEM file.
func completeMvmd(t *testing.T) mvmdOptions {
	t.Helper()
	root := filepath.Join(t.TempDir(), "mvmd-root.pem")
	cert := selfSigned(t)
	encoded := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Certificate[0]})
	require.NoError(t, os.WriteFile(root, encoded, 0o600))
	return mvmdOptions{
		url:           "https://orch.example:7600",
		rootFile:      root,
		tokenFile:     filepath.Join(t.TempDir(), "token"),
		callerSecret:  "garam-connector-mvmd-caller",
		proxyAddress:  "proxy.example:443",
		rootDiskBytes: 1 << 30,
		deployment:    deployment,
	}
}

func TestMvmdProvider_IsOffWithoutAnyOption(t *testing.T) {
	provider, err := mvmdProvider(mvmdOptions{}, fake.NewClientset(), namespace, quiet())
	require.NoError(t, err)
	assert.Nil(t, provider)
}

func TestMvmdProvider_RefusesAnIncompleteConfiguration(t *testing.T) {
	complete := completeMvmd(t)
	provider, err := mvmdProvider(complete, fake.NewClientset(), namespace, quiet())
	require.NoError(t, err, "control: the whole configuration builds the provider")
	require.NotNil(t, provider)

	for name, breakIt := range map[string]func(*mvmdOptions){
		"no URL":             func(o *mvmdOptions) { o.url = "" },
		"no root file":       func(o *mvmdOptions) { o.rootFile = "" },
		"a root of no PEM":   func(o *mvmdOptions) { o.rootFile = o.tokenFile },
		"no token file":      func(o *mvmdOptions) { o.tokenFile = "" },
		"no caller Secret":   func(o *mvmdOptions) { o.callerSecret = "" },
		"no proxy address":   func(o *mvmdOptions) { o.proxyAddress = "" },
		"no root disk":       func(o *mvmdOptions) { o.rootDiskBytes = 0 },
		"no Deployment":      func(o *mvmdOptions) { o.deployment = "" },
		"an http URL":        func(o *mvmdOptions) { o.url = "http://orch.example:7600" },
		"no proxy root file": func(o *mvmdOptions) { o.proxyRootFile = filepath.Join(t.TempDir(), "absent.pem") },
	} {
		t.Run(name, func(t *testing.T) {
			o := complete
			breakIt(&o)
			provider, err := mvmdProvider(o, fake.NewClientset(), namespace, quiet())
			require.Error(t, err)
			assert.Nil(t, provider)
		})
	}
}

func TestDeploymentEvents_RaisesAWarningOnTheConnectorsDeployment(t *testing.T) {
	kube := fake.NewClientset()
	events := deploymentEvents{kube: kube, namespace: namespace, deployment: deployment, log: quiet()}
	events.warn("the Machine API caller certificate renews no more")

	list, err := kube.CoreV1().Events(namespace).List(t.Context(), metav1.ListOptions{})
	require.NoError(t, err)
	require.Len(t, list.Items, 1)
	event := list.Items[0]
	assert.Equal(t, corev1.EventTypeWarning, event.Type)
	assert.Equal(t, mvmdWarningReason, event.Reason)
	assert.Equal(t, "the Machine API caller certificate renews no more", event.Message)
	want := corev1.ObjectReference{APIVersion: "apps/v1", Kind: "Deployment", Namespace: namespace, Name: deployment}
	assert.Equal(t, want, event.InvolvedObject)
}

func TestMvmdProvider_ReportsBoundedReadOnlyWhereThePlaceStatesIt(t *testing.T) {
	o := completeMvmd(t)
	off, err := mvmdProvider(o, fake.NewClientset(), namespace, quiet())
	require.NoError(t, err)
	caps, err := off.Capabilities(t.Context())
	require.NoError(t, err)
	assert.False(t, caps.BoundedRead, "the default: the naru host's read follows links")

	o.boundedRead = true
	on, err := mvmdProvider(o, fake.NewClientset(), namespace, quiet())
	require.NoError(t, err)
	caps, err = on.Capabilities(t.Context())
	require.NoError(t, err)
	assert.True(t, caps.BoundedRead)
}
