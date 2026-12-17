package main

import "github.com/garamsh/garam/bot/operator/internal/workspaceaccess"

// stubModelIssuer is nil in a released connector, whose places have no model issuer (bot ADR 0096).
// The end-to-end suite's build sets it (issuer_e2e.go).
var stubModelIssuer func() workspaceaccess.ModelIssuer
