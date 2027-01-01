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

// noPolicyStatus is the status of a workspace whose body waits for the policy.
func noPolicyStatus(reason string) v1alpha1.Status {
	return v1alpha1.Status{Phase: v1alpha1.PhaseUnknown, Reason: reason}
}
