package account

import (
	"context"
	"net/http"

	"github.com/garamsh/garam/garam-desktop/internal/administration"
	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// Rule reads one IAM policy of org with its versions.
func (c *Client) Rule(ctx context.Context, org, rule string) (administration.Rule, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return administration.Rule{}, err
	}
	resp, err := api.GetIamPolicyWithResponse(ctx, org, rule)
	if err != nil {
		return administration.Rule{}, errorx.Wrap(err, "read the permission rule", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return administration.Rule{}, refusal(resp.HTTPResponse, resp.Body)
	}
	p := resp.JSON200.Policy
	out := administration.Rule{
		Policy: administration.Policy{
			ID: p.Id, Name: p.Name, Kind: string(p.Kind), Status: string(p.Status),
			Version: int(p.DefaultVersion), ManagedBy: text(p.ManagedBy),
		},
		Versions: make([]administration.RuleVersion, 0, len(resp.JSON200.Versions)),
	}
	for _, v := range resp.JSON200.Versions {
		body := administration.RuleBody{Kind: string(v.Body.Kind), Text: text(v.Body.Text)}
		if l := v.Body.RoleLink; l != nil {
			body.RoleLink = &administration.RoleLink{
				Principal: l.Principal, Role: string(l.Role), Resource: l.Resource, Scope: string(l.Scope),
			}
		}
		out.Versions = append(out.Versions, administration.RuleVersion{
			Version: int(v.Version), CreatedBy: v.CreatedBy, Body: body, CreatedAt: v.CreatedAt,
		})
	}
	return out, nil
}

// CheckRule checks a permit or guardrail draft and stores nothing
// (ADR-0438). A check that cannot be made refuses nothing: the save
// decides.
func (c *Client) CheckRule(ctx context.Context, org string, draft administration.Draft) (administration.Checked, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return administration.Checked{}, err
	}
	body := platformsdk.IamPolicyCheck{Kind: platformsdk.IamPolicyKind(draft.Kind), Text: draft.Text}
	if draft.Choices != nil {
		body.Choices = sentChoices(*draft.Choices)
	}
	resp, err := api.CheckIamPolicyWithResponse(ctx, org, body)
	switch {
	case err != nil:
		return administration.Checked{Status: administration.StatusFailed}, nil
	case resp.StatusCode() == http.StatusTooManyRequests:
		return administration.Checked{Status: administration.StatusBusy}, nil
	case resp.JSON200 == nil:
		return administration.Checked{Status: administration.StatusFailed}, nil
	}
	out := administration.Checked{
		Status: administration.StatusOK, Problems: problems(resp.JSON200.Problems), Text: resp.JSON200.Text,
	}
	if resp.JSON200.Choices != nil {
		out.Choices = readChoices(*resp.JSON200.Choices)
	}
	return out, nil
}

// TryRule asks what actions come to with a text that is not in use
// (ADR-0441). What the service will not let the person ask about is
// answered as nothing to try, whether or not it is there.
func (c *Client) TryRule(ctx context.Context, org string, trial administration.Trial) (administration.Tried, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return administration.Tried{}, err
	}
	draft := platformsdk.IamPermissionTestDraft{Kind: platformsdk.IamPolicyKind(trial.Kind), Text: trial.Text}
	if trial.Policy != "" {
		draft.Policy = &trial.Policy
	}
	body := platformsdk.IamPermissionTest{
		Draft: &draft, Actions: trial.Actions,
		Subject:  platformsdk.IamPolicyEntity{Type: trial.Subject.Type, Grn: trial.Subject.GRN},
		Resource: platformsdk.IamPolicyEntity{Type: trial.Resource.Type, Grn: trial.Resource.GRN},
	}
	if len(trial.Context) > 0 {
		body.Context = &trial.Context
	}
	resp, err := api.TestPermissionsWithResponse(ctx, org, body)
	if err != nil {
		return administration.Tried{Status: administration.StatusFailed}, nil
	}
	switch {
	case resp.StatusCode() == http.StatusTooManyRequests:
		return administration.Tried{Status: administration.StatusBusy}, nil
	case resp.StatusCode() == http.StatusForbidden || resp.StatusCode() == http.StatusNotFound:
		return administration.Tried{Status: administration.StatusNothing}, nil
	case resp.JSON200 == nil:
		return administration.Tried{Status: administration.StatusFailed}, nil
	}
	out := administration.Tried{Status: administration.StatusOK, Problems: problems(resp.JSON200.Problems)}
	for _, one := range resp.JSON200.Results {
		out.Results = append(out.Results, triedAction(one))
	}
	return out, nil
}

