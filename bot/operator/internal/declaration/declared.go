package declaration

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	botv1 "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"github.com/garamsh/garam/bot/api/declaration/v1alpha1/manifest"
	"github.com/garamsh/garam/bot/operator/internal/enginechange"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/yaml"
)

// maxMessage bounds a Result's message, as REP-1's DeclarationOutcome does.
const maxMessage = 1024

// defaultClass is the class a garam-server before interface 1's release 0.18.0 writes where none was chosen.
const defaultClass = "standard"

// declared is one declaration the connector holds: the latest generation received for its identifier.
type declared struct {
	id         string
	generation int64
	// grn is the GRN the change named for the declared resource (DECL-19) where it reads as the resource's,
	// else empty, and the resource is then known by the GRN its identifier makes.
	grn string
	ref Ref
	// services are the services a Bot's declaration names.
	services []botv1.ServicePermission
	// traceparent is the declaration's DECL-18 traceparent where it reads as one, else empty.
	traceparent string
	// object is what is applied: the declaration's object, marked as this record's. It is nil where
	// the declaration is invalid, and invalid says why.
	object  *unstructured.Unstructured
	invalid string
	// classes are the workspace classes the declaration named, by the attachment's place on a Bot and at 0 on
	// a Workspace. Nothing reads them but a definition that requires one (ADR 0135).
	classes map[int]string
}

// declare reads an apply change for record. A declaration whose object breaks DECL-7, DECL-8 or DECL-9
// is held as invalid, so its outcome is reported and nothing of it is applied (DECL-12).
func declare(record string, c change) declared {
	d := declared{id: c.ID, generation: c.Generation, traceparent: readableTraceparent(c.Traceparent)}
	var raw []byte
	raw, d.classes = withoutClasses(c.Object)
	// interface 1's own parser admits what the API server admits under strict field validation: a
	// declared kind (DECL-7), secrets by reference alone (DECL-8), and no image, since no field names
	// one (DECL-9, IMG-1). What it answers is all that is applied, so what is checked is what is applied.
	parsed, err := manifest.Parse(raw)
	if err != nil {
		d.invalid = bounded(err.Error())
		return d
	}
	kind := parsed.GetObjectKind().GroupVersionKind().Kind
	if !slices.Contains(Kinds, kind) {
		d.invalid = "a cluster takes no " + kind + ": it declares " + strings.Join(Kinds, " and ") + " alone (DECL-7)"
		return d
	}
	d.ref = Ref{Kind: kind, Namespace: parsed.GetNamespace(), Name: parsed.GetName()}
	if c.GRN != "" {
		if !resourceGRN(record, kind, c.GRN) {
			d.invalid = "the change's grn is not a GRN of a " + kind + " of the record's organization (DECL-19)"
			return d
		}
		d.grn = c.GRN
	}
	if bot, ok := parsed.(*botv1.Bot); ok && bot.Spec.WorksFor != nil {
		d.invalid = "spec.worksFor: a cluster takes no Bot that works for another (WORK-1)"
		return d
	}
	if d.ref.Namespace == "" {
		d.invalid = "the object carries no metadata.namespace (DECL-7)"
		return d
	}
	applied, err := applyObject(record, d, parsed)
	if err != nil {
		d.invalid = bounded(err.Error())
		return d
	}
	d.object = applied
	if bot, ok := parsed.(*botv1.Bot); ok {
		d.services = bot.Spec.Permissions.Services
	}
	return d
}

// withoutClasses is raw, a declaration's object, with no `template.class` of a Bot and no `spec.class` of a
// Workspace, and the classes it named, by place. A garam-server before interface 1's release 0.18.0 writes
// them, and a connector runs beside one through an upgrade and its undoing (ADR 0135). Everything else is
// left as it is, for interface 1's parser to judge.
func withoutClasses(raw []byte) ([]byte, map[int]string) {
	// A document that does not read strictly is left whole, so the parser refuses it.
	document, err := yaml.YAMLToJSONStrict(raw)
	if err != nil {
		return raw, nil
	}
	var object map[string]any
	decoder := json.NewDecoder(bytes.NewReader(document))
	decoder.UseNumber()
	if err := decoder.Decode(&object); err != nil {
		return raw, nil
	}
	classes := map[int]string{}
	drop := func(at int, from map[string]any) {
		if class, ok := from["class"].(string); ok {
			classes[at] = class
			delete(from, "class")
		}
	}
	spec, _ := object["spec"].(map[string]any)
	switch object["kind"] {
	case kindWorkspace:
		drop(0, spec)
	case kindBot:
		workspaces, _ := spec["workspaces"].([]any)
		for i, w := range workspaces {
			attachment, _ := w.(map[string]any)
			template, _ := attachment["template"].(map[string]any)
			drop(i, template)
		}
	}
	if len(classes) == 0 {
		return raw, nil
	}
	encoded, err := json.Marshal(object)
	if err != nil {
		return raw, nil
	}
	return encoded, classes
}

