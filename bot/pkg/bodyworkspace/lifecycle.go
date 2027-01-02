package bodyworkspace

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/client-go/dynamic"
	"k8s.io/utils/ptr"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/podguest"
)

// Create makes the computer and, once it runs, the body beside it (LIFE-1). A body of another form than
// the wanted one is made anew and keeps its volume.
func (p *Provider) Create(ctx context.Context, name v1alpha1.Name, spec v1alpha1.Spec) (v1alpha1.Workspace, bool, error) {
	if len(spec.SecretBindings) > 0 {
		return v1alpha1.Workspace{}, false, fmt.Errorf("%w: secret bindings: the model is the brain's to call", v1alpha1.ErrUnsupported)
	}
	done, err := p.take(ctx, name)
	if err != nil {
		return v1alpha1.Workspace{}, false, err
	}
	defer done()
	ws, created, err := p.cfg.Computers.Create(ctx, name, spec)
	if err != nil {
		return v1alpha1.Workspace{}, false, err
	}
	ws, err = p.withBody(ctx, ws)

	return ws, created && err == nil, err
}

// Get returns the workspace, which runs while its computer and its body do.
func (p *Provider) Get(ctx context.Context, name v1alpha1.Name) (v1alpha1.Workspace, error) {
	ws, err := p.cfg.Computers.Get(ctx, name)
	if err != nil || ws.Status.Phase != v1alpha1.PhaseRunning {
		return ws, err
	}
	pod, err := p.bodyPod(ctx, name)
	if err != nil {
		return v1alpha1.Workspace{}, err
	}
	ws.Status = p.statusOf(name, pod)

	return ws, nil
}

// List returns every workspace, ordered by name.
func (p *Provider) List(ctx context.Context) ([]v1alpha1.Workspace, error) {
	all, err := p.cfg.Computers.List(ctx)
	if err != nil {
		return nil, err
	}
	pods, err := p.kube.CoreV1().Pods(p.cfg.Namespace).List(ctx, metav1.ListOptions{LabelSelector: labelWorkspace})
	if err != nil {
		return nil, fmt.Errorf("list the bodies: %w", err)
	}
	byName := make(map[string]*corev1.Pod, len(pods.Items))
	for i := range pods.Items {
		byName[pods.Items[i].Name] = &pods.Items[i]
	}
	for i := range all {
		if all[i].Status.Phase == v1alpha1.PhaseRunning {
			all[i].Status = p.statusOf(all[i].Name, byName[string(all[i].Name)])
		}
	}

	return all, nil
}

// Start starts the computer and, once it runs, the body (LIFE-3).
func (p *Provider) Start(ctx context.Context, name v1alpha1.Name) (v1alpha1.Workspace, error) {
	done, err := p.take(ctx, name)
	if err != nil {
		return v1alpha1.Workspace{}, err
	}
	defer done()
	ws, err := p.cfg.Computers.Start(ctx, name)
	if err != nil {
		return v1alpha1.Workspace{}, err
	}

	return p.withBody(ctx, ws)
}

// Stop ends the body, keeping its volume, and stops the computer (LIFE-3).
func (p *Provider) Stop(ctx context.Context, name v1alpha1.Name, grace time.Duration) (v1alpha1.Workspace, error) {
	done, err := p.take(ctx, name)
	if err != nil {
		return v1alpha1.Workspace{}, err
	}
	defer done()
	if _, err := p.cfg.Computers.Get(ctx, name); err != nil {
		return v1alpha1.Workspace{}, err
	}
	p.setRemaking(name, false)
	if err := ignoreNotFound(p.kube.CoreV1().Pods(p.cfg.Namespace).Delete(ctx, string(name), metav1.DeleteOptions{})); err != nil {
		return v1alpha1.Workspace{}, fmt.Errorf("end the body of %s: %w", name, err)
	}

	return p.cfg.Computers.Stop(ctx, name, grace)
}

// Halt stops the workspace as Stop does, and answers whether the Pods of its body and its computer are known to be
// gone, so that neither does anything more. A Pod on a node that does not answer is not, until the cluster lets go
// of it. It waits for none (bot ADR 0153 decision 20).
func (p *Provider) Halt(ctx context.Context, name v1alpha1.Name) (gone bool, err error) {
	if _, err := p.Stop(ctx, name, 0); err != nil {
		return false, err
	}
	pod, err := p.bodyPod(ctx, name)
	if err != nil || pod != nil {
		return false, err
	}

	return p.cfg.Computers.Ended(ctx, name)
}