func triedAction(r platformsdk.IamPermissionTestAnswer) administration.TriedAction {
	out := administration.TriedAction{Action: r.Action, Needs: r.Needs}
	if r.Now != nil {
		out.Now = string(*r.Now)
	}
	if r.Applied != nil {
		out.Applied = string(*r.Applied)
	}
	if r.ForOwner != nil {
		out.ForOwner = &administration.Decisions{Now: string(r.ForOwner.Now)}
		if r.ForOwner.Applied != nil {
			out.ForOwner.Applied = string(*r.ForOwner.Applied)
		}
	}
	if r.Policies != nil {
		out.Rules = []administration.TriedRule{}
		for _, one := range *r.Policies {
			rule := administration.TriedRule{ID: one.Id}
			if one.Name != nil {
				rule.Name = *one.Name
			}
			out.Rules = append(out.Rules, rule)
		}
	}
	return out
}

// CreateRule stores a new permit or guardrail as a draft.
func (c *Client) CreateRule(ctx context.Context, org, name, kind, rule string) (string, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return "", err
	}
	resp, err := api.CreateIamPolicyWithResponse(ctx, org, platformsdk.IamPolicyCreate{
		Name: name, Body: platformsdk.IamPolicyBody{Kind: platformsdk.IamPolicyKind(kind), Text: &rule},
	})
	if err != nil {
		return "", errorx.Wrap(err, "create the permission rule", errorx.KindUnavailable)
	}
	if resp.JSON201 == nil {
		return "", refusal(resp.HTTPResponse, resp.Body)
	}
	return resp.JSON201.Id, nil
}

// SaveRuleVersion stores a version of a permit or guardrail.
func (c *Client) SaveRuleVersion(ctx context.Context, org, id, kind, rule string) error {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.CreateIamPolicyVersionWithResponse(ctx, org, id, platformsdk.IamPolicyVersionCreate{
		Body: platformsdk.IamPolicyBody{Kind: platformsdk.IamPolicyKind(kind), Text: &rule},
	})
	if err != nil {
		return errorx.Wrap(err, "save the rule's version", errorx.KindUnavailable)
	}
	if resp.JSON201 == nil {
		return refusal(resp.HTTPResponse, resp.Body)
	}
	return nil
}

// ActivateRule puts a draft in use.
func (c *Client) ActivateRule(ctx context.Context, org, rule string) error {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.ActivateIamPolicyWithResponse(ctx, org, rule)
	if err != nil {
		return errorx.Wrap(err, "apply the permission rule", errorx.KindUnavailable)
	}
	return succeeded(resp.HTTPResponse, resp.Body)
}

// UseRuleVersion makes a stored version the current one.
func (c *Client) UseRuleVersion(ctx context.Context, org, rule string, version int) error {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.RollbackIamPolicyWithResponse(ctx, org, rule, platformsdk.PolicyRollback{Version: int32(version)}) //nolint:gosec // a version number the server answered
	if err != nil {
		return errorx.Wrap(err, "change the rule's version", errorx.KindUnavailable)
	}
	return succeeded(resp.HTTPResponse, resp.Body)
}

// DeleteRule deletes a permission rule.
func (c *Client) DeleteRule(ctx context.Context, org, rule string) error {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.DeleteIamPolicyWithResponse(ctx, org, rule)
	if err != nil {
		return errorx.Wrap(err, "delete the permission rule", errorx.KindUnavailable)
	}
	return succeeded(resp.HTTPResponse, resp.Body)
}

// succeeded is the refusal of an answer that carries no body when it
// succeeds.
func succeeded(resp *http.Response, body []byte) error {
	if resp.StatusCode < http.StatusMultipleChoices {
		return nil
	}
	return refusal(resp, body)
}

