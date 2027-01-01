package bodytoken_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	authenticationv1 "k8s.io/api/authentication/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	kubefake "k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"

	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"

	"github.com/garamsh/garam/bot/operator/internal/bodytoken"
	"github.com/garamsh/garam/bot/operator/internal/tokenbroker"
	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess"
)

const (
	// minted is the subject the Bot's process brought for its federated tool.
	minted = "mira's own"
	// computer and toolsOne are two of the body's containers.
	computer          = "computer"
	toolsOne          = "tools-1"
	bodies, sandboxes = "bodies", "sandboxes"
	audience          = "sandbox-node-api"
	place             = "agent-sandbox-body"
	body, bodyUID     = "workspace-1", "pod-uid-1"
	bodyNode          = "node-1"
	botUID            = "mira-uid"
	node, tool        = "node-api", "tool"
	hub, docs, deploy = "hub", "docs", "deploy"
)

var mira = workspaceaccess.Bot{Namespace: "team-a", Name: "mira"}

// rig is a cluster with mira's body, whose tool servers are hub, docs and deploy in the order of their
// containers, and what the connector knows of mira.
type rig struct {
	*bodytoken.Service
	cfg  bodytoken.Config
	kube *kubefake.Clientset
	now  time.Time
	// asked are the requests for a ServiceAccount's token, and of whose.
	asked   []authenticationv1.TokenRequestSpec
	account string

	// tools are what mira has now, and toolsErr that it cannot be told.
	tools    map[string]workspaceaccess.PlaceTool
	toolsErr error
	// way is whether mira has one open, and subjects what the tool proxy was last given.
	way      bool
	subjects map[string]string
	// computers are whose the Sandboxes are, and declared the Bots garam declares.
	computers map[string]tokenbroker.Workspace
	declared  map[string]tokenbroker.Bot
}

func newRig(t *testing.T) *rig {
	t.Helper()
	r := &rig{
		kube: kubefake.NewClientset(bodyPod(t, bodyUID)), now: time.Now(), way: true,
		tools: map[string]workspaceaccess.PlaceTool{
			hub: {Name: hub, Controller: true}, docs: {Name: docs}, deploy: {Name: deploy, Audience: "deploy.example"},
		},
		computers: map[string]tokenbroker.Workspace{
			sandboxes + "/" + body: {UID: "sandbox-uid", BotNamespace: mira.Namespace, BotName: mira.Name, BotUID: botUID},
		},
		declared: map[string]tokenbroker.Bot{mira.String(): {DeclarationID: "b-1", UID: botUID}},
	}
	r.kube.PrependReactor("create", "serviceaccounts", func(action k8stesting.Action) (bool, runtime.Object, error) {
		create := action.(k8stesting.CreateActionImpl)
		if create.GetSubresource() != "token" {
			return false, nil, nil
		}
		request := create.GetObject().(*authenticationv1.TokenRequest)
		r.asked, r.account = append(r.asked, request.Spec), create.Name
		request.Status = authenticationv1.TokenRequestStatus{
			Token: "token-of-the-body", ExpirationTimestamp: metav1.NewTime(r.now.Add(10 * time.Minute))}
		return true, request, nil
	})
	r.cfg = bodytoken.Config{
		Kube: r.kube, Namespace: bodies, ComputerNamespace: sandboxes, Audience: audience, Place: place,
		Workspace: func(_ context.Context, namespace, name string) (tokenbroker.Workspace, bool, error) {
			of, ok := r.computers[namespace+"/"+name]
			return of, ok, nil
		},
		Bot: func(namespace, name string) (tokenbroker.Bot, bool) {
			bot, ok := r.declared[namespace+"/"+name]
			return bot, ok
		},
		Tools: r, Issuer: proxy{rig: r}, Ways: r, Now: func() time.Time { return r.now },
	}
	r.start(t)
	return r
}

// start is a start of the connector, which keeps nothing of the one before.
func (r *rig) start(t *testing.T) {
	t.Helper()
	var err error
	r.Service, err = bodytoken.New(r.cfg)
	require.NoError(t, err)
}

// bodyPod is mira's body as its provider makes it, as far as its tokens go.
func bodyPod(t *testing.T, uid string) *corev1.Pod {
	t.Helper()
	plugin := func(name, url string) map[string]any {
		return map[string]any{"name": name, "settings": map[string]any{"url": url}}
	}
	spec, err := json.Marshal(map[string]any{"plugins": []any{
		map[string]any{"name": "brain"}, plugin(computer, "https://node.example:9443"),
		plugin("tools-0", "https://tools.example/tools/"+hub), plugin(toolsOne, "https://tools.example/tools/"+docs),
		plugin("tools-2", "https://tools.example/tools/"+deploy),
	}})
	require.NoError(t, err)
	return &corev1.Pod{
		Name: body, Namespace: bodies, UID: types.UID(uid), Labels: map[string]string{"bot.garam.sh/workspace": body},
		Spec: corev1.PodSpec{NodeName: bodyNode, ServiceAccountName: "body." + body, Containers: []corev1.Container{
			{Name: "core"}, {Name: "adapter", Env: []corev1.EnvVar{{Name: "ADAM_SPEC", Value: string(spec)}}},
		}},
	}
}

