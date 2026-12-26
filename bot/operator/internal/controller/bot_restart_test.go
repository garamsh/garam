package controller

import (
	"time"

	botv1 "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// updateMira applies change to the Bot mira of namespace, as its connector writes a declaration.
func updateMira(namespace string, change func(*botv1.Bot)) {
	GinkgoHelper()
	bot := getIn(namespace, "mira", &botv1.Bot{})
	change(bot)
	Expect(k8sClient.Update(ctx, bot)).To(Succeed())
}

func templateOf(namespace string) corev1.PodTemplateSpec {
	GinkgoHelper()
	return getIn(namespace, "mira", &appsv1.StatefulSet{}).Spec.Template
}

// reportReady reports pod's runtime container ready.
func reportReady(pod *corev1.Pod) {
	GinkgoHelper()
	pod.Status.ContainerStatuses = []corev1.ContainerStatus{{Name: botContainerName, Ready: true, Image: botImage,
		ImageID: botImage, State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}}}
	Expect(k8sClient.Status().Update(ctx, pod)).To(Succeed())
}

var _ = Describe("Bot Pod replacement", func() {
	BeforeEach(func() { publishTrust(botTrustBundle) })

	DescribeTable("changes the Pod template once what the runtime reads changes",
		func(change func(*BotReconciler, string)) {
			namespace := newBotNamespace(botRelease, nil)
			bot := createMira(namespace)
			r := withBinding(newBotReconciler())
			reconcileBot(r, bot)
			before := templateOf(namespace)

			change(r, namespace)
			reconcileBot(r, bot)

			after := templateOf(namespace)
			Expect(after.Annotations[annotationBotDigest]).NotTo(Equal(before.Annotations[annotationBotDigest]))
		},
		Entry("the model", func(_ *BotReconciler, namespace string) {
			updateMira(namespace, func(bot *botv1.Bot) { bot.Spec.Agent.Model = "claude-sonnet-5-6" })
		}),
		Entry("a tool", func(_ *BotReconciler, namespace string) {
			updateMira(namespace, func(bot *botv1.Bot) {
				bot.Spec.Permissions.Tools = []botv1.ToolPermission{{Name: "hub"}}
			})
		}),
		Entry("the persona", func(_ *BotReconciler, namespace string) {
			updateMira(namespace, func(bot *botv1.Bot) { bot.Spec.Persona.Instructions = "Review each change." })
		}),
		Entry("the permissions", func(_ *BotReconciler, namespace string) {
			updateMira(namespace, func(bot *botv1.Bot) {
				bot.Spec.Permissions.Egress = []botv1.EgressPermission{{Host: "example.com"}}
			})
		}),
		Entry("the harness", func(_ *BotReconciler, namespace string) {
			updateMira(namespace, func(bot *botv1.Bot) { bot.Spec.Agent.Harness = "codex" })
		}),
		Entry("the controller binding's file", func(r *BotReconciler, _ string) {
			binding(r).MessageSourceURL = "https://other.example.test"
		}),
	)

	It("keeps the Pod template, and the Bot running, when only what the connector reads changes", func() {
		namespace := newBotNamespace(botRelease, nil)
		bot := createMira(namespace)
		r := withBinding(newBotReconciler())
		reconcileBot(r, bot)
		before := templateOf(namespace)
		reportReady(botPodOf(getIn(namespace, "mira", &appsv1.StatefulSet{}), namespace))

		asked := metav1.NewTime(time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC))
		updateMira(namespace, func(bot *botv1.Bot) {
			bot.Spec.WorkspaceStart, bot.Spec.WorkspaceRestart = &asked, &asked
			bot.Spec.Plugins = []botv1.Plugin{{Name: "node", Version: "1.0.0", Enabled: true,
				Ref: "registry.example.com/plugins/node@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"}}
			bot.Annotations[botv1.AnnotationSourceGeneration] = "2"
		})
		reconcileBot(r, bot)

		Expect(templateOf(namespace)).To(Equal(before))
		Expect(getIn(namespace, "mira-bot", &corev1.ConfigMap{}).Data[botFileName]).To(ContainSubstring("workspaceRestart"),
			"the Bot file is still written whole")
		running := runningOf(namespace, "mira")
		Expect(running.Status).To(Equal(metav1.ConditionTrue))
		Expect(running.ObservedGeneration).To(Equal(int64(2)), "the process runs what this generation asks of it")
	})

	It("keeps the Pod template when it reconciles the same declaration again", func() {
		namespace := newBotNamespace(botRelease, nil)
		bot := createMira(namespace)
		updateMira(namespace, func(bot *botv1.Bot) {
			bot.Spec.Persona.Config = []botv1.ConfigFile{{Path: "b.md", Content: "b"}, {Path: "a.md", Content: "a"}}
			bot.Spec.Permissions.Tools = []botv1.ToolPermission{{Name: "hub"}, {Name: "docs"}}
		})
		r := withBinding(newBotReconciler())
		reconcileBot(r, bot)
		before := templateOf(namespace)

		for range 5 {
			reconcileBot(r, bot)
			Expect(templateOf(namespace)).To(Equal(before))
		}
	})

	It("reports a new generation running only from a Pod of its template", func() {
		namespace := newBotNamespace(botRelease, nil)
		bot := createMira(namespace)
		r := newBotReconciler()
		reconcileBot(r, bot)
		set := getIn(namespace, "mira", &appsv1.StatefulSet{})
		earlier := botPodOf(set, namespace)
		reportReady(earlier)
		reconcileBot(r, bot)
		Expect(runningOf(namespace, "mira").Status).To(Equal(metav1.ConditionTrue))

		updateMira(namespace, func(bot *botv1.Bot) { bot.Spec.Agent.Model = "claude-sonnet-5-6" })
		reconcileBot(r, bot)

		running := runningOf(namespace, "mira")
		Expect(running.Status).To(Equal(metav1.ConditionFalse), "the ready Pod runs the earlier declaration")
		Expect(running.Reason).To(Equal(reasonStarting))
		Expect(running.ObservedGeneration).To(Equal(int64(2)))

		Expect(k8sClient.Delete(ctx, earlier, client.GracePeriodSeconds(0))).To(Succeed())
		reportReady(botPodOf(set, namespace))
		reconcileBot(r, bot)

		running = runningOf(namespace, "mira")
		Expect(running.Status).To(Equal(metav1.ConditionTrue))
		Expect(running.ObservedGeneration).To(Equal(int64(2)))
	})
})
