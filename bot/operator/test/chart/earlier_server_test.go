//go:build chart

package chart

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	botv1 "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	appsv1 "k8s.io/api/apps/v1"
	coordinationv1 "k8s.io/api/coordination/v1"
	corev1 "k8s.io/api/core/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/util/retry"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/garamsh/garam/bot/operator/internal/controller"
	"github.com/garamsh/garam/bot/operator/internal/declaration"
	declarationkube "github.com/garamsh/garam/bot/operator/internal/declaration/kube"
	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess"
	workspacekube "github.com/garamsh/garam/bot/operator/internal/workspaceaccess/kube"
)

const (
	serverRecord  = "grn:reference/iam/instance/one"
	serverRelease = "garam-system/garam"
	botsNamespace = "default"
	mira          = "mira"
)

// garamServer is a garam-server that answers the full set of its declarations at every poll.
type garamServer struct {
	mu   sync.Mutex
	held map[string]map[string]any
	// generations grow with each declaration written, as a garam-server's upgrade writes each again.
	generations map[string]int64
}

func (g *garamServer) declare(t *testing.T, id, manifest string) int64 {
	t.Helper()
	g.mu.Lock()
	defer g.mu.Unlock()
	g.held[id] = objectOf(t, manifest).Object
	g.generations[id]++
	return g.generations[id]
}

func (g *garamServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	after, _ := strconv.Atoi(r.URL.Query().Get("after"))
	total := 0
	changes := []map[string]any{}
	for id, object := range g.held {
		total += int(g.generations[id])
		changes = append(changes, map[string]any{"op": "apply", "id": id, "generation": g.generations[id], "object": object})
	}
	if after == total {
		changes = nil
		time.Sleep(20 * time.Millisecond)
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"cursor": strconv.Itoa(total), "full": after == 0, "changes": changes})
}

// upgradePlace is the connector's declarations and the manager's reconciler over one API server.
type upgradePlace struct {
	t      *testing.T
	client client.Client
	config *rest.Config
	garam  *garamServer
	url    string
	stop   func()
	declaration.Service
}

// restart ends the connector's process, if one runs, and starts another.
func (p *upgradePlace) restart() {
	p.t.Helper()
	p.stop()
	objects, err := declarationkube.New(p.config, []string{botsNamespace})
	must(p.t, err)
	ctx, cancel := context.WithCancel(context.Background())
	var running sync.WaitGroup
	running.Go(func() { _ = objects.Start(ctx) })
	if !objects.WaitForCacheSync(ctx) {
		p.t.Fatal("the connector's cache did not sync")
	}
	p.Service = declaration.NewService(declaration.Config{BaseURL: p.url, HTTP: http.DefaultClient, Record: serverRecord,
		Release: serverRelease, Namespaces: []string{botsNamespace}, Version: "0.0.0", Objects: objects,
		// The 10-minute pass, so the test sees what it does.
		After: func(time.Duration) <-chan time.Time { return time.After(200 * time.Millisecond) }})
	running.Go(func() { _ = p.Run(ctx) })
	p.stop = func() { cancel(); running.Wait() }
}

