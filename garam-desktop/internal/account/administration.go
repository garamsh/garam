package account

import (
	"context"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/administration"
	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// Policy is one IAM policy of an organization, as the list names it.
type Policy = administration.Policy

// BotRecord is a bot's record in an organization, with the two reports its
// state is derived from.
type BotRecord struct {
	// ID is the last segment of its GRN.
	ID   string
	Name string
	// Provisioning is pending, provisioned, ready or failed.
	Provisioning string
	// Runtime is connected, disconnected or unknown.
	Runtime string
	// Since is when the runtime state was last reported.
	Since time.Time
}

// Operator is a cluster registered in an organization.
type Operator struct {
	// ID is the last segment of its GRN.
	ID          string
	Name        string
	Description string
	// Manager is the one that manages it, empty for none.
	Manager string
	// Controlled reports whether it has a control endpoint.
	Controlled bool
	CreatedAt  time.Time
}

// Check is one action asked of the permission check, on the
// organization itself or on one of its resources.
type Check struct {
	Action string
	// ResourceType and Resource name the resource, both empty for the
	// organization.
	ResourceType string
	Resource     string
}

// Decision is what enforcement would answer one check: allow, deny
// or unknown.
type Decision struct {
	Check
	Decision string
}

// Policies lists org's IAM policies. The route needs the policy-read
// permission; a refusal is the error.
func (c *Client) Policies(ctx context.Context, org string) ([]Policy, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	resp, err := api.ListIamPoliciesWithResponse(ctx, org)
	if err != nil {
		return nil, errorx.Wrap(err, "list permission rules", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return nil, refusal(resp.HTTPResponse, resp.Body)
	}
	policies := make([]Policy, 0, len(*resp.JSON200))
	for _, p := range *resp.JSON200 {
		policies = append(policies, policyOf(p))
	}
	return policies, nil
}

// policyOf is what a rule of the organization says, as a list and the
// read of one rule both answer it. A field one of them leaves out is
// left empty.
func policyOf(p platformsdk.IamPolicy) Policy {
	policy := Policy{
		ID: p.Id, Name: p.Name, Kind: string(p.Kind), Status: string(p.Status), Version: int(p.DefaultVersion),
	}
	if p.ManagedBy != nil {
		policy.ManagedBy = *p.ManagedBy
	}
	if p.Choices != nil {
		policy.Choices = readChoices(*p.Choices)
	}
	if p.Body != nil {
		policy.Text = text(p.Body.Text)
		if l := p.Body.RoleLink; l != nil {
			policy.Link = &administration.RoleLink{
				Principal: l.Principal, Role: string(l.Role), Resource: l.Resource, Scope: string(l.Scope),
			}
		}
	}
	if d := p.DocumentRule; d != nil {
		policy.DocumentRule = &administration.DocumentRule{
			Kind: d.Kind, Principals: d.Principals, Actions: d.Actions,
		}
	}
	policy.Resource, policy.UpdatedAt, policy.UpdatedBy = text(p.Resource), p.UpdatedAt, text(p.UpdatedBy)
	return policy
}

// CheckPermissions asks whether the signed-in person may take each of
// checks in org, and answers the decisions in the order asked.
func (c *Client) CheckPermissions(ctx context.Context, org string, checks []Check) ([]Decision, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	body := platformsdk.PermissionCheckRequest{Checks: make([]platformsdk.PermissionCheck, 0, len(checks))}
	for _, ch := range checks {
		one := platformsdk.PermissionCheck{Action: ch.Action}
		if ch.ResourceType != "" {
			one.Resource = &platformsdk.PermissionResource{
				Type: platformsdk.PermissionResourceType(ch.ResourceType), Id: ch.Resource,
			}
		}
		body.Checks = append(body.Checks, one)
	}
	resp, err := api.CheckPermissionsWithResponse(ctx, org, body)
	if err != nil {
		return nil, errorx.Wrap(err, "check permissions", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return nil, refusal(resp.HTTPResponse, resp.Body)
	}
	if len(resp.JSON200.Results) != len(checks) {
		return nil, errorx.New(errorx.KindUnavailable, "the permission check answered a different number of decisions than asked")
	}
	decisions := make([]Decision, 0, len(checks))
	for i, r := range resp.JSON200.Results {
		decisions = append(decisions, Decision{Check: checks[i], Decision: string(r.Decision)})
	}
	return decisions, nil
}

// BotRecords lists every bot record of org.
func (c *Client) BotRecords(ctx context.Context, org string) ([]BotRecord, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	var records []BotRecord
	params := &platformsdk.ListBotsParams{}
	for {
		resp, err := api.ListBotsWithResponse(ctx, org, params)
		if err != nil {
			return nil, errorx.Wrap(err, "list bots", errorx.KindUnavailable)
		}
		if resp.JSON200 == nil {
			return nil, refusal(resp.HTTPResponse, resp.Body)
		}
		for _, a := range resp.JSON200.Bots {
			name := ""
			if a.Name != nil {
				name = *a.Name
			}
			id, err := identifier(a.Grn)
			if err != nil {
				return nil, err
			}
			records = append(records, BotRecord{
				ID: id, Name: name, Provisioning: string(a.ProvisioningState),
				Runtime: string(a.RuntimeState), Since: a.RuntimeSince,
			})
		}
		if resp.JSON200.NextPageToken == nil {
			return records, nil
		}
		params.PageToken = resp.JSON200.NextPageToken
	}
}

// Operators lists the clusters registered in org.
func (c *Client) Operators(ctx context.Context, org string) ([]Operator, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	resp, err := api.ListOperatorsWithResponse(ctx, org)
	if err != nil {
		return nil, errorx.Wrap(err, "list clusters", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return nil, refusal(resp.HTTPResponse, resp.Body)
	}
	operators := make([]Operator, 0, len(*resp.JSON200))
	for _, o := range *resp.JSON200 {
		manager := ""
		if o.Manager != nil {
			manager = *o.Manager
		}
		id, err := identifier(o.Grn)
		if err != nil {
			return nil, err
		}
		operators = append(operators, Operator{
			ID: id, Name: o.Name, Description: o.Description, Manager: manager,
			Controlled: o.ControlEndpoint != nil && *o.ControlEndpoint != "", CreatedAt: o.CreatedAt,
		})
	}
	return operators, nil
}
