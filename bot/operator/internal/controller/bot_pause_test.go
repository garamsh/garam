package controller

import (
	"time"

	botv1 "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	appsv1 "k8s.io/api/apps/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

var _ = Describe("Bot pause", func() {
	BeforeEach(func() { publishTrust(botTrustBundle) })

	at := func(second int) *metav1.Time {
		return &metav1.Time{Time: time.Date(2027, 1, 1, 0, 0, second, 0, time.UTC)}
	}
	replicas := func(namespace string) int32 {
		GinkgoHelper()
		return *getIn(namespace, "mira", &appsv1.StatefulSet{}).Spec.Replicas
	}

	It("ends the process of a stopped Bot, says so once it is gone, and runs it again on a later start", func() {
		namespace := newBotNamespace(botRelease, nil)
		bot := createMira(namespace)
		r := withBinding(newBotReconciler())
		reconcileBot(r, bot)
		Expect(replicas(namespace)).To(Equal(int32(1)), "control: nobody stopped it")
		before := templateOf(namespace)
		pod := botPodOf(getIn(namespace, "mira", &appsv1.StatefulSet{}), namespace)
		reportReady(pod)

		updateMira(namespace, func(bot *botv1.Bot) { bot.Spec.WorkspaceStop = at(10) })
		reconcileBot(r, bot)
		Expect(replicas(namespace)).To(Equal(int32(0)))
		Expect(templateOf(namespace)).To(Equal(before), "a stop is not a change of what it runs")
		Expect(runningOf(namespace, "mira").Status).To(Equal(metav1.ConditionTrue), "its process still ends its task")

		Expect(k8sClient.Delete(ctx, pod, &client.DeleteOptions{GracePeriodSeconds: ptr.To[int64](0)})).To(Succeed())
		reconcileBot(r, bot)
		running := runningOf(namespace, "mira")
		Expect(running.Status).To(Equal(metav1.ConditionFalse))
		Expect(running.Reason).To(Equal(botv1.ReasonPaused))
		Expect(running.ObservedGeneration).To(Equal(getIn(namespace, "mira", &botv1.Bot{}).Generation))

		By("staying stopped through another change, a manager that starts again, and a start no later than the stop")
		updateMira(namespace, func(bot *botv1.Bot) {
			bot.Spec.Persona.Role, bot.Spec.WorkspaceStart = "Editor", at(10)
		})
		again := withBinding(newBotReconciler())
		reconcileBot(again, bot)
		Expect(replicas(namespace)).To(Equal(int32(0)))
		Expect(runningOf(namespace, "mira").Reason).To(Equal(botv1.ReasonPaused))

		updateMira(namespace, func(bot *botv1.Bot) { bot.Spec.WorkspaceStart = at(11) })
		reconcileBot(again, bot)
		Expect(replicas(namespace)).To(Equal(int32(1)))
		Expect(runningOf(namespace, "mira").Reason).To(Equal(reasonStarting))
	})
})
