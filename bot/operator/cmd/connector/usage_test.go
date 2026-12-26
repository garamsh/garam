package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/types"
	kubefake "k8s.io/client-go/kubernetes/fake"

	connection "github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1"
	"github.com/garamsh/garam/bot/operator/internal/bottoken"
	"github.com/garamsh/garam/bot/operator/internal/declaration"
	"github.com/garamsh/garam/bot/operator/internal/usage"
	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess"
)

// keySet is the API server's ServiceAccount token keys.
type keySet struct{ issuer bottoken.Issuer }

func (k keySet) Keys(context.Context) (bottoken.Issuer, error) { return k.issuer, nil }

func TestServiceAccounts_ReadsNamespacedServiceAccountsAndRefusesAnyOtherForm(t *testing.T) {
	got, err := serviceAccounts("usage-senders", " sluice/gateway, ,egress/sluice ")
	require.NoError(t, err)
	assert.Equal(t, []string{"sluice/gateway", "egress/sluice"}, got)
	none, err := serviceAccounts("usage-senders", "")
	require.NoError(t, err)
	assert.Empty(t, none)
	for _, bad := range []string{"gateway", "/gateway", "sluice/", "a/b/c"} {
		_, err := serviceAccounts("token-broker-senders", bad)
		assert.ErrorContains(t, err, "--token-broker-senders", bad)
	}
}

func TestBesideWith_ServesTheReceiverAtItsPathAndEverythingElseAsBefore(t *testing.T) {
	answer := func(code int) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(code) })
	}
	h := besideWith(answer(http.StatusTeapot), usage.Path, answer(http.StatusAccepted))
	for path, want := range map[string]int{usage.Path: http.StatusAccepted, "/workspaces/v1alpha1/x": http.StatusTeapot} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, nil))
		assert.Equal(t, want, rec.Code, path)
	}
	rec := httptest.NewRecorder()
	besideWith(nil, usage.Path, answer(http.StatusAccepted)).
		ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/other", nil))
	assert.Equal(t, http.StatusNotFound, rec.Code, "with nothing beside, any other path is not found")
}

func TestUsageReceiver_NamesAWorkspaceByTheUIDOfAPodOfThisReleaseAlone(t *testing.T) {
	release := workspaceaccess.Release{Namespace: offRelease, Name: releaseNameConnector}
	// workspacePod is a place's Pod for release's workspace of the Bot named bot.
	workspacePod := func(namespace, uid, bot string, of workspaceaccess.Release) *corev1.Pod {
		return &corev1.Pod{Namespace: namespace, Name: bot, UID: types.UID("pod-" + uid),
			Labels: map[string]string{
				workspaceaccess.LabelReleaseNamespace: of.Namespace,
				workspaceaccess.LabelReleaseName:      of.Name,
				workspaceaccess.LabelBotNamespace:     offWatched,
				workspaceaccess.LabelBotName:          bot,
				workspaceaccess.LabelBotUID:           "uid-" + bot,
			}}
	}
	other := workspaceaccess.Release{Namespace: offRelease, Name: "other"}
	places := withSandboxes(workspaceOptions{namespace: "garam-workspaces"})
	kube := kubefake.NewClientset(
		workspacePod(places.sandboxNamespace, "sandbox", "a", release),
		workspacePod(places.namespace, "pod", "b", release),
		workspacePod(places.sandboxNamespace, "theirs", "c", other),
		workspacePod("elsewhere", "elsewhere", "d", release),
	)
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	const issuer = "https://kubernetes.default.svc.cluster.local"
	buffer := usage.NewBuffer()
	receiver, _ := usageReceiver(options{}, places, usageEnv{
		kube: kube,
		keys: keySet{bottoken.Issuer{URL: issuer, Keys: jose.JSONWebKeySet{Keys: []jose.JSONWebKey{
			{Key: key.Public(), KeyID: "sa-key", Algorithm: string(jose.RS256), Use: "sig"}}}}},
		release: release,
		declarations: &taskDeclarations{applied: map[string]declaration.AppliedBot{
			"a": {DeclarationID: "decl-a", UID: "uid-a"},
			"b": {DeclarationID: "decl-b", UID: "uid-b"},
			"c": {DeclarationID: "decl-c", UID: "uid-c"},
			"d": {DeclarationID: "decl-d", UID: "uid-d"},
		}},
		buffer: buffer,
		log:    slog.New(slog.DiscardHandler),
	}, []string{gatewaySender})

	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key},
		(&jose.SignerOptions{}).WithType("JWT").WithHeader("kid", "sa-key"))
	require.NoError(t, err)
	now := time.Now()
	token, err := jwt.Signed(signer).Claims(jwt.Claims{Issuer: issuer,
		Subject: "system:serviceaccount:egress-gateway:sluice", Audience: jwt.Audience{usage.DefaultAudience},
		IssuedAt: jwt.NewNumericDate(now), Expiry: jwt.NewNumericDate(now.Add(time.Hour))}).Serialize()
	require.NoError(t, err)

	uids := []string{"sandbox", "pod", "theirs", "elsewhere"}
	events := make([]map[string]any, 0, len(uids))
	for _, uid := range uids {
		events = append(events, map[string]any{"specversion": "1.0", "id": uid, "source": "/sluice/node-a",
			"type": "sh.garam.sluice.llm.usage", "subject": "pod-" + uid, "datacontenttype": "application/json",
			"time": "2026-12-18T10:00:00Z",
			"data": map[string]any{"workspace": "pod-" + uid, "secret": map[string]any{"caller": "mvmd", "name": "anthropic"},
				"model": "claude-sonnet", "minute": "2026-12-18T10:00:00Z", "requests": 1}})
	}
	body, err := json.Marshal(events)
	require.NoError(t, err)
	post := httptest.NewRequest(http.MethodPost, usage.Path, bytes.NewReader(body))
	post.Header.Set("Authorization", "Bearer "+token)
	post.Header.Set("Content-Type", "application/cloudevents-batch+json")
	answer := httptest.NewRecorder()
	receiver.ServeHTTP(answer, post)
	require.Equal(t, http.StatusAccepted, answer.Code)

	held, _, _ := buffer.Pending(connection.MaxUsagePerReport)
	named := map[string]string{}
	for _, e := range held {
		named[e.ID] = e.Data.DeclarationID
	}
	assert.Equal(t, map[string]string{"sandbox": "decl-a", "pod": "decl-b"}, named)
}