// RuleNames reads what a rule of org can be written from. A list the
// person may not read, or that does not answer, is named in Unread; only
// a read of the organization itself refused is an error.
func (c *Client) RuleNames(ctx context.Context, org string) (administration.Names, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return administration.Names{}, err
	}
	found, err := api.GetOrgWithResponse(ctx, org)
	if err != nil {
		return administration.Names{}, errorx.Wrap(err, "read the organization", errorx.KindUnavailable)
	}
	if found.JSON200 == nil {
		return administration.Names{}, refusal(found.HTTPResponse, found.Body)
	}
	out := administration.Names{
		Org:     administration.Named{GRN: found.JSON200.Grn, Name: found.JSON200.Name},
		Members: []administration.Named{}, Teams: []administration.Named{}, Projects: []administration.Named{},
		Bots: []administration.Named{}, Installations: []administration.Named{}, Operators: []administration.Named{},
		Clusters: []administration.Named{}, Catalogue: []administration.CatalogueAction{},
		Unread: []string{},
	}
	unread := func(read bool, lists ...string) {
		if !read {
			out.Unread = append(out.Unread, lists...)
		}
	}
	members, err := c.Members(ctx, org)
	unread(err == nil, "members")
	for _, m := range members {
		out.Members = append(out.Members, named(m.ID, m.Name))
	}
	teams, err := c.Teams(ctx, org)
	unread(err == nil, "teams")
	for _, t := range teams {
		out.Teams = append(out.Teams, named(t.GRN, t.Name))
	}
	projects, read := projectNames(ctx, api, org)
	unread(read, "projects")
	out.Projects = append(out.Projects, projects...)
	bots, read := c.botNames(ctx, api, org)
	unread(read, "bots")
	out.Bots = append(out.Bots, bots...)
	operators, err := api.ListOperatorsWithResponse(ctx, org)
	if read = err == nil && operators.JSON200 != nil; read {
		for _, o := range *operators.JSON200 {
			out.Operators = append(out.Operators, named(o.Grn, o.Name))
		}
	}
	unread(read, "operators")
	installations, clusters, installed, clustered := connectorNames(ctx, api, org)
	unread(installed, "installations")
	unread(clustered, "clusters")
	out.Installations = append(out.Installations, installations...)
	out.Clusters = append(out.Clusters, clusters...)
	registry, err := api.GetRegistryWithResponse(ctx)
	if read = err == nil && registry.JSON200 != nil; read {
		for _, s := range registry.JSON200.Services {
			for _, a := range s.Actions {
				out.Catalogue = append(out.Catalogue, administration.CatalogueAction{
					Name: a.Name, Principals: a.Principals, Resources: a.Resources,
				})
			}
		}
	}
	unread(read, "catalogue")
	return out, nil
}

// named is a thing by its name, or by the last part of its GRN where it
// has none.
func named(grn, name string) administration.Named {
	if name == "" {
		if id, err := identifier(grn); err == nil {
			name = id
		} else {
			name = grn
		}
	}
	return administration.Named{GRN: grn, Name: name}
}

func projectNames(ctx context.Context, api *platformsdk.ClientWithResponses, org string) ([]administration.Named, bool) {
	var out []administration.Named
	params := &platformsdk.ListProjectsParams{}
	for {
		resp, err := api.ListProjectsWithResponse(ctx, org, params)
		if err != nil || resp.JSON200 == nil {
			return out, false
		}
		for _, p := range resp.JSON200.Projects {
			out = append(out, named(p.Grn, p.Name))
		}
		if resp.JSON200.NextPageToken == nil {
			return out, true
		}
		params.PageToken = resp.JSON200.NextPageToken
	}
}

// botNames is the organization's bots from the three places they are
// read: the records, the ones registered from a PC and the ones declared
// on clusters, each once, and whether all three were read.
func (c *Client) botNames(ctx context.Context, api *platformsdk.ClientWithResponses, org string) ([]administration.Named, bool) {
	var out []administration.Named
	listed := map[string]bool{}
	read := true
	add := func(grn, name string) {
		if !listed[grn] {
			listed[grn] = true
			out = append(out, named(grn, name))
		}
	}
	params := &platformsdk.ListBotsParams{}
	for {
		resp, err := api.ListBotsWithResponse(ctx, org, params)
		if err != nil || resp.JSON200 == nil {
			read = false
			break
		}
		for _, b := range resp.JSON200.Bots {
			add(b.Grn, text(b.Name))
		}
		if resp.JSON200.NextPageToken == nil {
			break
		}
		params.PageToken = resp.JSON200.NextPageToken
	}
	registered, err := api.ListRegisteredBotsWithResponse(ctx, org)
	if err == nil && registered.JSON200 != nil {
		for _, b := range registered.JSON200.Bots {
			add(b.Grn, b.Name)
		}
	} else {
		read = false
	}
	declared, err := c.ChatBots(ctx, org)
	read = read && err == nil
	for _, b := range declared {
		add(b.GRN, b.Name)
	}
	return out, read
}