// Delete deletes the body and then the workspace, so that a body never outlives the name it is found by
// (LIFE-4).
func (p *Provider) Delete(ctx context.Context, name v1alpha1.Name) error {
	done, err := p.take(ctx, name)
	if err != nil {
		return err
	}
	defer done()
	if err := p.deleteBody(ctx, name); err != nil {
		return err
	}

	return p.cfg.Computers.Delete(ctx, name)
}

// DeleteBody deletes the body of name with its volume, its policies and its identity, and leaves the
// workspace, for a bot that another engine runs (bot ADR 0153 decision 17). It is idempotent.
func (p *Provider) DeleteBody(ctx context.Context, name v1alpha1.Name) error {
	done, err := p.take(ctx, name)
	if err != nil {
		return err
	}
	defer done()

	return p.deleteBody(ctx, name)
}

// Renew makes a body that runs anew where the form it is wanted in has changed, as after a change of its route. It
// starts no body that does not run, except one it ended and could not make again in the same call. Where no other form
// can be told, it leaves the body and keeps why, as acquiring the workspace does. The caller has no run go on
// meanwhile.
func (p *Provider) Renew(ctx context.Context, name v1alpha1.Name) error {
	done, err := p.take(ctx, name)
	if err != nil {
		return err
	}
	defer done()
	ws, err := p.cfg.Computers.Get(ctx, name)
	if err != nil {
		return ignoreWorkspaceGone(err)
	}
	if ws.Status.Phase != v1alpha1.PhaseRunning {
		p.setRemaking(name, false)
		return nil
	}
	held, err := p.bodyPod(ctx, name)
	if err != nil {
		return err
	}
	runs := held != nil && held.DeletionTimestamp == nil && !ended(held)
	// One that is still ending is waited for in a later call.
	if !runs && (held != nil || !p.isRemaking(name)) {
		return nil
	}
	p.setRemaking(name, true)
	err = p.putBody(ctx, name)
	var unmet *UnmetError
	switch {
	case errors.As(err, &unmet):
		p.setRemaking(name, false)
		if p.hold(name, unmet.Error()) {
			p.cfg.Log.Error("a body is not made anew", "workspace", name, "error", err)
		}
		return nil
	case err != nil:
		return fmt.Errorf("make the body of %s anew: %w", name, err)
	}
	p.setRemaking(name, false)
	p.hold(name, "")

	return nil
}

func (p *Provider) isRemaking(name v1alpha1.Name) bool {
	p.mu.Lock()
	defer p.mu.Unlock()

	return p.remaking[name]
}

// setRemaking keeps whether Renew is in the middle of making the body of name anew.
func (p *Provider) setRemaking(name v1alpha1.Name, remaking bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !remaking {
		delete(p.remaking, name)
		return
	}
	p.remaking[name] = true
}

// ignoreWorkspaceGone is err, and nil where it says that there is no such workspace.
func ignoreWorkspaceGone(err error) error {
	if errors.Is(err, v1alpha1.ErrNotFound) {
		return nil
	}

	return err
}

// take waits until no other call makes or ends what name has, so that no body is left by one that a deletion
// overtook. done lets the next one go on.
func (p *Provider) take(ctx context.Context, name v1alpha1.Name) (done func(), err error) {
	for {
		p.mu.Lock()
		other, busy := p.busy[name]
		if !busy {
			mine := make(chan struct{})
			p.busy[name] = mine
			p.mu.Unlock()

			return func() {
				p.mu.Lock()
				defer p.mu.Unlock()
				delete(p.busy, name)
				close(mine)
			}, nil
		}
		p.mu.Unlock()
		select {
		case <-other:
		case <-ctx.Done():
			return nil, fmt.Errorf("another call changes %s: %w", name, ctx.Err())
		}
	}
}

