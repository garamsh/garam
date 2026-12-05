package account

import (
	"context"
	"net/http"
	"time"

	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// connectorApp is the platform's app whose instances host bots
// (ADR-0192 decision 3).
const connectorApp = "garam-bot-connector"

// placeKind is what the app says an instance it creates runs on.
const placeKind = "pc"

// The actions hosting takes (ADR-0192): installing the app, granting
// its installation bot hosting and creating an instance of it.
const (
	actionInstall  = "iam:installation.create"
	actionGrant    = "iam:installation.update"
	actionRegister = "iam:instance.register"
)

var (
	// ErrNoOrg is a person who belongs to no organization.
	ErrNoOrg = errorx.New(errorx.KindFailedPrecondition, "you belong to no organization")
	// ErrNotAllowed is a person who may host bots in none of theirs.
	ErrNotAllowed = errorx.New(errorx.KindPermissionDenied,
		"you may not host bots in any of your organizations; ask an owner")
)

// NewPlace is an instance just created, with the one-time token its
// connector registers with.
type NewPlace struct {
	Place Place
	// Token is answered once. It is held in memory only and never
	// reaches the page.
	Token     string `json:"-"`
	ExpiresAt time.Time
}

// HostOrgs lists the organizations the person may host bots in. It is
// ErrNoOrg where they belong to none and ErrNotAllowed where they may
// in none of them.
func (c *Client) HostOrgs(ctx context.Context) ([]Org, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	orgs, err := listOrgs(ctx, api)
	if err != nil {
		return nil, err
	}
	if len(orgs) == 0 {
		return nil, ErrNoOrg
	}
	var allowed []Org
	for _, org := range orgs {
		ok, err := mayHost(ctx, api, org.ID)
		if err != nil {
			return nil, err
		}
		if ok {
			allowed = append(allowed, org)
		}
	}
	if len(allowed) == 0 {
		return nil, ErrNotAllowed
	}
	return allowed, nil
}

// mayHost asks whether the person may take every step CreatePlace
// would take in org.
func mayHost(ctx context.Context, api *platformsdk.ClientWithResponses, org string) (bool, error) {
	installation, err := connectorInstallation(ctx, api, org)
	if err != nil {
		return false, err
	}
	on := &platformsdk.PermissionResource{Type: platformsdk.PermissionResourceTypeInstallation, Id: connectorApp}
	var checks []platformsdk.PermissionCheck
	switch {
	case installation == nil:
		// Installing is the owner's, who may take every later step.
		checks = []platformsdk.PermissionCheck{{Action: actionInstall}}
	case !installation.BotHosting:
		checks = []platformsdk.PermissionCheck{{Action: actionGrant, Resource: on}, {Action: actionRegister, Resource: on}}
	default:
		checks = []platformsdk.PermissionCheck{{Action: actionRegister, Resource: on}}
	}
	resp, err := api.CheckPermissionsWithResponse(ctx, org, platformsdk.PermissionCheckRequest{Checks: checks})
	if err != nil {
		return false, errorx.Wrap(err, "check permissions", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return false, refusal(resp.HTTPResponse, resp.Body)
	}
	if len(resp.JSON200.Results) != len(checks) {
		return false, errorx.New(errorx.KindUnavailable, "the API did not answer every permission check")
	}
	for _, r := range resp.JSON200.Results {
		if r.Decision != platformsdk.DecisionAllow {
			return false, nil
		}
	}
	return true, nil
}

// connectorInstallation is org's installation of the connector app,
// nil where it holds none.
func connectorInstallation(ctx context.Context, api *platformsdk.ClientWithResponses, org string) (*platformsdk.Installation, error) {
	resp, err := api.GetInstallationWithResponse(ctx, org, connectorApp)
	if err != nil {
		return nil, errorx.Wrap(err, "read the installation", errorx.KindUnavailable)
	}
	if resp.StatusCode() == http.StatusNotFound {
		return nil, nil
	}
	if resp.JSON200 == nil {
		return nil, refusal(resp.HTTPResponse, resp.Body)
	}
	return resp.JSON200, nil
}

// CreatePlace creates an instance of the connector app in org, named
// name, installing the app and granting it bot hosting first where org
// has not.
func (c *Client) CreatePlace(ctx context.Context, org, name string) (NewPlace, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return NewPlace{}, err
	}
	if err := ensureHosting(ctx, api, org); err != nil {
		return NewPlace{}, err
	}
	kind := placeKind
	resp, err := api.CreateInstanceWithResponse(ctx, org, connectorApp,
		platformsdk.InstanceCreation{Name: &name, Kind: &kind})
	if err != nil {
		return NewPlace{}, errorx.Wrap(err, "create the instance", errorx.KindUnavailable)
	}
	if resp.JSON201 == nil {
		return NewPlace{}, refusal(resp.HTTPResponse, resp.Body)
	}
	created := resp.JSON201
	id, err := identifier(created.Instance.Grn)
	if err != nil {
		return NewPlace{}, err
	}
	return NewPlace{
		Place: Place{
			GRN: created.Instance.Grn, Name: created.Instance.Name,
			Org: org, Installation: connectorApp, Instance: id,
		},
		Token:     created.Registration.RegistrationToken,
		ExpiresAt: created.Registration.ExpiresAt,
	}, nil
}

// ensureHosting leaves org with the connector app installed and
// hosting bots.
func ensureHosting(ctx context.Context, api *platformsdk.ClientWithResponses, org string) error {
	installation, err := connectorInstallation(ctx, api, org)
	if err != nil {
		return err
	}
	if installation == nil {
		resp, err := api.CreateInstallationWithResponse(ctx, org, platformsdk.InstallationCreation{App: connectorApp})
		if err != nil {
			return errorx.Wrap(err, "install the connector app", errorx.KindUnavailable)
		}
		// 409 is another client having installed it meanwhile.
		if resp.JSON201 == nil && resp.StatusCode() != http.StatusConflict {
			return refusal(resp.HTTPResponse, resp.Body)
		}
		installation = resp.JSON201
	}
	if installation != nil && installation.BotHosting {
		return nil
	}
	resp, err := api.GrantInstallationBotHostingWithResponse(ctx, org, connectorApp)
	if err != nil {
		return errorx.Wrap(err, "grant bot hosting", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return refusal(resp.HTTPResponse, resp.Body)
	}
	return nil
}
