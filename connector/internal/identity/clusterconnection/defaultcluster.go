package clusterconnection

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/garamsh/garam/connector/internal/defaultcluster"
	"github.com/garamsh/garam/connector/internal/identity"
	"github.com/garamsh/garam/lib/errorx"
)

const (
	// defaultInstancesPath is the machine API's list of default
	// instances, which sits beside the cluster-connection API.
	defaultInstancesPath = "/default-cluster/instances"
	// maxInstances bounds the instances one list page answers.
	maxInstances = 16 << 20
)

var _ defaultcluster.Operator = (*Client)(nil)

// Instances reads one page of the default instances as the operator the
// deployment registered.
func (c *Client) Instances(ctx context.Context, bearer, after string,
	limit int) (defaultcluster.InstancePage, error) {
	query := url.Values{"limit": {strconv.Itoa(limit)}}
	if after != "" {
		query.Set("after", after)
	}
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet,
		c.cfg.BaseURL+defaultInstancesPath+"?"+query.Encode(), nil)
	if err != nil {
		return defaultcluster.InstancePage{}, errorx.Wrap(err,
			"build a request", errorx.KindInternal)
	}
	request.Header.Set("Authorization", "Bearer "+bearer)
	response, body, err := c.read(c.http, request, maxInstances)
	if err != nil {
		return defaultcluster.InstancePage{}, err
	}
	if err := statusError(response); err != nil {
		return defaultcluster.InstancePage{}, err
	}
	var answered struct {
		Instances []struct {
			GRN     string `json:"grn"`
			OrgGRN  string `json:"orgGrn"`
			UserGRN string `json:"userGrn"`
		} `json:"instances"`
		Next string `json:"next"`
	}
	if json.Unmarshal(body, &answered) != nil {
		return defaultcluster.InstancePage{}, errorx.Wrap(identity.ErrUnanswered,
			"the instances answer does not parse")
	}
	page := defaultcluster.InstancePage{Next: answered.Next}
	for _, instance := range answered.Instances {
		// An instance belongs to an organization or to a person, one of
		// the two.
		owner := instance.OrgGRN
		if owner == "" {
			owner = instance.UserGRN
		} else if instance.UserGRN != "" {
			owner = ""
		}
		if instance.GRN == "" || owner == "" {
			return defaultcluster.InstancePage{}, errorx.Wrap(
				identity.ErrUnanswered, "the instances answer names no GRN")
		}
		page.Instances = append(page.Instances, defaultcluster.Instance{
			GRN: instance.GRN, Org: owner})
	}
	return page, nil
}

// RegistrationToken obtains a new one-time registration token for the
// instance as the operator the deployment registered.
func (c *Client) RegistrationToken(ctx context.Context, bearer string,
	instance defaultcluster.Instance) (identity.RegistrationToken, error) {
	response, body, err := c.postJSON(ctx, defaultInstancesPath+"/"+
		url.PathEscape(instance.GRN)+"/registration-token", bearer,
		struct{}{})
	if err != nil {
		return "", err
	}
	if err := statusError(response); err != nil {
		return "", err
	}
	var answered struct {
		RegistrationToken string    `json:"registrationToken"`
		ExpiresAt         time.Time `json:"expiresAt"`
	}
	if json.Unmarshal(body, &answered) != nil ||
		answered.RegistrationToken == "" {
		return "", errorx.Wrap(identity.ErrUnanswered,
			"the registration token answer does not parse")
	}
	return identity.RegistrationToken(answered.RegistrationToken), nil
}
