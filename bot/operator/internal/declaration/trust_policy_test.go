package declaration_test

import (
	"encoding/json"
	"testing"

	connection "github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1"
	"github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1/reference"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// organizations is the trusted signers the organization keeps, and clusters the ones its administrator
// wrote on the cluster.
var (
	organizations = connection.TrustPolicySpec{RequireSignature: true,
		Cosign: connection.CosignTrust{Identities: []connection.CosignIdentity{{
			Issuer: "https://token.actions.githubusercontent.com", SubjectRegExp: "^https://github.com/example/"}}}}
	clusters = connection.TrustPolicySpec{Notation: connection.NotationTrust{
		Certificates: []string{"-----BEGIN CERTIFICATE-----\nadministrator\n-----END CERTIFICATE-----\n"},
		Identities:   []string{"*"}}}
)

// trustPolicyOf is a report's connector.trustPolicyAccess and connector.trustPolicy, the second nil where
// it carries none.
func trustPolicyOf(t *testing.T, r map[string]any) (string, *connection.TrustPolicySpec) {
	t.Helper()
	connector, _ := r["connector"].(map[string]any)
	access, _ := connector["trustPolicyAccess"].(string)
	if connector["trustPolicy"] == nil {
		return access, nil
	}
	encoded, err := json.Marshal(connector["trustPolicy"])
	require.NoError(t, err)
	var spec connection.TrustPolicySpec
	require.NoError(t, json.Unmarshal(encoded, &spec))
	return access, &spec
}

// keepTrustPolicy has the organization keep spec as its trusted signers, through the reference
// server's fixture, and none where spec is nil (DECL-17).
func (h *harness) keepTrustPolicy(spec *connection.TrustPolicySpec) {
	h.t.Helper()
	encoded, err := json.Marshal(spec)
	require.NoError(h.t, err)
	h.fix("trust-policy", reference.FixtureRequest{Cluster: reference.GRN(h.record), TrustPolicy: encoded})
}

func TestRun_WritesTheOrganizationsTrustPolicyOnlyWhereItsAccessIsWrite(t *testing.T) {
	h := newHarness(t)
	h.declare(spaceA, space(watched, "a", 1))
	h.objects.trustPolicy = &clusters
	h.keepTrustPolicy(&organizations)
	cfg, _ := pacedReports(h.config())
	cfg.TrustPolicyAccess = connection.TrustPolicyAccessWrite

	h.run(cfg)

	h.lastReport(func(r map[string]any) bool {
		access, spec := trustPolicyOf(t, r)
		return access == "write" && spec != nil && assert.ObjectsAreEqual(organizations, *spec)
	})
	assert.Equal(t, []connection.TrustPolicySpec{organizations}, h.objects.writtenTrustPolicies(),
		"DECL-17: the organization's policy is written once, and the report names the cluster's as read")

	h.keepTrustPolicy(nil)
	h.declare(spaceA, space(watched, "a", 2))
	h.lastReport(func(r map[string]any) bool { return carries("a")(r) })
	assert.Len(t, h.objects.writtenTrustPolicies(), 1,
		"DECL-17: an answer without the member changes nothing on the cluster")
}

func TestRun_WritesNoTrustPolicyWithoutWriteAccess(t *testing.T) {
	for name, test := range map[string]struct {
		access     string
		reportOnly bool
		reported   *connection.TrustPolicySpec
	}{
		"read":                  {access: connection.TrustPolicyAccessRead, reported: &clusters},
		"none":                  {access: connection.TrustPolicyAccessNone},
		"no access configured":  {},
		"write, reporting only": {access: connection.TrustPolicyAccessWrite, reportOnly: true, reported: &clusters},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			h.declare(spaceA, space(watched, "a", 1))
			h.objects.trustPolicy = &clusters
			h.keepTrustPolicy(&organizations)
			cfg, _ := pacedReports(h.config())
			cfg.TrustPolicyAccess, cfg.ReportOnly = test.access, test.reportOnly
			want := test.access
			if want == "" {
				want = "none"
			}

			h.run(cfg)

			report := h.lastReport(func(r map[string]any) bool {
				access, spec := trustPolicyOf(t, r)
				return access == want && (spec == nil) == (test.reported == nil)
			})
			_, spec := trustPolicyOf(t, report)
			if test.reported != nil {
				assert.Equal(t, *test.reported, *spec, "REP-13: the cluster's policy, as read")
			}
			assert.Empty(t, h.objects.writtenTrustPolicies(), "DECL-17: no write without write access")
		})
	}
}
