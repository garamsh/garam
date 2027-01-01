package controller

import (
	botv1 "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"github.com/garamsh/garam/bot/operator/internal/declaration"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

const (
	thisRecord  = "grn:acme/iam/cluster/this"
	otherRecord = "grn:acme/iam/cluster/other"
)

// publishRecord writes the cluster's record beside the connector's trust bundle, or none.
func publishRecord(record string) {
	GinkgoHelper()
	trust := getIn(botReleaseNS, botTrustConfigMap, &corev1.ConfigMap{})
	delete(trust.Data, declaration.RecordKey)
	if record != "" {
		trust.Data[declaration.RecordKey] = record
	}
	Expect(k8sClient.Update(ctx, trust)).To(Succeed())
}

// createGarams creates the Bot name as record's connector applies one, then changed by change.
func createGarams(namespace, name, record string, change func(*botv1.Bot)) *botv1.Bot {
	GinkgoHelper()
	bot := &botv1.Bot{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace}, Spec: botv1.BotSpec{
		Persona: botv1.Persona{Role: toolBotRole}, Agent: botv1.Agent{Harness: toolBotHarness},
	}}
	Expect(declaration.Mark(bot, "Bot", declaration.Origin{Cluster: record, ID: name, Generation: 1})).To(Succeed())
	if change != nil {
		change(bot)
	}
	Expect(k8sClient.Create(ctx, bot)).To(Succeed())
	return bot
}

func availableOf(namespace, name string) *metav1.Condition {
	GinkgoHelper()
	return meta.FindStatusCondition(getIn(namespace, name, &botv1.Bot{}).Status.Conditions, botv1.ConditionAvailable)
}

func garamConnected() *BotReconciler {
	r := newBotReconciler()
	r.GaramConnected = true
	return r
}

