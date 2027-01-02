package enginechange_test

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"slices"
	"strconv"
	"testing"
	"time"

	botv1 "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"github.com/garamsh/garam/bot/api/declaration/v1alpha1/manifest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	coordinationv1 "k8s.io/api/coordination/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/utils/ptr"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/garamsh/garam/bot/operator/internal/controller"
	"github.com/garamsh/garam/bot/operator/internal/enginechange"
	"github.com/garamsh/garam/bot/operator/internal/enginechange/kube"
)

const (
	namespace, mira = "team-a", "mira"
	workspace       = "w-mira"
	claude          = "claude-code"
	codex           = "codex"
	adam            = enginechange.Body
	release         = "garam/connector"
	// passEvery is how often the connector goes over the bots' engines.
	passEvery = 15
)

// The three that are killed.
type part int

const (
	nobody part = iota
	theProcess
	theConnector
	theManager
)

func (p part) String() string { return [...]string{"nobody", "process", "connector", "manager"}[p] }

// plan is what happens in a world: the changes of the declaration, by the second they come at, and the kills, by
// the number of the moment. There is a moment before and one after each step of the three.
type plan struct {
	from    string
	changes map[int]string
	kills   map[int]part
	// seconds is how long the world goes on.
	seconds int
	// deaf is the seconds from and to which garam takes no answer, and itself whether the work starts by itself.
	deaf   [2]int
	itself bool
	// nameless is whether garam names no run.
	nameless bool
	// breaks is the second from which the first engine does nothing any more, 0 for none, and inRun whether that
	// comes in the middle of a run. Its process then asks for no other turn.
	breaks int
	inRun  bool
	// marked is the second an administrator asks at for the change at once, 0 for none, and lingers the seconds from
	// and to which the Pods of an engine that is ended are still there, as on a node that does not answer.
	marked  int
	lingers [2]int
	// reformed is the second from which the body is wanted in another form, as after a change of its route, 0 for
	// none.
	reformed int
}

// world is a bot with its process, the connector and its manager, each of which does one step at a time, over the
// real decision of enginechange and the real reconciler.
type world struct {
	t     *testing.T
	ctx   context.Context
	plan  plan
	began time.Time
	now   time.Time
	// moment counts the moments before and after each step.
	moment int
	// by is the number of moments passed by each second.
	by []int
	// managers are the moments in the middle of the manager's own work. It holds nothing between two of them, so it
	// is killed at no other.
	managers []int

	garam *garam
	api   client.Client
	// text is what is kept on the workspace, and body whether the bot has one.
	text string
	body bool

	connector *enginechange.Service
	manager   *controller.BotReconciler
	// stale is whether the manager has something to look at again, and applied whether it has looked since the
	// kubelet did.
	stale, applied bool
	// declared is the engine the Bot declares.
	declared string
	// in is the part whose step is done now.
	in part

	process *process
	starts  int
	// sessions are what the adapter of each engine has done and answered, by the turn's name.
	sessions map[string]map[string]string
	// done counts how often each turn was done, and cut names the work that a change cut off.
	done map[string]int
	cut  []string
	// remade counts how often a running body was made anew.
	remade int
	// runs is whether a Pod of the engine is there, ways the open ways with the engine of each, and ended the
	// turns that were not answered as the engine was ended at once.
	runs  bool
	ways  map[string]string
	ended []string
}

// killed unwinds a part that was killed in the middle of a step.
type killed struct{ part part }

// process is one run of the bot's program, which goes on one step at each next.
type process struct {
	id, engine, form string
	next             func() (struct{}, bool)
	stop             func()
	// running is the turn whose run has begun and not ended.
	running *turn
}

func newWorld(t *testing.T, p plan) *world {
	t.Helper()
	scheme := runtime.NewScheme()
	for _, add := range []func(*runtime.Scheme) error{
		botv1.AddToScheme, corev1.AddToScheme, appsv1.AddToScheme, coordinationv1.AddToScheme,
	} {
		require.NoError(t, add(scheme))
	}
	// The API server applies the schema's defaults, which the fake one does not.
	parsed, err := manifest.Parse([]byte(`{"apiVersion": "` + botv1.GroupVersion.String() + `", "kind": "Bot",
		"metadata": {"namespace": "team-a", "name": "mira"}, 
		"spec": {"persona": {"role": "helper"}, "agent": {"harness": "` + p.from + `"},
			"workspaces": [{"name": "main", "template": {"lifetime": "Bot"}}]}}`))
	require.NoError(t, err)
	bot := parsed.(*botv1.Bot)
	bot.UID, bot.Generation = "mira-uid", 1
	claim := &coordinationv1.Lease{
		Namespace: namespace, Name: controller.ClaimLeaseName,
		Spec: coordinationv1.LeaseSpec{HolderIdentity: ptr.To(release)},
	}
	w := &world{
		t: t, ctx: t.Context(), plan: p, declared: p.from, now: time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), stale: true,
		api: fake.NewClientBuilder().WithScheme(scheme).WithObjects(bot, claim).
			WithStatusSubresource(&botv1.Bot{}).Build(),
		sessions: map[string]map[string]string{}, done: map[string]int{}, body: p.from == adam, ways: map[string]string{},
	}
	w.began = w.now
	w.garam = &garam{deafFrom: w.at(p.deaf[0]), deafTo: w.at(p.deaf[1])}
	w.startConnector()
	w.startManager()

	return w
}