func (r *rig) Tool(
	_ context.Context, bot workspaceaccess.Bot, uid, provider, name string,
) (workspaceaccess.PlaceTool, bool, error) {
	if bot != mira || uid != botUID || provider != place {
		return workspaceaccess.PlaceTool{}, false, errors.New("another's tools are asked for")
	}
	held, ok := r.tools[name]
	return held, ok, r.toolsErr
}

func (r *rig) AtWay(uid string) bool { return r.way && uid == botUID }

func (r *rig) OpenWayToken(_ context.Context, _ workspaceaccess.Bot, uid, tool string) (access.Token, error) {
	if !r.AtWay(uid) {
		return access.Token{}, bodytoken.ErrNoWay
	}
	return access.Token{Token: "way-token-of-" + tool, ExpiresIn: 600}, nil
}

// proxy is the place's tool proxy.
type proxy struct {
	workspaceaccess.ToolIssuer
	rig *rig
}

func (p proxy) ToolTokens(
	_ context.Context, _ workspaceaccess.Bot, _ string, tools []workspaceaccess.PlaceTool, subjects map[string]string,
) (map[string]access.Token, error) {
	p.rig.subjects = subjects
	answer := map[string]access.Token{}
	for _, tool := range tools {
		token := "token-of-" + tool.Name
		if tool.Audience != "" {
			token += " by " + subjects[tool.Name]
		}
		answer[tool.Name] = access.Token{Token: token, ExpiresIn: 3600}
	}
	return answer, nil
}

// box is a container of mira's body as the gateway names it.
func box(container string) tokenbroker.Box {
	return tokenbroker.Box{PodUID: bodyUID, Container: container, Namespace: bodies, Pod: body, Node: bodyNode}
}

// token is what the gateway is given for asks.
func (r *rig) token(t *testing.T, asks tokenbroker.Box, connection string) (string, error) {
	t.Helper()
	grant, err := r.Grant(t.Context(), asks, connection)
	if err != nil {
		return "", err
	}
	assert.Equal(t, botUID, grant.Bot)
	assert.Equal(t, connection == tool, grant.OfRun)
	token, life, err := grant.Issue(t.Context())
	if err == nil {
		assert.Positive(t, life)
		assert.Len(t, grant.Hosts, 1)
		token += " to " + grant.Hosts[0]
	}
	return token, err
}

func TestEachBoxIsGivenItsOwnTokenAndNoOthers(t *testing.T) {
	r := newRig(t)
	r.KeepSubjects(botUID, map[string]string{deploy: minted})
	bodys := "token-of-the-body to node.example:9443"
	want := map[string]map[string]string{
		"core": {}, "launcher": {}, "brain": {}, "tools-3": {}, "another": {}, "": {},
		"adapter": {node: bodys}, computer: {node: bodys},
		"tools-0": {tool: "way-token-of-hub to tools.example"},
		toolsOne:  {tool: "token-of-docs to tools.example"},
		"tools-2": {tool: "token-of-deploy by " + minted + " to tools.example"},
	}
	check := func(when string) {
		for container, tokens := range want {
			for _, connection := range []string{node, tool, hub, docs, "github", ""} {
				got, err := r.token(t, box(container), connection)
				if tokens[connection] == "" {
					require.ErrorIs(t, err, tokenbroker.ErrNotGranted, "%s: %s asks for %q", when, container, connection)
					continue
				}
				require.NoError(t, err, "%s: %s asks for %q", when, container, connection)
				assert.Equal(t, tokens[connection], got, "%s: %s asks for %q", when, container, connection)
			}
		}
	}
	check("at first")
	assert.Equal(t, "body."+body, r.account)
	require.NotEmpty(t, r.asked)
	assert.Equal(t, []string{audience}, r.asked[0].Audiences)
	assert.Equal(t, int64(600), *r.asked[0].ExpirationSeconds)
	assert.Equal(t, &authenticationv1.BoundObjectReference{APIVersion: "v1", Kind: "Pod", Name: body, UID: bodyUID},
		r.asked[0].BoundObjectRef, "it ends with the Pod")

	r.start(t)
	r.KeepSubjects(botUID, map[string]string{deploy: minted})
	check("after the connector started again")
}

func TestAToolsTokenNeedsAnOpenWayAndTheComputersNone(t *testing.T) {
	r := newRig(t)
	r.KeepSubjects(botUID, map[string]string{deploy: minted})
	r.way = false

	for _, container := range []string{"tools-0", toolsOne, "tools-2"} {
		_, err := r.token(t, box(container), tool)
		require.ErrorIs(t, err, tokenbroker.ErrNoRun, container)
	}
	assert.Nil(t, r.subjects, "the tool proxy is asked for nothing")
	_, err := r.token(t, box("adapter"), node)
	require.NoError(t, err, "the adapter ends what a run left once its way has ended")
}

