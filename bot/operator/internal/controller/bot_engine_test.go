package controller

import (
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	botv1 "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"github.com/garamsh/garam/bot/operator/internal/enginechange"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const otherHarness = "codex"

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