func (w *world) at(second int) time.Time { return w.now.Add(time.Duration(second) * time.Second) }

// step does one step of part, with the moments before and after it.
func (w *world) step(do func()) {
	w.pass()
	do()
	w.pass()
}

// pass is one moment, at which the plan may kill a part. One that is in the middle of a step does no more of it.
func (w *world) pass() {
	w.moment++
	if w.in == theManager {
		w.managers = append(w.managers, w.moment)
	}
	dead := w.plan.kills[w.moment]
	switch dead {
	case nobody:
		return
	case theProcess:
		if w.process == nil {
			return
		}
		w.process.id = "" // it ends where its own code goes on, as what it asked of the connector is done without it
		return
	case theConnector:
		w.startConnector()
	case theManager:
		w.startManager()
		w.stale = true
	}
	if w.in == dead {
		panic(killed{dead})
	}
}

// as runs do as part, as far as it comes before the part is killed.
func (w *world) as(p part, do func()) {
	before := w.in
	w.in = p
	defer func() {
		w.in = before
		if r := recover(); r != nil {
			if r != (killed{p}) {
				panic(r)
			}
		}
	}()
	do()
}

func (w *world) startConnector() {
	writes := interceptor.NewClient(w.api.(client.WithWatch), interceptor.Funcs{
		SubResourcePatch: func(
			ctx context.Context, c client.Client, sub string, o client.Object, patch client.Patch,
			opts ...client.SubResourcePatchOption,
		) error {
			var err error
			w.step(func() {
				err = c.SubResource(sub).Patch(ctx, o, patch, opts...)
				w.stale = true
			})
			return err
		},
	})
	var err error
	w.connector, err = enginechange.New(enginechange.Config{
		Records: w, Words: kube.Words{Client: writes}, Bodies: w, Now: func() time.Time { return w.now },
	})
	require.NoError(w.t, err)
}

func (w *world) startManager() {
	writes := interceptor.NewClient(w.api.(client.WithWatch), interceptor.Funcs{
		Create: func(ctx context.Context, c client.WithWatch, o client.Object, opts ...client.CreateOption) error {
			var err error
			w.step(func() { err = c.Create(ctx, o, opts...) })
			return err
		},
		Update: func(ctx context.Context, c client.WithWatch, o client.Object, opts ...client.UpdateOption) error {
			var err error
			w.step(func() { err = c.Update(ctx, o, opts...) })
			return err
		},
		SubResourceUpdate: func(
			ctx context.Context, c client.Client, sub string, o client.Object, opts ...client.SubResourceUpdateOption,
		) error {
			var err error
			w.step(func() { err = c.SubResource(sub).Update(ctx, o, opts...) })
			return err
		},
	})
	w.manager = &controller.BotReconciler{
		Client: writes, Scheme: w.api.Scheme(), Image: "registry.example/garam-bot@sha256:1", Release: release, Bodies: w.api,
	}
}

// Record implements enginechange.Records.
func (w *world) Record(context.Context, string) (string, bool, error) { return w.text, true, nil }

// SetRecord implements enginechange.Records.
func (w *world) SetRecord(_ context.Context, _, was, text string) error {
	if was != w.text {
		return errors.New("another wrote it")
	}
	w.step(func() { w.text = text })

	return nil
}

// DeleteBody implements enginechange.Bodies.
func (w *world) DeleteBody(context.Context, string) error {
	w.step(func() {
		require.NotEqual(w.t, adam, w.process.engine, "a body went whose bot runs on it")
		w.body = false
	})

	return nil
}

// Renew implements enginechange.Bodies.
func (w *world) Renew(context.Context, string) error {
	w.step(func() {
		if !w.body || w.remade > 0 || w.plan.reformed == 0 || w.now.Before(w.start(w.plan.reformed)) {
			return
		}
		assert.Empty(w.t, w.ways, "a body was made anew while a way was open")
		w.remade++
	})

	return nil
}

// Halt implements enginechange.Bodies.
func (w *world) Halt(context.Context, string) (bool, error) {
	w.step(func() {
		for _, t := range w.garam.turns {
			if t.outs > 0 && t.answered == 0 && !t.acked && !slices.Contains(w.ended, t.name) {
				w.ended = append(w.ended, t.name)
			}
		}
		w.runs = !w.now.Before(w.start(w.plan.lingers[0])) && w.now.Before(w.start(w.plan.lingers[1]))
	})

	return !w.runs, nil
}

