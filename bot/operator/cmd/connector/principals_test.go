package main

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/operator/internal/declaration"
	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess"
	"github.com/garamsh/garam/bot/pkg/sandboxworkspace"
)

// The agent-sandbox provider names whom each Sandbox acts for (garam root ADR-0344).
var _ workspaceaccess.PrincipalHost = (*sandboxworkspace.Provider)(nil)

// brokerDeclaration and clusterRecord are the broker Bot's declaration and this cluster's record at garam.
const (
	brokerDeclaration   = "b-1"
	clusterRecord       = "grn:acme/iam/cluster/c-1"
	drawnGRN            = "grn:acme/iam/bot/drawn-7"
	appliedOrganization = "Acme"
)

// principalSandboxes is the agent-sandbox provider as a place that takes principals.
type principalSandboxes struct{ sandboxStub }

func (principalSandboxes) SetPrincipal(context.Context, workspace.Name, string) error { return nil }

func TestPlacesOf_TheAgentSandboxPlaceNamesWhomItsWorkspacesActFor(t *testing.T) {
	with := workspaceOptions{
		podEgressLLMURL: gatewayURL, podToolProxyURL: toolProxyURL,
		sandboxEgressLLMURL: sandboxGatewayURL, sandboxToolProxyURL: sandboxToolsURL,
	}
	places, err := placesOf(with, workspaceEnv{}, nil, nil, principalSandboxes{})
	require.NoError(t, err)
	assert.Equal(t, principalSandboxes{}, places[sandboxworkspace.Name].Principals)
	assert.Nil(t, places["pod"].Principals, "the Pod place's workspaces leave by no egress gateway")

	// Control: a provider that takes none is given none.
	places, err = placesOf(with, workspaceEnv{}, nil, nil, sandboxStub{})
	require.NoError(t, err)
	assert.Nil(t, places[sandboxworkspace.Name].Principals)
}

// appliedOnly is a declarations domain that applied one Bot, team-a/mira, for the declaration b-1.
type appliedOnly struct{ declaration.Service }

func (appliedOnly) Bot(namespace, name string) (declaration.AppliedBot, bool) {
	if namespace == brokerBotNamespace && name == brokerBot {
		return declaration.AppliedBot{DeclarationID: brokerDeclaration, UID: brokerBotUID}, true
	}
	return declaration.AppliedBot{}, false
}

// appliedWithGRN is a declarations domain that applied team-a/mira for the declaration b-1, under the GRN
// garam drew.
type appliedWithGRN struct{ declaration.Service }

func (appliedWithGRN) Bot(string, string) (declaration.AppliedBot, bool) {
	return declaration.AppliedBot{DeclarationID: brokerDeclaration, UID: brokerBotUID, GRN: drawnGRN}, true
}

func TestBotPrincipals_AreTheGRNGaramDrewWhereItSentOne(t *testing.T) {
	principals := &botPrincipals{record: clusterRecord, declarations: appliedWithGRN{}}
	assert.Equal(t, "grn:acme/iam/bot/drawn-7",
		principals.of(workspaceaccess.Bot{Namespace: brokerBotNamespace, Name: brokerBot}))
}

func TestBotPrincipals_AreTheGRNsOfTheBotsThisRecordApplied(t *testing.T) {
	principals := &botPrincipals{}
	mira := workspaceaccess.Bot{Namespace: brokerBotNamespace, Name: brokerBot}
	assert.Empty(t, principals.of(mira), "no one while garam is off or not yet connected")

	principals.record, principals.declarations = "grn:acme/iam/cluster/c-1", appliedOnly{}
	assert.Equal(t, "grn:acme/iam/bot/b-1", principals.of(mira))
	assert.Empty(t, principals.of(workspaceaccess.Bot{Namespace: brokerBotNamespace, Name: "own"}),
		"a Bot this record did not apply from a declaration it holds acts for no one")
}

func (appliedOnly) Names() declaration.Names {
	return declaration.Names{Organization: appliedOrganization}
}

func TestBotPrincipals_NameTheBotsThisRecordApplied(t *testing.T) {
	principals := &botPrincipals{}
	mira := workspaceaccess.Bot{Namespace: brokerBotNamespace, Name: brokerBot}
	assert.Nil(t, principals.identity(mira), "nothing while garam is off or not yet connected")

	principals.record, principals.declarations = "grn:acme/iam/cluster/c-1", appliedOnly{}
	assert.Equal(t, &access.Identity{Name: brokerBot, Owner: appliedOrganization}, principals.identity(mira))
	assert.Nil(t, principals.identity(workspaceaccess.Bot{Namespace: brokerBotNamespace, Name: "own"}))
}