// connectorNames is the installed connectors, by the name of the app
// installed, and their clusters, and whether each list was read.
func connectorNames(ctx context.Context, api *platformsdk.ClientWithResponses, org string) (installations, clusters []administration.Named, installed, clustered bool) {
	found, err := api.ListInstallationsWithResponse(ctx, org)
	if err != nil || found.JSON200 == nil {
		return nil, nil, false, false
	}
	clustered = true
	apps := map[string]string{}
	if resp, err := api.ListAppsWithResponse(ctx, org); err == nil && resp.JSON200 != nil {
		for _, a := range *resp.JSON200 {
			apps[a.Grn] = a.Name
		}
	}
	for _, in := range *found.JSON200 {
		installations = append(installations, named(in.Grn, apps[in.AppGrn]))
		slug, err := identifier(in.Grn)
		if err != nil {
			clustered = false
			continue
		}
		resp, err := api.ListInstancesWithResponse(ctx, org, slug)
		if err != nil || resp.JSON200 == nil {
			clustered = false
			continue
		}
		for _, one := range *resp.JSON200 {
			clusters = append(clusters, named(one.Grn, one.Name))
		}
	}
	return installations, clusters, true, clustered
}

func sentChoices(c administration.Choices) *platformsdk.IamPolicyChoices {
	out := &platformsdk.IamPolicyChoices{
		Actions: append([]string{}, c.Actions...),
		When:    make([]platformsdk.IamPolicyCondition, 0, len(c.When)),
		Who:     sentTargets(c.Who), Where: sentTargets(c.Where),
	}
	for _, w := range c.When {
		out.When = append(out.When, platformsdk.IamPolicyCondition{Key: w.Key, Value: w.Value})
	}
	return out
}

func sentTargets(targets []administration.Target) []platformsdk.IamPolicyTarget {
	entity := func(e *administration.Entity) *platformsdk.IamPolicyEntity {
		if e == nil {
			return nil
		}
		return &platformsdk.IamPolicyEntity{Type: e.Type, Grn: e.GRN}
	}
	out := make([]platformsdk.IamPolicyTarget, 0, len(targets))
	for _, t := range targets {
		one := platformsdk.IamPolicyTarget{Entity: entity(t.Entity), Within: entity(t.Within)}
		if t.Kind != "" {
			one.Kind = &t.Kind
		}
		out = append(out, one)
	}
	return out
}

func readChoices(c platformsdk.IamPolicyChoices) *administration.Choices {
	out := &administration.Choices{
		Actions: append([]string{}, c.Actions...),
		When:    make([]administration.Condition, 0, len(c.When)),
		Who:     readTargets(c.Who), Where: readTargets(c.Where),
	}
	for _, w := range c.When {
		out.When = append(out.When, administration.Condition{Key: w.Key, Value: w.Value})
	}
	return out
}

func readTargets(targets []platformsdk.IamPolicyTarget) []administration.Target {
	entity := func(e *platformsdk.IamPolicyEntity) *administration.Entity {
		if e == nil {
			return nil
		}
		return &administration.Entity{Type: e.Type, GRN: e.Grn}
	}
	out := make([]administration.Target, 0, len(targets))
	for _, t := range targets {
		out = append(out, administration.Target{Entity: entity(t.Entity), Within: entity(t.Within), Kind: text(t.Kind)})
	}
	return out
}

func problems(found []platformsdk.IamPolicyProblem) []administration.Problem {
	out := make([]administration.Problem, 0, len(found))
	for _, p := range found {
		one := administration.Problem{Message: p.Message}
		if p.Line != nil {
			one.Line = int(*p.Line)
		}
		if p.Column != nil {
			one.Column = int(*p.Column)
		}
		out = append(out, one)
	}
	return out
}
