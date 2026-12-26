package declaration

import (
	"context"
	"fmt"
	"slices"
	"strings"

	botv1 "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"github.com/garamsh/garam/bot/api/declaration/v1alpha1/manifest"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
)

// maxMessage bounds a Result's message, as REP-1's DeclarationOutcome does.
const maxMessage = 1024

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
}

// declare reads an apply change for record. A declaration whose object breaks DECL-7, DECL-8 or DECL-9
// is held as invalid, so its outcome is reported and nothing of it is applied (DECL-12).
func declare(record string, c change) declared {
	d := declared{id: c.ID, generation: c.Generation, traceparent: readableTraceparent(c.Traceparent)}
	raw := c.Object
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