var _ = Describe("Bot Controller on a cluster connected to garam", func() {
	BeforeEach(func() {
		publishTrust(botTrustBundle)
		publishRecord(thisRecord)
	})

	It("runs a Bot this record's garam declared", func() {
		namespace := newBotNamespace(botRelease, nil)
		bot := createGarams(namespace, "mira", thisRecord, nil)

		reconcileBot(garamConnected(), bot)

		Expect(*getIn(namespace, "mira", &appsv1.StatefulSet{}).Spec.Replicas).To(Equal(int32(1)))
		Expect(availableOf(namespace, "mira")).To(BeNil())
	})

	DescribeTable("builds no process for any other Bot, and says so on it",
		func(record string, change func(*botv1.Bot)) {
			namespace := newBotNamespace(botRelease, nil)
			bot := createGarams(namespace, "mira", record, change)

			reconcileBot(garamConnected(), bot)

			Expect(absentIn(namespace, "mira", &appsv1.StatefulSet{})).To(BeTrue())
			Expect(absentIn(namespace, "mira", &corev1.ServiceAccount{})).To(BeTrue())
			available := availableOf(namespace, "mira")
			Expect(available).NotTo(BeNil())
			Expect(available.Status).To(Equal(metav1.ConditionFalse))
			Expect(available.Reason).To(Equal(botv1.ReasonNotFromGaram))
			Expect(available.ObservedGeneration).To(Equal(int64(1)))
			Expect(runningOf(namespace, "mira").Status).To(Equal(metav1.ConditionFalse))
		},
		Entry("written by hand", thisRecord, func(b *botv1.Bot) { b.Labels, b.Annotations = nil, nil }),
		Entry("of another record", otherRecord, nil),
		Entry("without the record", thisRecord, func(b *botv1.Bot) { delete(b.Annotations, declaration.AnnotationRecord) }),
		Entry("without its source", thisRecord, func(b *botv1.Bot) { delete(b.Annotations, botv1.AnnotationSource) }),
		Entry("without its generation", thisRecord, func(b *botv1.Bot) { delete(b.Annotations, botv1.AnnotationSourceGeneration) }),
		Entry("without its owner", thisRecord, func(b *botv1.Bot) { delete(b.Labels, botv1.LabelManagedBy) }),
		Entry("of another controller", thisRecord, func(b *botv1.Bot) { b.Labels[botv1.LabelManagedBy] = botBinding }),
	)

	It("builds no process for a Bot that works for another, and says so on it", func() {
		namespace := newBotNamespace(botRelease, nil)
		worker := createGarams(namespace, "fix", thisRecord, func(b *botv1.Bot) {
			b.Spec.WorksFor = &botv1.WorksFor{Bot: toolBotName, As: botv1.WorksAsWorker}
		})

		for _, r := range []*BotReconciler{garamConnected(), newBotReconciler()} {
			reconcileBot(r, worker)

			Expect(absentIn(namespace, "fix", &appsv1.StatefulSet{})).To(BeTrue())
			available := availableOf(namespace, "fix")
			Expect(available).NotTo(BeNil())
			Expect(available.Reason).To(Equal("Stopped"))
			Expect(available.Message).To(ContainSubstring("spec.worksFor"))
		}

		By("keeping which Bot it works for")
		held := getIn(namespace, "fix", &botv1.Bot{})
		held.Spec.WorksFor.Bot = "other"
		Expect(k8sClient.Update(ctx, held)).To(MatchError(ContainSubstring("does not change")))
		held = getIn(namespace, "fix", &botv1.Bot{})
		held.Spec.WorksFor = nil
		Expect(k8sClient.Update(ctx, held)).To(MatchError(ContainSubstring("does not change")))
	})

	It("ends the process of a Bot that ran before garam was connected and deletes nothing, and runs it again without garam", func() {
		namespace := newBotNamespace(botRelease, nil)
		bot := createBotOwned(namespace, "local", false)
		reconcileBot(newBotReconciler(), bot)
		before := getIn(namespace, "local", &appsv1.StatefulSet{})
		Expect(*before.Spec.Replicas).To(Equal(int32(1)))
		claim := &corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Name: "workspace", Namespace: namespace},
			Spec: corev1.PersistentVolumeClaimSpec{
				AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
				Resources:   corev1.VolumeResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceStorage: resource.MustParse("1Gi")}},
			}}
		Expect(k8sClient.Create(ctx, claim)).To(Succeed())

		reconcileBot(garamConnected(), bot)

		after := getIn(namespace, "local", &appsv1.StatefulSet{})
		Expect(*after.Spec.Replicas).To(Equal(int32(0)))
		Expect(after.UID).To(Equal(before.UID))
		Expect(getIn(namespace, "local", &botv1.Bot{}).UID).To(Equal(bot.UID))
		Expect(absentIn(namespace, "local", &corev1.ServiceAccount{})).To(BeFalse())
		Expect(getIn(namespace, "workspace", &corev1.PersistentVolumeClaim{}).UID).To(Equal(claim.UID))
		Expect(availableOf(namespace, "local").Reason).To(Equal(botv1.ReasonNotFromGaram))

		reconcileBot(newBotReconciler(), bot)

		Expect(*getIn(namespace, "local", &appsv1.StatefulSet{}).Spec.Replicas).To(Equal(int32(1)))
		Expect(availableOf(namespace, "local")).To(BeNil(), "it is said no more")
	})

	It("touches no process of a Bot of garam's while no record is published, and builds none", func() {
		namespace := newBotNamespace(botRelease, nil)
		running, fresh := createGarams(namespace, "mira", thisRecord, nil), createGarams(namespace, "rin", thisRecord, nil)
		reconcileBot(garamConnected(), running)
		publishRecord("")

		reconcileBot(garamConnected(), running)
		reconcileBot(garamConnected(), fresh)

		Expect(*getIn(namespace, "mira", &appsv1.StatefulSet{}).Spec.Replicas).To(Equal(int32(1)))
		Expect(absentIn(namespace, "rin", &appsv1.StatefulSet{})).To(BeTrue())
		Expect(runningOf(namespace, "rin").Reason).To(Equal(reasonWaitingForTrust))
		Expect(availableOf(namespace, "rin")).To(BeNil())
	})
})
