package v1alpha1

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"regexp"

	goyaml "go.yaml.in/yaml/v2"
	"k8s.io/apimachinery/pkg/api/resource"
	apivalidation "k8s.io/apimachinery/pkg/api/validation"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/validation/field"
	sigsjson "sigs.k8s.io/json"
	"sigs.k8s.io/yaml"

	declaration "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
)

// This file is the old form of a PC's objects: a Bot's template names a WorkspaceClass, which holds
// the provider and the sizes of its workspace. The daemon reads it, keeps it and answers with it,
// so that the release before can take over again with every Bot (garam ADR-0442, ADR-0395).

// KindWorkspaceClass is the kind of the old form's workspace class.
const KindWorkspaceClass = "WorkspaceClass"

// WorkspaceClass names the provider that makes a workspace and what the workspace asks for.
type WorkspaceClass struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec WorkspaceClassSpec `json:"spec"`
}

// WorkspaceClassSpec is the declared state of a WorkspaceClass.
type WorkspaceClassSpec struct {
	Provider  string             `json:"provider"`
	Resources WorkspaceResources `json:"resources"`
	Idle      *Idle              `json:"idle,omitempty"`
}

// WorkspaceResources are the resources one workspace gets, each more than zero.
type WorkspaceResources struct {
	CPU    resource.Quantity `json:"cpu"`
	Memory resource.Quantity `json:"memory"`
	Disk   resource.Quantity `json:"disk"`
}

// Idle is when an idle workspace sleeps.
type Idle struct {
	SleepAfter metav1.Duration `json:"sleepAfter"`
}

// DeepCopyObject implements runtime.Object.
func (c *WorkspaceClass) DeepCopyObject() runtime.Object {
	out := *c
	c.DeepCopyInto(&out.ObjectMeta)
	out.Spec.Resources = WorkspaceResources{
		CPU: c.Spec.Resources.CPU.DeepCopy(), Memory: c.Spec.Resources.Memory.DeepCopy(), Disk: c.Spec.Resources.Disk.DeepCopy(),
	}
	if c.Spec.Idle != nil {
		idle := *c.Spec.Idle
		out.Spec.Idle = &idle
	}

	return &out
}

var providerName = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)

// ParseWorkspaceClass reads data, one YAML or JSON document holding one WorkspaceClass, and admits
// what the release before admits.
func ParseWorkspaceClass(data []byte) (*WorkspaceClass, error) {
	if !oneDocument(data) {
		return nil, errors.New("the file is not one YAML or JSON document")
	}
	document, err := yaml.YAMLToJSONStrict(data)
	if err != nil {
		return nil, err
	}
	class := &WorkspaceClass{}
	strict, err := sigsjson.UnmarshalStrict(document, class)
	if err != nil {
		return nil, err
	}
	if len(strict) > 0 {
		return nil, errors.Join(strict...)
	}
	if class.APIVersion != declaration.GroupVersion.String() || class.Kind != KindWorkspaceClass {
		return nil, fmt.Errorf("%s %s is not a WorkspaceClass of %s", class.APIVersion, class.Kind, declaration.GroupVersion)
	}
	problems := apivalidation.ValidateObjectMetaAccessor(class, class.Namespace != "",
		apivalidation.NameIsDNSSubdomain, field.NewPath("metadata"))
	spec := field.NewPath("spec")
	if class.ResourceVersion != "" {
		problems = append(problems, field.Forbidden(field.NewPath("metadata", "resourceVersion"), "may not be set on a create"))
	}
	if len(class.Spec.Provider) > 63 || !providerName.MatchString(class.Spec.Provider) {
		problems = append(problems, field.Invalid(spec.Child("provider"), class.Spec.Provider, "a DNS label of at most 63 characters"))
	}
	for name, quantity := range map[string]resource.Quantity{
		"cpu": class.Spec.Resources.CPU, "memory": class.Spec.Resources.Memory, "disk": class.Spec.Resources.Disk,
	} {
		if quantity.Sign() <= 0 {
			problems = append(problems, field.Invalid(spec.Child("resources", name), quantity.String(), "more than zero"))
		}
	}
	if class.Spec.Idle != nil && class.Spec.Idle.SleepAfter.Duration <= 0 {
		problems = append(problems, field.Invalid(spec.Child("idle", "sleepAfter"), class.Spec.Idle.SleepAfter.Duration.String(), "a positive duration"))
	}
	if len(problems) > 0 {
		return nil, problems.ToAggregate()
	}

	return class, nil
}

// oneDocument reports whether data holds one YAML or JSON document that is not empty.
func oneDocument(data []byte) bool {
	decoder := goyaml.NewDecoder(bytes.NewReader(data))
	count := 0
	for {
		var document any
		if err := decoder.Decode(&document); err != nil {
			return errors.Is(err, io.EOF) && count == 1
		}
		if document != nil {
			count++
		}
	}
}