func (p *Provider) deleteBody(ctx context.Context, name v1alpha1.Name) error {
	p.setRemaking(name, false)
	if _, err := v1alpha1.ParseName(string(name)); err != nil {
		return err
	}
	p.hold(name, "")
	core, rbac, identity := p.kube.CoreV1(), p.kube.RbacV1(), IdentityOf(name)
	for _, del := range []struct {
		what string
		call func(context.Context, string, metav1.DeleteOptions) error
		name string
	}{
		{"Pod", core.Pods(p.cfg.Namespace).Delete, string(name)},
		{"RoleBinding", rbac.RoleBindings(p.cfg.ComputerNamespace).Delete, identity},
		{"Role", rbac.Roles(p.cfg.ComputerNamespace).Delete, identity},
		{"ServiceAccount", core.ServiceAccounts(p.cfg.Namespace).Delete, identity},
		{"volume claim", core.PersistentVolumeClaims(p.cfg.Namespace).Delete, string(name)},
	} {
		if err := ignoreNotFound(del.call(ctx, del.name, metav1.DeleteOptions{})); err != nil {
			return fmt.Errorf("delete the %s of the body of %s: %w", del.what, name, err)
		}
	}

	return p.putPolicies(ctx, name, nil)
}

// withBody has ws's body made as it is now wanted, where its computer runs, and answers the two as one.
func (p *Provider) withBody(ctx context.Context, ws v1alpha1.Workspace) (v1alpha1.Workspace, error) {
	if ws.Status.Phase != v1alpha1.PhaseRunning {
		return ws, nil
	}
	err := p.putBody(ctx, ws.Name)
	var noPolicy *noPolicyError
	var unmet *UnmetError
	reason := ""
	switch {
	case errors.As(err, &noPolicy):
		reason = noPolicy.status()
	case errors.As(err, &unmet):
		reason = unmet.Error()
	}
	if reason != "" {
		p.cfg.Log.Error("a body is not made", "workspace", ws.Name, "error", err)
		p.hold(ws.Name, reason)
		ws.Status = heldStatus(reason)
		return ws, nil
	}
	if err != nil {
		return v1alpha1.Workspace{}, err
	}
	p.hold(ws.Name, "")

	return p.Get(ctx, ws.Name)
}

// hold keeps why the body of name is not made, and nothing where reason is empty, and answers whether that
// changed what was kept.
func (p *Provider) hold(name v1alpha1.Name, reason string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	changed := p.held[name] != reason
	if reason == "" {
		delete(p.held, name)
		return changed
	}
	p.held[name] = reason

	return changed
}

// leftBehind is what a status says besides why no body is made, where the Bot is leaving its body.
const leftBehind = "; the Bot is leaving this body: set its engine back, or have the change done at once " +
	"(chart README, Bots on Adam)"

// putBody has the cluster hold the body of name in the form it is now wanted in.
func (p *Provider) putBody(ctx context.Context, name v1alpha1.Name) error {
	held, err := p.bodyPod(ctx, name)
	if err != nil {
		return err
	}
	runs := held != nil && held.DeletionTimestamp == nil && !ended(held)
	leaving, err := p.cfg.Bodies.Leaving(ctx, name)
	if err != nil {
		return fmt.Errorf("whether the Bot of %s leaves its body: %w", name, err)
	}
	// A body its Bot is leaving stays as it is, so that it ends the turns it has: what is declared now is the
	// other engine's.
	if runs && leaving {
		return nil
	}
	body, err := p.cfg.Bodies.Body(ctx, name)
	var unmet *UnmetError
	if leaving && errors.As(err, &unmet) {
		// The body that held the turns is gone, and only what is declared now could make another.
		return &UnmetError{Why: unmet.Why + leftBehind}
	}
	if err != nil {
		return fmt.Errorf("what the body of %s is: %w", name, err)
	}
	if err := body.check(); err != nil {
		return fmt.Errorf("the body of %s: %w", name, err)
	}
	pod, err := p.podOf(name, body)
	if err != nil {
		return fmt.Errorf("the body of %s: %w", name, err)
	}
	policies, err := p.policiesOf(name, body)
	if err != nil {
		return fmt.Errorf("the policies of the body of %s: %w", name, err)
	}
	if runs && held.Annotations[annotationForm] == pod.Annotations[annotationForm] {
		return p.putPolicies(ctx, name, policies)
	}

	// Nothing of a body is made, and none that runs is ended, before the policy is found.
	if err := p.findPolicy(ctx, pod); err != nil {
		return err
	}
	// An administrator reads this before putting a route's key in.
	p.cfg.Log.Info("the bodies' admission policy was found", "workspace", name)
	if held != nil {
		if err := p.endPod(ctx, held); err != nil {
			return err
		}
	}
	if err := p.clearTokens(ctx, name); err != nil {
		return err
	}
	if err := p.endProcesses(ctx, name); err != nil {
		return err
	}
	if err := p.putIdentity(ctx, name); err != nil {
		return err
	}
	// The policies come before the Pod, whose doors reach nothing without them.
	if err := p.putPolicies(ctx, name, policies); err != nil {
		return err
	}
	if err := p.putClaim(ctx, name); err != nil {
		return err
	}
	// Looked at again, since ending what was before may have taken minutes.
	if err := p.findPolicy(ctx, pod); err != nil {
		return err
	}
	// One that another call made meanwhile is looked at by the next.
	_, err = p.kube.CoreV1().Pods(p.cfg.Namespace).Create(ctx, pod, metav1.CreateOptions{})
	if err != nil && !apierrors.IsAlreadyExists(err) {
		return fmt.Errorf("create the body of %s: %w", name, err)
	}

	return nil
}