// withClasses is a copy of d's object with the classes the declaration named put back.
func (d declared) withClasses() *unstructured.Unstructured {
	object := d.object.DeepCopy()
	spec, _ := object.Object["spec"].(map[string]any)
	if d.ref.Kind == kindWorkspace {
		spec["class"] = d.classes[0]
		return object
	}
	workspaces, _ := spec["workspaces"].([]any)
	for i, class := range d.classes {
		attachment, _ := workspaces[i].(map[string]any)
		template, _ := attachment["template"].(map[string]any)
		template["class"] = class
	}
	return object
}

// applyObject is the object applied for d: the parsed object's kind, namespace, name, labels,
// annotations and spec, with its defaults, and the ownership marker naming record, d's identifier and
// its generation (DECL-11). Nothing else of the object is applied.
func applyObject(record string, d declared, parsed manifest.Object) (*unstructured.Unstructured, error) {
	content, err := runtime.DefaultUnstructuredConverter.ToUnstructured(parsed)
	if err != nil {
		return nil, fmt.Errorf("the parsed object cannot be read: %w", err)
	}
	spec, ok := content["spec"].(map[string]any)
	if !ok {
		return nil, fmt.Errorf("the parsed object carries no spec")
	}
	applied := &unstructured.Unstructured{Object: map[string]any{"spec": spec}}
	applied.SetAPIVersion(APIVersion)
	applied.SetKind(d.ref.Kind)
	applied.SetNamespace(d.ref.Namespace)
	applied.SetName(d.ref.Name)
	applied.SetLabels(parsed.GetLabels())
	annotations := parsed.GetAnnotations()
	if annotations == nil {
		annotations = map[string]string{}
	}
	// The annotation is the connector's to write: a declaration's own is dropped, so no declaration names
	// the trace the operator continues.
	delete(annotations, AnnotationTraceparent)
	// Nor does one have a bot's engine changed in the middle of a run, which is the cluster's administrator's to
	// ask for.
	delete(annotations, enginechange.AnnotationNow)
	if d.traceparent != "" {
		annotations[AnnotationTraceparent] = d.traceparent
	}
	applied.SetAnnotations(annotations)
	err = Mark(applied, d.ref.Kind, Origin{Cluster: record, ID: d.id, Generation: d.generation})
	if err != nil {
		return nil, fmt.Errorf("the declaration cannot be marked: %w", err)
	}
	return applied, nil
}

func bounded(message string) string {
	if len(message) <= maxMessage {
		return message
	}
	return message[:maxMessage-3] + "..."
}

// readableTraceparent answers traceparent where it is a valid W3C traceparent, and "" otherwise, so a
// malformed value from garam is not applied.
func readableTraceparent(traceparent string) string {
	if traceparent == "" {
		return ""
	}
	sc := trace.SpanContextFromContext(propagation.TraceContext{}.Extract(context.Background(),
		propagation.MapCarrier{traceparentHeader: traceparent}))
	if !sc.IsValid() {
		return ""
	}
	return traceparent
}

// parentOf answers ctx with the span context of traceparent as its remote parent, and ctx as it is where
// traceparent is empty.
func parentOf(ctx context.Context, traceparent string) context.Context {
	if traceparent == "" {
		return ctx
	}
	return propagation.TraceContext{}.Extract(ctx, propagation.MapCarrier{traceparentHeader: traceparent})
}

// resourceGRN reports whether grn is grn:<org>/iam/<kind, lower case>/<identifier> with org the record's
// organization and an identifier of visible ASCII with no / (DECL-19).
func resourceGRN(record, kind, grn string) bool {
	org, ok := organization(record)
	if !ok {
		return false
	}
	identifier, ok := strings.CutPrefix(grn, "grn:"+org+"/iam/"+strings.ToLower(kind)+"/")
	return ok && identifier != "" && !strings.ContainsFunc(identifier, func(r rune) bool { return r <= ' ' || r > '~' || r == '/' })
}
