//go:build e2e

package main

import (
	"context"

	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess"
)

// stubModelIssuer is the Pod place's model issuer in the end-to-end suite's connector image, where no
// model route is bound: it stands in for the egress gateway's placeholder of one (bot ADR 0096). It
// exists in the build tag e2e alone, which no release build sets (ADR 0099, ADR 0100), so a released
// connector cannot carry it.
func init() { stubModelIssuer = func() workspaceaccess.ModelIssuer { return stubIssuer{} } }

// stubIssuer answers one route the Pod place takes for every Bot, binding nothing in its workspace, and
// one fixed placeholder for it, which the stand-in listener the suite runs takes at the route's path.
type stubIssuer struct{}

func (stubIssuer) ModelRoutes(context.Context, []string) ([]workspace.SecretBinding, string, error) {
	return nil, "e2e", nil
}

func (stubIssuer) ModelKey(context.Context, workspaceaccess.Bot, string, string) (access.Token, error) {
	return access.Token{Token: "e2e-stub-model-token", ExpiresIn: 3600}, nil
}