func (w *world) endWays(context.Context) error {
	w.step(func() { clear(w.ways) })

	return nil
}

// start is the time of second.
func (w *world) start(second int) time.Time { return w.began.Add(time.Duration(second) * time.Second) }

// broken is whether the first engine does nothing any more, on which p runs.
func (w *world) broken(p *process) bool {
	return w.plan.breaks > 0 && p.engine == w.plan.from && !w.now.Before(w.start(w.plan.breaks))
}

func (w *world) bot() *botv1.Bot {
	bot := &botv1.Bot{}
	require.NoError(w.t, w.api.Get(w.ctx, client.ObjectKey{Namespace: namespace, Name: mira}, bot))

	return bot
}

// run has the world go on for the plan's seconds, in each of which every part does one step.
func (w *world) run() {
	for second := range w.plan.seconds {
		w.by = append(w.by, w.moment)
		if engine, changed := w.plan.changes[second]; changed {
			bot := w.bot()
			bot.Spec.Agent.Harness, w.declared = engine, engine
			bot.Generation++
			require.NoError(w.t, w.api.Update(w.ctx, bot))
			w.stale = true
		}
		if w.plan.marked > 0 && second == w.plan.marked {
			bot := w.bot()
			bot.Annotations = map[string]string{enginechange.AnnotationNow: strconv.FormatInt(bot.Generation, 10)}
			require.NoError(w.t, w.api.Update(w.ctx, bot))
		}
		if w.stale {
			w.stale, w.applied = false, true
			w.as(theManager, func() {
				before := w.bot().Status
				request := ctrl.Request{}
				request.Namespace, request.Name = namespace, mira
				_, err := w.manager.Reconcile(w.ctx, request)
				require.NoError(w.t, err)
				w.stale = w.stale || !equality.Semantic.DeepEqual(w.bot().Status, before)
			})
		}
		w.kubelet()
		if second%passEvery == 0 {
			w.as(theConnector, func() {
				bot := w.bot()
				word := false
				for _, c := range bot.Status.Conditions {
					word = word || c.Type == enginechange.ConditionReady
				}
				_ = w.connector.Settle(w.ctx, enginechange.Pass{
					Workspace: workspace, Bot: w.asked(), Declared: bot.Spec.Agent.Harness, Word: word, EndWays: w.endWays,
				})
			})
		}
		if w.process != nil {
			w.process.next()
		}
		w.now = w.now.Add(time.Second)
	}
	w.process.stop()
}

func (w *world) asked() enginechange.Bot {
	return enginechange.Bot{Namespace: namespace, Name: mira, UID: "mira-uid"}
}

// kubelet runs the process of the Pod the StatefulSet wants, in place of one of another form, and starts one again
// that has ended.
func (w *world) kubelet() {
	if !w.applied && w.process != nil && w.process.id != "" {
		return
	}
	w.applied = false
	set := &appsv1.StatefulSet{}
	if w.api.Get(w.ctx, client.ObjectKey{Namespace: namespace, Name: mira}, set) != nil {
		return
	}
	form := fmt.Sprint(set.Spec.Template.Annotations, set.Spec.Template.Spec.Containers[0].Args)
	if w.process != nil && w.process.id != "" && w.process.form == form {
		return
	}
	engine := set.Spec.Template.Annotations[enginechange.AnnotationEngine]
	if w.process != nil {
		ordinary := w.process.engine != engine && !enginechange.Waits(w.process.engine, engine)
		if running := w.process.running; !ordinary && w.process.form != form && running != nil && w.process.id != "" &&
			!slices.Contains(w.ended, running.name) {
			w.cut = append(w.cut, running.name)
		}
		for _, t := range w.garam.turns {
			t.today = t.today || ordinary && t.outs > 0 && t.answered == 0
		}
		w.process.stop()
		if w.process.engine != engine {
			if w.plan.marked > 0 {
				assert.False(w.t, w.runs, "the next engine starts beside the one before")
				assert.Empty(w.t, w.ways, "a way of the engine before is open as the next one starts")
			}
			// What the engine before knew is not known to the next one.
			delete(w.sessions, w.process.engine)
		}
	}
	files := &corev1.ConfigMap{}
	require.NoError(w.t, w.api.Get(w.ctx, client.ObjectKey{Namespace: namespace, Name: mira + "-bot"}, files))
	arg := set.Spec.Template.Spec.Containers[0].Args[2]
	read, err := manifest.Parse([]byte(files.Data[arg[len("/etc/garam-bot/bot/"):]]))
	require.NoError(w.t, err)
	require.Equal(w.t, engine, read.(*botv1.Bot).Spec.Agent.Harness, "the process has the Bot file of another engine")
	w.starts++
	p := &process{id: fmt.Sprintf("process-%d", w.starts), engine: engine, form: form}
	p.next, p.stop = iter.Pull(func(yield func(struct{}) bool) { w.live(p, yield) })
	w.process = p
	if engine == adam {
		w.body = true
	}
}
