package controller

import (
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	botv1 "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"github.com/garamsh/garam/bot/operator/internal/enginechange"
	appsv1 "k8s.io/api/apps/v1"
	authorizationv1 "k8s.io/api/authorization/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const otherHarness = "codex"

// mainWorkspace is the workspace mira works in.
var mainWorkspace = botv1.WorkspaceAttachment{Name: "main", Template: &botv1.WorkspaceTemplate{Lifetime: botv1.LifetimeBot}}

// declare has mira of namespace declare harness.
func declare(namespace, harness string) {
	GinkgoHelper()
	updateMira(namespace, func(bot *botv1.Bot) { bot.Spec.Agent.Harness = harness })
}

// say gives the connector's word that mira may change to engine, for generation.
func say(namespace, engine string, generation int64) {
	GinkgoHelper()
	bot := getIn(namespace, "mira", &botv1.Bot{})
	bot.Status.Conditions = enginechange.WithWord(bot.Status.Conditions, generation, engine)
	Expect(k8sClient.Status().Update(ctx, bot)).To(Succeed())
}

// engineOf is the engine mira's Pods are made for, and the Bot file they read.
func engineOf(namespace string) (engine, file string) {
	GinkgoHelper()
	template := templateOf(namespace)
	return template.Annotations[enginechange.AnnotationEngine], template.Spec.Containers[0].Args[2]
}

func filesOf(namespace string) map[string]string {
	GinkgoHelper()
	return getIn(namespace, "mira-bot", &corev1.ConfigMap{}).Data
}

// earlier reads each Bot as it was, like a cache that has not seen its last change.
type earlier struct {
	client.Client
	bot *botv1.Bot
}

func (c earlier) Get(ctx context.Context, key client.ObjectKey, object client.Object, options ...client.GetOption) error {
	if bot, ok := object.(*botv1.Bot); ok {
		c.bot.DeepCopyInto(bot)
		return nil
	}
	return c.Client.Get(ctx, key, object, options...)
}

var _ = Describe("Bot engine", func() {
	const (
		ownFile  = botFileDir + "/" + botFileName
		bodyFile = botFileDir + "/" + bodyBotFileName
	)
	var (
		namespace string
		bot       *botv1.Bot
		r         *BotReconciler
	)
	BeforeEach(func() {
		publishTrust(botTrustBundle)
		namespace = newBotNamespace(botRelease, nil)
		bot = createMira(namespace)
		updateMira(namespace, func(bot *botv1.Bot) { bot.Spec.Workspaces = []botv1.WorkspaceAttachment{mainWorkspace} })
		r = newBotReconciler()
		r.Bodies = k8sClient
	})

	It("writes nothing on a Pod, and waits for no word, where bodies are off", func() {
		r.Bodies = nil
		reconcileBot(r, bot)
		Expect(templateOf(namespace).Annotations).To(HaveLen(1), "the digest alone")
		declare(namespace, enginechange.Body)
		reconcileBot(r, bot)

		Expect(templateOf(namespace).Annotations).To(HaveLen(1))
		Expect(templateOf(namespace).Spec.Containers[0].Args[2]).To(Equal(ownFile))
		Expect(filesOf(namespace)).To(HaveLen(1))
		Expect(filesOf(namespace)[botFileName]).To(ContainSubstring("harness: " + enginechange.Body))
		held := getIn(namespace, "mira", &botv1.Bot{})
		Expect(held.Status.Conditions).To(HaveLen(1))
		Expect(held.Status.ObservedGeneration).To(Equal(held.Generation))
	})

	DescribeTable("keeps what the process runs until the connector's word for this declaration, in both directions",
		func(from, to, before, after string) {
			declare(namespace, from)
			reconcileBot(r, bot)
			template := templateOf(namespace)
			engine, file := engineOf(namespace)
			Expect(engine).To(Equal(from))
			Expect(file).To(Equal(botFileDir + "/" + before))

			declare(namespace, to)
			updateMira(namespace, func(bot *botv1.Bot) { bot.Spec.Persona.Instructions = "Another word." })
			generation := getIn(namespace, "mira", &botv1.Bot{}).Generation
			for _, word := range []func(){
				func() {},
				func() { say(namespace, to, generation-1) },
				func() { say(namespace, from, generation) },
			} {
				word()
				reconcileBot(r, bot)
				Expect(templateOf(namespace)).To(Equal(template), "the Pod is not replaced")
				Expect(filesOf(namespace)[before]).NotTo(ContainSubstring("Another word."), "its instructions wait with its engine")
				held := getIn(namespace, "mira", &botv1.Bot{})
				Expect(held.Status.ObservedGeneration).To(Equal(generation - 2))
				Expect(runningOf(namespace, "mira").ObservedGeneration).To(Equal(generation-2), "the declaration the process runs")
			}

			say(namespace, to, generation)
			reconcileBot(r, bot)

			engine, file = engineOf(namespace)
			Expect(engine).To(Equal(to))
			Expect(file).To(Equal(botFileDir + "/" + after))
			Expect(filesOf(namespace)[after]).To(ContainSubstring("Another word."))
			Expect(filesOf(namespace)[before]).To(ContainSubstring("harness: "+from), "the Pod before may start again meanwhile")
			Expect(getIn(namespace, "mira", &botv1.Bot{}).Status.ObservedGeneration).To(Equal(generation))
		},
		Entry("to the body", toolBotHarness, enginechange.Body, botFileName, bodyBotFileName),
		Entry("from the body", enginechange.Body, toolBotHarness, bodyBotFileName, botFileName),
	)

	It("says in the Running condition that the change waits, and what an administrator's waits for", func() {
		reconcileBot(r, bot)
		Expect(runningOf(namespace, "mira").Message).NotTo(ContainSubstring("engine"))
		declare(namespace, enginechange.Body)
		reconcileBot(r, bot)
		Expect(runningOf(namespace, "mira").Message).To(ContainSubstring(
			"is still " + toolBotHarness + ". It changes to " + enginechange.Body))
		Expect(runningOf(namespace, "mira").Message).To(ContainSubstring("A bot on Adam's body"), "where to look when it takes long")

		held := getIn(namespace, "mira", &botv1.Bot{})
		held.Status.Conditions = enginechange.WithWaiting(held.Status.Conditions, held.Generation, "It waits for a Pod.")
		Expect(k8sClient.Status().Update(ctx, held)).To(Succeed())
		reconcileBot(r, bot)
		Expect(runningOf(namespace, "mira").Message).To(HaveSuffix(" It waits for a Pod."))
		engine, _ := engineOf(namespace)
		Expect(engine).To(Equal(toolBotHarness), "what it waits for is no word")

		say(namespace, enginechange.Body, held.Generation)
		reconcileBot(r, bot)
		Expect(runningOf(namespace, "mira").Message).NotTo(ContainSubstring("engine"))
	})

	DescribeTable("says that the engine and the first workspace are changed one after the other",
		func(before []botv1.WorkspaceAttachment) {
			const apart = "Change the two one after the other"
			second := botv1.WorkspaceAttachment{Name: "second", Template: mainWorkspace.Template}
			updateMira(namespace, func(bot *botv1.Bot) { bot.Spec.Workspaces = before })
			reconcileBot(r, bot)
			updateMira(namespace, func(bot *botv1.Bot) {
				bot.Spec.Agent.Harness = enginechange.Body
				bot.Spec.Workspaces = []botv1.WorkspaceAttachment{second}
			})
			held := getIn(namespace, "mira", &botv1.Bot{})
			held.Status.Conditions = enginechange.WithWaiting(held.Status.Conditions, held.Generation-1, "It waits for a Pod.")
			Expect(k8sClient.Status().Update(ctx, held)).To(Succeed())
			reconcileBot(r, bot)
			Expect(runningOf(namespace, "mira").Message).To(ContainSubstring(apart))
			Expect(runningOf(namespace, "mira").Message).NotTo(Or(ContainSubstring("between two runs"), ContainSubstring("waits for a Pod")))
			engine, _ := engineOf(namespace)
			Expect(engine).To(Equal(toolBotHarness))

			By("declaring the workspace before again, and the new one after the engine")
			updateMira(namespace, func(bot *botv1.Bot) { bot.Spec.Workspaces = before })
			reconcileBot(r, bot)
			Expect(runningOf(namespace, "mira").Message).NotTo(ContainSubstring(apart))
			say(namespace, enginechange.Body, getIn(namespace, "mira", &botv1.Bot{}).Generation)
			reconcileBot(r, bot)
			engine, _ = engineOf(namespace)
			Expect(engine).To(Equal(enginechange.Body))
			updateMira(namespace, func(bot *botv1.Bot) { bot.Spec.Workspaces = []botv1.WorkspaceAttachment{second} })
			reconcileBot(r, bot)
			Expect(runningOf(namespace, "mira").Message).NotTo(ContainSubstring("engine"))
			held = getIn(namespace, "mira", &botv1.Bot{})
			Expect(held.Status.ObservedGeneration).To(Equal(held.Generation))
		},
		Entry("where the Bot had another", []botv1.WorkspaceAttachment{mainWorkspace}),
		Entry("where the Bot had none", nil),
	)

	It("says nothing of the workspaces where another than the first changes with the engine", func() {
		reconcileBot(r, bot)
		updateMira(namespace, func(bot *botv1.Bot) {
			bot.Spec.Agent.Harness = enginechange.Body
			bot.Spec.Workspaces = append(bot.Spec.Workspaces, botv1.WorkspaceAttachment{Name: "second", Template: mainWorkspace.Template})
		})
		reconcileBot(r, bot)
		Expect(runningOf(namespace, "mira").Message).To(ContainSubstring("between two runs"))
	})

	It("holds no Bot without a workspace, and says that the body is unsupported for it", func() {
		updateMira(namespace, func(bot *botv1.Bot) { bot.Spec.Workspaces = nil })
		reconcileBot(r, bot)
		declare(namespace, enginechange.Body)
		reconcileBot(r, bot)
		engine, _ := engineOf(namespace)
		Expect(engine).To(Equal(enginechange.Body), "no other engine is run in its place")
		Expect(runningOf(namespace, "mira").Message).To(ContainSubstring("unsupported"))
		held := getIn(namespace, "mira", &botv1.Bot{})
		Expect(held.Status.ObservedGeneration).To(Equal(held.Generation))

		declare(namespace, toolBotHarness)
		reconcileBot(r, bot)
		engine, _ = engineOf(namespace)
		Expect(engine).To(Equal(toolBotHarness))
		Expect(runningOf(namespace, "mira").Message).NotTo(ContainSubstring("unsupported"))
	})

	It("gives a Bot's own ServiceAccount no right to have its engine changed at once", func() {
		declare(namespace, enginechange.Body)
		reconcileBot(r, bot)
		account := getIn(namespace, "mira", &corev1.ServiceAccount{})
		may := func(user, verb, subresource string) bool {
			review := &authorizationv1.SubjectAccessReview{Spec: authorizationv1.SubjectAccessReviewSpec{
				User: user, Groups: []string{"system:serviceaccounts", "system:serviceaccounts:" + namespace, "system:authenticated"},
				ResourceAttributes: &authorizationv1.ResourceAttributes{
					Namespace: namespace, Name: "mira", Group: botv1.GroupVersion.Group, Resource: "bots", Subresource: subresource, Verb: verb,
				},
			}}
			Expect(k8sClient.Create(ctx, review)).To(Succeed())
			return review.Status.Allowed
		}
		user := "system:serviceaccount:" + namespace + ":" + account.Name
		for _, verb := range []string{"create", "update", "patch", "delete"} {
			Expect(may(user, verb, "")).To(BeFalse(), verb)
			Expect(may(user, verb, "status")).To(BeFalse(), verb+" its status")
		}

		writer := metav1.ObjectMeta{Namespace: namespace, Name: "bot-writer"}
		role := &rbacv1.Role{ObjectMeta: writer, Rules: []rbacv1.PolicyRule{{
			APIGroups: []string{botv1.GroupVersion.Group}, Resources: []string{"bots"}, Verbs: []string{"patch"},
		}}}
		Expect(k8sClient.Create(ctx, role)).To(Succeed())
		Expect(k8sClient.Create(ctx, &rbacv1.RoleBinding{
			ObjectMeta: writer,
			RoleRef:    rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "Role", Name: writer.Name},
			Subjects:   []rbacv1.Subject{{Kind: rbacv1.UserKind, APIGroup: rbacv1.GroupName, Name: "an-administrator"}},
		})).To(Succeed())
		Eventually(func() bool { return may("an-administrator", "patch", "") }).Should(BeTrue(), "control: the API server asks for the right")
	})

	It("waits for no word between two engines that are no body", func() {
		reconcileBot(r, bot)
		declare(namespace, otherHarness)
		reconcileBot(r, bot)
		engine, file := engineOf(namespace)
		Expect(engine).To(Equal(otherHarness))
		Expect(file).To(Equal(ownFile))
	})

	It("holds a Bot whose Pod was made before bodies were turned on to the engine of its Bot file", func() {
		r.Bodies = nil
		reconcileBot(r, bot)
		r.Bodies = k8sClient
		declare(namespace, enginechange.Body)
		reconcileBot(r, bot)
		engine, file := engineOf(namespace)
		Expect(engine).To(Equal(toolBotHarness))
		Expect(file).To(Equal(ownFile))
	})

	It("keeps the engine also where the Bot file is gone", func() {
		reconcileBot(r, bot)
		declare(namespace, enginechange.Body)
		Expect(k8sClient.Delete(ctx, getIn(namespace, "mira-bot", &corev1.ConfigMap{}))).To(Succeed())
		reconcileBot(r, bot)
		engine, _ := engineOf(namespace)
		Expect(engine).To(Equal(toolBotHarness))
		held := getIn(namespace, "mira", &botv1.Bot{})
		Expect(held.Status.ObservedGeneration).To(BeNumerically("<", held.Generation))
	})

	It("believes no word that is in its cache alone", func() {
		reconcileBot(r, bot)
		declare(namespace, enginechange.Body)
		say(namespace, enginechange.Body, 2)
		cached := getIn(namespace, "mira", &botv1.Bot{})
		declare(namespace, toolBotHarness)
		r.Client = earlier{Client: k8sClient, bot: cached}

		_, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKeyFromObject(bot)})
		Expect(err).To(MatchError(ContainSubstring("modified")), "its status is of a Bot that has changed")

		engine, _ := engineOf(namespace)
		Expect(engine).To(Equal(toolBotHarness))
	})

	It("starts a Bot that never ran on the engine it declares", func() {
		declare(namespace, enginechange.Body)
		reconcileBot(r, bot)
		engine, file := engineOf(namespace)
		Expect(engine).To(Equal(enginechange.Body))
		Expect(file).To(Equal(bodyFile))
		Expect(metav1.IsControlledBy(getIn(namespace, "mira", &appsv1.StatefulSet{}), bot)).To(BeTrue())
	})
})
