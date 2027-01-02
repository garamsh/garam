package bodyworkspace

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// PolicyTemplate is the admission policy that holds the connector to the bodies' form, with its binding.
// Its $(NAME)s are RenderPolicy's to fill.
//
//go:embed admission-policy.yaml
var PolicyTemplate string

// PolicySettings are what a place puts into PolicyTemplate.
type PolicySettings struct {
	// Name is the policy's name and its binding's. It holds the release's, since both are cluster-wide.
	Name string
	// Connector is the user name of the connector's ServiceAccount.
	Connector string
	// Bodies and Sandboxes are the namespaces of the bodies and of their computers.
	Bodies, Sandboxes string
	// Prefix begins the name of each workspace of the release, and 40 hex digits end it.
	Prefix string
	// Audience is the node API's, the one a body's token is for.
	Audience string
	// AdamImage and AdapterImage are the body's images, by digest.
	AdamImage, AdapterImage string
	// Routes are the model routes.
	Routes map[string]Route
}

// hashToken stands for the hash of the text it is in, with every other token filled.
const hashToken = "$(HASH)"

// plainValue is a value that means itself in YAML and in a string of CEL.
var plainValue = regexp.MustCompile(`^[A-Za-z0-9][-A-Za-z0-9._:/@]*$`)

// RenderPolicy is the text of the place's policy, and the hash a Config names it by.
func RenderPolicy(s PolicySettings) (text, hash string, err error) {
	values := map[string]string{
		"$(NAME)": s.Name, "$(CONNECTOR)": s.Connector, "$(BODIES)": s.Bodies, "$(SANDBOXES)": s.Sandboxes,
		"$(PREFIX)": s.Prefix, "$(AUDIENCE)": s.Audience,
		"$(ADAM_IMAGE)": s.AdamImage, "$(ADAPTER_IMAGE)": s.AdapterImage,
	}
	for token, value := range values {
		if !plainValue.MatchString(value) {
			return "", "", fmt.Errorf("bodyworkspace: the policy's %s is %q", token, value)
		}
	}
	policies := make(map[string]string, len(s.Routes))
	for name, route := range s.Routes {
		if err := route.check(name); err != nil {
			return "", "", err
		}
		if _, held := policies[route.Secret]; held {
			return "", "", fmt.Errorf("bodyworkspace: two model routes name the Secret %s", route.Secret)
		}
		policies[route.Secret] = route.EgressPolicy
	}
	// A JSON object of strings is a map in CEL too, and its keys are in order.
	routes, err := json.Marshal(policies)
	if err != nil {
		return "", "", fmt.Errorf("encode the model routes: %w", err)
	}
	text = strings.ReplaceAll(PolicyTemplate, "$(ROUTES)", string(routes))
	for token, value := range values {
		text = strings.ReplaceAll(text, token, value)
	}
	sum := sha256.Sum256([]byte(text))
	hash = hex.EncodeToString(sum[:])

	return strings.ReplaceAll(text, hashToken, hash), hash, nil
}

// noPolicyError says that the policy was not found to hold the connector, and so that no body is made.
type noPolicyError struct {
	// why is what a workspace's status may say, and err what the API server said, which names the cluster's
	// own things.
	why string
	err error
}

func (e *noPolicyError) Error() string {
	if e.err == nil {
		return e.status()
	}

	return e.status() + ": " + e.err.Error()
}

func (e *noPolicyError) Unwrap() error { return e.err }

func (e *noPolicyError) status() string {
	return "no body is made, since the bodies' admission policy was not found: " + e.why
}

// refusalOfProbe is the cause the API server gives for refusing probe under the policy.
func (p *Provider) refusalOfProbe() string {
	return fmt.Sprintf("ValidatingAdmissionPolicy '%s' with binding '%s' denied request: "+
		"a body's Pod runs as the ServiceAccount of its own name (policy %s)", p.cfg.Policy, p.cfg.Policy, p.cfg.PolicyHash)
}

// probe is pod with another ServiceAccount, which the policy refuses and nothing else does.
func probe(pod *corev1.Pod) *corev1.Pod {
	probe := pod.DeepCopy()
	probe.Spec.ServiceAccountName = "default"

	return probe
}

// findPolicy asks the API server, by a dry run, whether it holds the connector to the very policy the place
// wrote, and answers a noPolicyError where that is not known.
func (p *Provider) findPolicy(ctx context.Context, pod *corev1.Pod) error {
	_, err := p.kube.CoreV1().Pods(p.cfg.Namespace).Create(ctx, probe(pod), metav1.CreateOptions{DryRun: []string{metav1.DryRunAll}})
	if err == nil {
		return &noPolicyError{why: "a Pod it refuses was let through"}
	}
	var status apierrors.APIStatus
	if !errors.As(err, &status) {
		return &noPolicyError{why: "the API server did not answer", err: err}
	}
	answer := status.Status()
	if answer.Code == http.StatusUnprocessableEntity && answer.Details != nil {
		for _, cause := range answer.Details.Causes {
			if cause.Message == p.refusalOfProbe() {
				return nil
			}
		}
	}

	return &noPolicyError{why: fmt.Sprintf("a Pod it refuses was refused for another reason (%s)", answer.Reason), err: err}
}

// Makes answers whether the place would make a body of body: it writes the Pod and finds the policy over it,
// as before a body is made, and makes nothing. body's computer needs no address. An error is an API server
// that did not say.
func (p *Provider) Makes(ctx context.Context, body Body) (bool, error) {
	// No workspace has this name, and no host of a node API is under .invalid.
	const name = "engines-probe"
	body.Computer.URL = "https://node.invalid"
	if err := body.check(); err != nil {
		return false, err
	}
	pod, err := p.podOf(name, body)
	if err != nil {
		return false, err
	}
	err = p.findPolicy(ctx, pod)
	var missing *noPolicyError
	switch {
	case err == nil:
		return true, nil
	case errors.As(err, &missing) && answered(missing.err):
		return false, nil
	default:
		return false, err
	}
}

// answered is whether what findPolicy met tells that the policy does not hold: a Pod let through, where err
// is nil, or a refusal for another reason, rather than an API server that failed to judge.
func answered(err error) bool {
	if err == nil {
		return true
	}
	var status apierrors.APIStatus
	if !errors.As(err, &status) {
		return false
	}
	code := status.Status().Code

	return code < http.StatusInternalServerError && code != http.StatusTooManyRequests
}

// heldStatus is the status of a workspace whose body is not made.
func heldStatus(reason string) v1alpha1.Status {
	return v1alpha1.Status{Phase: v1alpha1.PhaseUnknown, Reason: reason}
}