func TestABoxThatIsNoBodysNowIsGivenNothing(t *testing.T) {
	remade := func(r *rig, t *testing.T) {
		t.Helper()
		require.NoError(t, r.kube.Tracker().Delete(corev1.SchemeGroupVersion.WithResource("pods"), bodies, body))
		require.NoError(t, r.kube.Tracker().Add(bodyPod(t, "pod-uid-2")))
	}
	changed := func(change func(*corev1.Pod)) func(*rig, *testing.T) {
		return func(r *rig, t *testing.T) {
			t.Helper()
			pod := bodyPod(t, bodyUID)
			change(pod)
			require.NoError(t, r.kube.Tracker().Update(corev1.SchemeGroupVersion.WithResource("pods"), pod, bodies))
		}
	}
	for name, change := range map[string]func(*rig, *testing.T){
		"a Pod made again under the name": remade,
		"a Pod that is gone": func(r *rig, t *testing.T) {
			t.Helper()
			require.NoError(t, r.kube.Tracker().Delete(corev1.SchemeGroupVersion.WithResource("pods"), bodies, body))
		},
		"a Pod that ends":              changed(func(p *corev1.Pod) { p.DeletionTimestamp = &metav1.Time{Time: time.Now()} }),
		"a Pod on no node yet":         changed(func(p *corev1.Pod) { p.Spec.NodeName = "" }),
		"a Pod that is no body's":      changed(func(p *corev1.Pod) { p.Spec.ServiceAccountName = "default" }),
		"a body with no computer":      func(r *rig, _ *testing.T) { delete(r.computers, sandboxes+"/"+body) },
		"a Bot garam declares no more": func(r *rig, _ *testing.T) { delete(r.declared, mira.String()) },
		"a Bot made again": func(r *rig, _ *testing.T) {
			r.declared[mira.String()] = tokenbroker.Bot{DeclarationID: "b-1", UID: "another"}
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			for container, connection := range map[string]string{computer: node, toolsOne: tool} {
				_, err := r.token(t, box(container), connection)
				require.NoError(t, err, "the control: %s", container)
			}
			change(r, t)
			for container, connection := range map[string]string{computer: node, toolsOne: tool} {
				_, err := r.token(t, box(container), connection)
				require.ErrorIs(t, err, tokenbroker.ErrNotGranted, container)
			}
		})
	}
	r := newRig(t)
	elsewhere, unnamed, ofAnotherNode, ofNoNode := box(computer), box(computer), box(computer), box(computer)
	elsewhere.Namespace, unnamed.PodUID, ofAnotherNode.Node, ofNoNode.Node = sandboxes, "", "node-2", ""
	for _, asks := range []tokenbroker.Box{elsewhere, unnamed, ofAnotherNode, ofNoNode} {
		_, err := r.token(t, asks, node)
		require.ErrorIs(t, err, tokenbroker.ErrNotGranted)
	}
}

func TestABodyOnNoNodeIsNotOnAGatewaysNodeThatIsNotKnown(t *testing.T) {
	r := newRig(t)
	pod := bodyPod(t, bodyUID)
	pod.Spec.NodeName = ""
	require.NoError(t, r.kube.Tracker().Update(corev1.SchemeGroupVersion.WithResource("pods"), pod, bodies))
	asks := box(computer)
	asks.Node = ""

	_, err := r.token(t, asks, node)

	require.ErrorIs(t, err, tokenbroker.ErrNotGranted)
}

func TestAToolIsGivenWhatTheBotHasNow(t *testing.T) {
	r := newRig(t)
	delete(r.tools, docs)
	_, err := r.token(t, box(toolsOne), tool)
	require.ErrorIs(t, err, tokenbroker.ErrNotGranted, "a tool taken from the declaration, while the body runs on")

	r.toolsErr = errors.New("not read yet")
	_, err = r.token(t, box(toolsOne), tool)
	require.Error(t, err)
	assert.NotErrorIs(t, err, tokenbroker.ErrNotGranted, "a right that cannot be read now is not lost")
}

func TestAFederatedToolWaitsForTheBotsOwnToken(t *testing.T) {
	r := newRig(t)
	waits := func(why string) {
		t.Helper()
		_, err := r.token(t, box("tools-2"), tool)
		require.ErrorContains(t, err, "brought no token of its own", why)
		assert.NotErrorIs(t, err, tokenbroker.ErrNotGranted, why)
	}
	waits("none was brought")
	r.KeepSubjects("another-uid", map[string]string{deploy: "another's"})
	waits("another Bot's is not mira's")
	r.KeepSubjects(botUID, map[string]string{deploy: minted})
	_, err := r.token(t, box("tools-2"), tool)
	require.NoError(t, err)

	r.start(t)
	waits("the connector started again")
	r.KeepSubjects(botUID, map[string]string{deploy: minted})
	r.now = r.now.Add(time.Hour)
	waits("her process brought none for long")
	r.KeepSubjects(botUID, map[string]string{deploy: minted})
	r.KeepSubjects(botUID, nil)
	waits("her process brings none any more")
}