// applied waits until the connector reports declaration id applied at generation.
func (p *upgradePlace) applied(id string, generation int64) {
	p.t.Helper()
	var last declaration.Status
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		last, _ = p.Status()
		for _, result := range last.Declarations {
			if result.ID == id && result.Generation == generation && result.Outcome == declaration.Applied {
				return
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	p.t.Fatalf("%s is not applied at generation %d: %+v", id, generation, last.Declarations)
}

// classOf waits until the stored object's class, a Bot's of its first workspace, is want.
func (p *upgradePlace) classOf(kind, name, want string) {
	p.t.Helper()
	must(p.t, eventuallyDone(func() error {
		object := &unstructured.Unstructured{}
		object.SetAPIVersion(declaration.APIVersion)
		object.SetKind(kind)
		key := client.ObjectKey{Namespace: botsNamespace, Name: name}
		if err := p.client.Get(context.Background(), key, object); err != nil {
			return err
		}
		got, _, _ := unstructured.NestedString(object.Object, "spec", "class")
		if workspaces, _, _ := unstructured.NestedSlice(object.Object, "spec", "workspaces"); len(workspaces) > 0 {
			got, _, _ = unstructured.NestedString(workspaces[0].(map[string]any), "template", "class")
		}
		if got != want {
			return errClass(kind + " " + name + " has the class " + strconv.Quote(got) + ", want " + strconv.Quote(want))
		}
		return nil
	}))
}

type errClass string

func (e errClass) Error() string { return string(e) }

// ran is what a Bot runs as: a change of any of it starts its process again or makes it another workspace.
type ran struct {
	uid       types.UID
	template  corev1.PodTemplateSpec
	declared  workspaceaccess.Declared
	workspace string
}

// reconcile runs the manager's reconciler and the connector's status write over mira, and answers what it
// runs as.
func (p *upgradePlace) reconcile() ran {
	p.t.Helper()
	ctx, key := context.Background(), client.ObjectKey{Namespace: botsNamespace, Name: mira}
	r := &controller.BotReconciler{Client: p.client, Scheme: p.client.Scheme(), Release: serverRelease,
		Image: "example.com/runtime@sha256:" + strings.Repeat("0", 64), WorkspaceAudience: "garam-workspace"}
	must(p.t, retry.RetryOnConflict(retry.DefaultRetry, func() error {
		_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: key})
		return err
	}))
	set, bot := &appsv1.StatefulSet{}, &botv1.Bot{}
	must(p.t, p.client.Get(ctx, client.ObjectKey{Namespace: botsNamespace, Name: mira}, set))
	must(p.t, p.client.Get(ctx, key, bot))
	named := workspaceaccess.Bot{Namespace: botsNamespace, Name: mira}
	must(p.t, retry.RetryOnConflict(retry.DefaultRetry, func() error {
		return workspacekube.PluginStatus{Client: p.client}.WritePlugins(ctx, named, string(bot.UID),
			workspaceaccess.PluginReport{RestartObserved: time.Now()})
	}))
	declared, _, err := workspacekube.Bots{Reader: p.client}.Bot(ctx, named)
	must(p.t, err)
	release := workspaceaccess.Release{Namespace: releaseNamespace, Name: releaseName}
	name, _ := workspaceaccess.WorkspaceOf(release, named, declared.UID, "main")
	return ran{uid: bot.UID, template: set.Spec.Template, declared: declared, workspace: name}
}

func miraManifest(role, class string) string {
	return `{apiVersion: bot.garam.sh/v1alpha1, kind: Bot, metadata: {name: mira, namespace: default},
	  spec: {persona: {role: ` + role + `}, agent: {harness: claude-code},
	    workspaces: [{name: main, template: {` + class + `lifetime: Bot}}]}}`
}

func repoManifest(class string) string {
	return `{apiVersion: bot.garam.sh/v1alpha1, kind: Workspace, metadata: {name: repo, namespace: default},
	  spec: {` + class + `}}`
}

// replaceDefinitions has the API server serve interface 1's definitions of dir, as a chart's upgrade does.
func replaceDefinitions(t *testing.T, c client.Client, dir string) {
	t.Helper()
	for _, definition := range definitionsIn(t, dir) {
		must(t, retry.RetryOnConflict(retry.DefaultRetry, func() error {
			live := &apiextensionsv1.CustomResourceDefinition{}
			err := c.Get(context.Background(), client.ObjectKeyFromObject(definition), live)
			if apierrors.IsNotFound(err) {
				return c.Create(context.Background(), definition)
			}
			if err != nil {
				return err
			}
			live.Annotations, live.Spec = definition.Annotations, definition.Spec
			return c.Update(context.Background(), live)
		}))
		established(t, c, definition.Name)
	}
}

