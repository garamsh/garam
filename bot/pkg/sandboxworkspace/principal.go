package sandboxworkspace

import (
	"context"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// annotationPrincipal is the Sandbox annotation that names whom the workspace acts for, an opaque
// string mvmd's node agent passes to the egress gateway and the gateway to its token broker, which
// compares it with its own record; mvmd binds no broker secret for a Sandbox without it (mvmd's
// workspaceapi.AnnotationPrincipal, mvmd ADR 0174 item 2, garamsh/mvmd#1228).
const annotationPrincipal = "mvmd.garam.sh/principal"

// SetPrincipal writes principal on the workspace's Sandbox, and writes nothing where the Sandbox
// already carries it. An empty principal removes the annotation, so the Sandbox gets no broker secret.
func (p *Provider) SetPrincipal(ctx context.Context, name v1alpha1.Name, principal string) error {
	sandbox, _, err := p.record(ctx, name)
	if err != nil {
		return err
	}
	held, ok := sandbox.GetAnnotations()[annotationPrincipal]
	if held == principal && ok == (principal != "") {
		return nil
	}
	var value any = principal
	if principal == "" {
		value = nil
	}

	return p.mergePatch(ctx, name, map[string]any{
		"metadata": map[string]any{"annotations": map[string]any{annotationPrincipal: value}},
	})
}