func (p *Provider) putClaim(ctx context.Context, name v1alpha1.Name) error {
	claims := p.kube.CoreV1().PersistentVolumeClaims(p.cfg.Namespace)
	held, err := claims.Get(ctx, string(name), metav1.GetOptions{})
	switch {
	case err == nil && held.DeletionTimestamp != nil:
		return fmt.Errorf("%w: the volume of the body of %s", v1alpha1.ErrDeleting, name)
	case err == nil:
		return nil
	case !apierrors.IsNotFound(err):
		return fmt.Errorf("get the volume claim of the body of %s: %w", name, err)
	}
	if _, err := claims.Create(ctx, p.claimOf(name), metav1.CreateOptions{}); err != nil && !apierrors.IsAlreadyExists(err) {
		return fmt.Errorf("create the volume claim of the body of %s: %w", name, err)
	}

	return nil
}

// putIdentity makes the body's ServiceAccount and what gives it its computer. The connector may change no
// Role, so one of another content is made anew.
func (p *Provider) putIdentity(ctx context.Context, name v1alpha1.Name) error {
	account := p.accountOf(name)
	_, err := p.kube.CoreV1().ServiceAccounts(p.cfg.Namespace).Create(ctx, account, metav1.CreateOptions{})
	if err != nil && !apierrors.IsAlreadyExists(err) {
		return fmt.Errorf("create the ServiceAccount of the body of %s: %w", name, err)
	}

	roles, role := p.kube.RbacV1().Roles(p.cfg.ComputerNamespace), p.roleOf(name)
	heldRole, err := roles.Get(ctx, role.Name, metav1.GetOptions{})
	if err == nil && !equality.Semantic.DeepEqual(heldRole.Rules, role.Rules) {
		if err := ignoreNotFound(roles.Delete(ctx, role.Name, metav1.DeleteOptions{})); err != nil {
			return fmt.Errorf("delete the Role of the body of %s: %w", name, err)
		}
		heldRole = nil
	}
	if ignoreNotFound(err) != nil {
		return fmt.Errorf("get the Role of the body of %s: %w", name, err)
	}
	if err != nil || heldRole == nil {
		if _, err := roles.Create(ctx, role, metav1.CreateOptions{}); err != nil && !apierrors.IsAlreadyExists(err) {
			return fmt.Errorf("create the Role of the body of %s: %w", name, err)
		}
	}
	_, err = p.kube.RbacV1().RoleBindings(p.cfg.ComputerNamespace).Create(ctx, p.bindingOf(name), metav1.CreateOptions{})
	if err != nil && !apierrors.IsAlreadyExists(err) {
		return fmt.Errorf("create the RoleBinding of the body of %s: %w", name, err)
	}

	return nil
}