// TestUpgrade_ABotRunsOnThroughEachStepAndItsUndoing holds ADR 0135 on a real API server: a connector and a
// manager of this release beside definitions and a garam-server of the release before, then each replaced,
// then each put back. At every step a declaration is applied, and nothing a Bot runs as changes.
func TestUpgrade_ABotRunsOnThroughEachStepAndItsUndoing(t *testing.T) {
	const classed, repoClassed = "class: standard, ", "class: standard"
	ctx := context.Background()
	c, config := upgradeClusterAndConfig(t)
	must(t, botv1.AddToScheme(c.Scheme()))
	replaceDefinitions(t, c, before017)
	lease := &coordinationv1.Lease{Namespace: botsNamespace, Name: declaration.ClaimName,
		Spec: coordinationv1.LeaseSpec{HolderIdentity: ptr.To(serverRelease)}}
	must(t, c.Create(ctx, lease))
	garam := &garamServer{held: map[string]map[string]any{}, generations: map[string]int64{}}
	server := httptest.NewServer(garam)
	t.Cleanup(server.Close)
	p := &upgradePlace{t: t, client: c, config: config, garam: garam, url: server.URL, stop: func() {}}
	t.Cleanup(func() { p.stop() })

	// The definitions and the garam-server of the release before: made, changed, and the connector restarted.
	garam.declare(t, "repo", repoManifest(repoClassed))
	generation := garam.declare(t, mira, miraManifest("Lead", classed))
	p.restart()
	p.applied(mira, generation)
	p.applied("repo", 1)
	first := p.reconcile()
	generation = garam.declare(t, mira, miraManifest("Reviewer", classed))
	p.applied(mira, generation)
	before := p.reconcile()
	if before.uid != first.uid || reflect.DeepEqual(before.template, first.template) {
		t.Fatal("a changed role changes the Pod of the same Bot")
	}
	unchanged := func(step string) {
		t.Helper()
		if now := p.reconcile(); !reflect.DeepEqual(now, before) {
			t.Errorf("%s: the Bot runs as\n%+v\nit ran as\n%+v", step, now, before)
		}
	}
	p.restart()
	p.applied(mira, generation)
	p.classOf("Bot", mira, "standard")
	p.classOf("Workspace", "repo", "standard")
	unchanged("the connector restarted")

	// The definitions are replaced under a running connector, which never takes the Bot's token away.
	var held sync.WaitGroup
	watched, done := context.WithCancel(ctx)
	held.Go(func() {
		for watched.Err() == nil {
			if _, ok := p.Bot(botsNamespace, mira); !ok {
				t.Error("the Bot got no token while the definitions were replaced")
				return
			}
			time.Sleep(time.Millisecond)
		}
	})
	replaceDefinitions(t, c, filepath.Join(chartDir, "crds"))
	unchanged("the definitions replaced")
	p.classOf("Bot", mira, "")
	p.classOf("Workspace", "repo", "")
	unchanged("the class dropped")

	// garam-server is upgraded, which writes each declaration again without its class.
	garam.declare(t, "repo", repoManifest(""))
	generation = garam.declare(t, mira, miraManifest("Reviewer", ""))
	p.applied(mira, generation)
	unchanged("garam-server upgraded")

	// Undone, garam-server first.
	garam.declare(t, "repo", repoManifest(repoClassed))
	generation = garam.declare(t, mira, miraManifest("Reviewer", classed))
	p.applied(mira, generation)
	unchanged("garam-server put back")
	done()
	held.Wait()
	replaceDefinitions(t, c, before017)
	unchanged("the definitions put back")
	p.classOf("Bot", mira, "standard")
	p.classOf("Workspace", "repo", "standard")
	p.applied(mira, generation)
	unchanged("the class put back")

	// A Bot with a class is deleted as any other.
	bot := &botv1.Bot{}
	must(t, c.Get(ctx, client.ObjectKey{Namespace: botsNamespace, Name: mira}, bot))
	p.stop()
	objects, err := declarationkube.New(config, []string{botsNamespace})
	must(t, err)
	must(t, objects.Delete(ctx, declaration.Held{Ref: declaration.Ref{Kind: "Bot", Namespace: botsNamespace, Name: mira},
		UID: string(bot.UID), ResourceVersion: bot.ResourceVersion}))
	if err := c.Get(ctx, client.ObjectKeyFromObject(bot), bot); !apierrors.IsNotFound(err) {
		t.Errorf("the deleted Bot is still there: %v", err)
	}
}