// putPolicies has the cluster hold policies as the EgressPolicies of the body of name, and no other of it.
func (p *Provider) putPolicies(ctx context.Context, name v1alpha1.Name, policies []*unstructured.Unstructured) error {
	client := p.dynamic.Resource(egressPolicies).Namespace(p.cfg.Namespace)
	list, err := client.List(ctx, metav1.ListOptions{LabelSelector: labelWorkspace + "=" + string(name)})
	if err != nil {
		return fmt.Errorf("list the egress policies of the body of %s: %w", name, err)
	}
	held := make(map[string]*unstructured.Unstructured, len(list.Items))
	for i := range list.Items {
		held[list.Items[i].GetName()] = &list.Items[i]
	}
	for _, policy := range policies {
		if err := p.putPolicy(ctx, client, held[policy.GetName()], policy); err != nil {
			return fmt.Errorf("write the egress policy %s: %w", policy.GetName(), err)
		}
		delete(held, policy.GetName())
	}
	for left := range held {
		if err := ignoreNotFound(client.Delete(ctx, left, metav1.DeleteOptions{})); err != nil {
			return fmt.Errorf("delete the egress policy %s: %w", left, err)
		}
	}

	return nil
}

func (p *Provider) putPolicy(ctx context.Context, client dynamic.ResourceInterface, held, policy *unstructured.Unstructured) error {
	if held == nil {
		_, err := client.Create(ctx, policy, metav1.CreateOptions{})
		return err
	}
	if equality.Semantic.DeepEqual(held.Object["spec"], policy.Object["spec"]) {
		return nil
	}
	next := held.DeepCopy()
	next.Object["spec"] = policy.Object["spec"]
	_, err := client.Update(ctx, next, metav1.UpdateOptions{})

	return err
}

// endPod deletes held and waits until it is gone, within SettleTimeout.
func (p *Provider) endPod(ctx context.Context, held *corev1.Pod) error {
	pods := p.kube.CoreV1().Pods(p.cfg.Namespace)
	// Only this Pod: one that another call made meanwhile under the name is left.
	err := pods.Delete(ctx, held.Name, metav1.DeleteOptions{Preconditions: &metav1.Preconditions{UID: ptr.To(held.UID)}})
	if ignoreNotFound(err) != nil {
		return fmt.Errorf("end the body of %s: %w", held.Name, err)
	}
	ctx, cancel := context.WithTimeout(ctx, p.cfg.SettleTimeout)
	defer cancel()
	for {
		now, err := p.bodyPod(ctx, v1alpha1.Name(held.Name))
		if err != nil {
			return err
		}
		if now == nil || now.UID != held.UID {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("the body of %s did not end within %s: %w", held.Name, p.cfg.SettleTimeout, ctx.Err())
		case <-time.After(p.pollEvery):
		}
	}
}

// ended says whether pod runs no more and is not started again, as one its node put out.
func ended(pod *corev1.Pod) bool {
	return pod.Status.Phase == corev1.PodFailed || pod.Status.Phase == corev1.PodSucceeded
}

// statusOf is the status of a workspace whose computer runs, from its body's Pod, nil where it has none. A
// workspace without a body is stopped, since acquiring it again makes one. One whose wanted body is not made
// says why, as Create did, also while a body of an earlier form runs.
func (p *Provider) statusOf(name v1alpha1.Name, pod *corev1.Pod) v1alpha1.Status {
	p.mu.Lock()
	reason := p.held[name]
	p.mu.Unlock()
	switch {
	case reason != "":
		return heldStatus(reason)
	case pod == nil || ended(pod):
		return v1alpha1.Status{Phase: v1alpha1.PhaseStopped}
	case pod.DeletionTimestamp != nil:
		return v1alpha1.Status{Phase: v1alpha1.PhaseStopping}
	case podguest.WaitsForRoom(pod):
		return v1alpha1.Status{Phase: v1alpha1.PhasePending, Reason: v1alpha1.PendingNoRoom}
	}
	for _, c := range pod.Status.Conditions {
		if c.Type == corev1.PodReady && c.Status == corev1.ConditionTrue {
			return v1alpha1.Status{Phase: v1alpha1.PhaseRunning}
		}
	}
	var waiting []string
	for _, c := range pod.Status.ContainerStatuses {
		if c.State.Waiting != nil {
			waiting = append(waiting, c.Name+": "+c.State.Waiting.Reason)
		}
	}

	return v1alpha1.Status{Phase: v1alpha1.PhasePending, Reason: "the body starts " + strings.Join(waiting, ", ")}
}

func ignoreNotFound(err error) error {
	if apierrors.IsNotFound(err) {
		return nil
	}

	return err
}
