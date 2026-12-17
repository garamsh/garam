// Package kubeapi is the default cluster's Kubernetes API client: the
// few calls the applier makes, over HTTPS with the pod's service
// account.
package kubeapi

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	declared "github.com/garamsh/garam/bot/api/declaration/v1alpha1"

	"github.com/garamsh/garam/connector/internal/declaration"
	"github.com/garamsh/garam/connector/internal/defaultcluster"
	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/grn"
)

const (
	// fieldManager owns the fields the connector writes.
	fieldManager = "garam-default-connector"
	// claimName is the Lease that claims a namespace for one release of
	// the connector chart, whose manager hosts the namespace's bots only
	// while its holder names that release (garam-bot operator CLAIM-1,
	// CLAIM-2; ADR-0313).
	claimName = "garam-connector-claim"
	// organizationAnnotation names the organization a namespace is
	// made for.
	organizationAnnotation = "garam.sh/organization"
	// maxBody bounds an answer the client reads.
	maxBody = 8 << 20

	serviceAccountDir = "/var/run/secrets/kubernetes.io/serviceaccount"
)

// resources are the plural names of the declared kinds.
var resources = []struct{ kind, plural string }{
	{"Bot", "bots"}, {"Workspace", "workspaces"},
	{"WorkspaceClass", "workspaceclasses"}, {"BotPool", "botpools"},
}

// Client is a defaultcluster.Cluster over the Kubernetes API.
type Client struct {
	base  string
	token func() (string, error)
	http  *http.Client
}

var _ defaultcluster.Cluster = (*Client)(nil)

// New answers a client of the API at base (https, no trailing slash)
// that trusts rootPEM, reading its bearer token with token at each call
// since a service account's rotates.
func New(base string, rootPEM []byte, token func() (string, error)) (*Client, error) {
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(rootPEM) {
		return nil, errorx.New(errorx.KindInvalidArgument,
			"the API server's root holds no certificate")
	}
	transport := &http.Transport{TLSClientConfig: &tls.Config{
		MinVersion: tls.VersionTLS13, RootCAs: pool}}
	return &Client{base: base, token: token,
		http: &http.Client{Transport: transport, Timeout: 30 * time.Second}}, nil
}

// InCluster answers a client for the pod it runs in, with the service
// account's token and root.
func InCluster(getenv func(string) string) (*Client, error) {
	host, port := getenv("KUBERNETES_SERVICE_HOST"), getenv("KUBERNETES_SERVICE_PORT")
	if host == "" || port == "" {
		return nil, errorx.New(errorx.KindFailedPrecondition,
			"the connector is not running in a cluster")
	}
	root, err := os.ReadFile(serviceAccountDir + "/ca.crt")
	if err != nil {
		return nil, errorx.Wrap(err, "read the cluster's root", errorx.KindFailedPrecondition)
	}
	return New("https://"+hostPort(host, port), root, func() (string, error) {
		token, err := os.ReadFile(serviceAccountDir + "/token")
		return strings.TrimSpace(string(token)), errorx.Wrap(err,
			"read the service account's token", errorx.KindFailedPrecondition)
	})
}

func hostPort(host, port string) string {
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	return host + ":" + port
}

// status is the Status object the API answers a refusal with.
type status struct {
	Reason  string `json:"reason"`
	Message string `json:"message"`
}

// do sends one request and answers its status code and body.
func (c *Client) do(ctx context.Context, method, path, contentType string,
	body []byte) (int, []byte, error) {
	token, err := c.token()
	if err != nil {
		return 0, nil, err
	}
	request, err := http.NewRequestWithContext(ctx, method, c.base+path,
		bytes.NewReader(body))
	if err != nil {
		return 0, nil, errorx.Wrap(err, "build a request", errorx.KindInternal)
	}
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Accept", "application/json")
	if body != nil {
		request.Header.Set("Content-Type", contentType)
	}
	response, err := c.http.Do(request)
	if err != nil {
		return 0, nil, errorx.Wrap(err, "call the API server", errorx.KindUnavailable)
	}
	defer response.Body.Close()
	answer, err := io.ReadAll(io.LimitReader(response.Body, maxBody))
	if err != nil {
		return 0, nil, errorx.Wrap(err, "read the API server's answer", errorx.KindUnavailable)
	}
	return response.StatusCode, answer, nil
}

// fail makes the error of an answer that is not a success.
func fail(what string, code int, body []byte) error {
	var refused status
	_ = json.Unmarshal(body, &refused)
	return errorx.New(errorx.KindUnavailable, what+": the API server answered "+
		http.StatusText(code)+": "+refused.Message)
}

func namespacePath(namespace string) string {
	return "/api/v1/namespaces/" + url.PathEscape(namespace)
}

// EnsureNamespace implements defaultcluster.Cluster.
func (c *Client) EnsureNamespace(ctx context.Context, namespace, org string) error {
	for range 2 {
		code, body, err := c.do(ctx, http.MethodGet, namespacePath(namespace), "", nil)
		if err != nil {
			return err
		}
		switch code {
		case http.StatusOK:
			var held struct {
				Metadata struct {
					Annotations map[string]string `json:"annotations"`
				} `json:"metadata"`
			}
			if err := json.Unmarshal(body, &held); err != nil {
				return errorx.Wrap(err, "read a namespace", errorx.KindUnavailable)
			}
			if !sameOrganization(held.Metadata.Annotations[organizationAnnotation], org) {
				return errorx.Wrap(defaultcluster.ErrNamespaceHeld,
					"the namespace "+namespace+" is not "+org+"'s")
			}
			return nil
		case http.StatusNotFound:
		default:
			return fail("get the namespace", code, body)
		}
		create, _ := json.Marshal(map[string]any{"apiVersion": "v1", "kind": "Namespace",
			"metadata": map[string]any{"name": namespace,
				"annotations": map[string]string{organizationAnnotation: org}}})
		code, body, err = c.do(ctx, http.MethodPost, "/api/v1/namespaces",
			"application/json", create)
		if err != nil {
			return err
		}
		if code == http.StatusCreated || code == http.StatusOK {
			return nil
		}
		if code != http.StatusConflict {
			return fail("create the namespace", code, body)
		}
	}
	return errorx.New(errorx.KindAborted, "the namespace "+namespace+" kept changing")
}

func claimsPath(namespace string) string {
	return "/apis/coordination.k8s.io/v1/namespaces/" + url.PathEscape(namespace) + "/leases"
}

// EnsureClaim implements defaultcluster.Cluster. A claim is created
// and never changed: one naming another release is left as it is, so
// two releases never take turns over a namespace.
func (c *Client) EnsureClaim(ctx context.Context, namespace, holder string) error {
	for range 2 {
		code, body, err := c.do(ctx, http.MethodGet, claimsPath(namespace)+"/"+claimName, "", nil)
		if err != nil {
			return err
		}
		switch code {
		case http.StatusOK:
			var held struct {
				Spec struct {
					HolderIdentity *string `json:"holderIdentity"`
				} `json:"spec"`
			}
			if err := json.Unmarshal(body, &held); err != nil {
				return errorx.Wrap(err, "read a namespace's claim", errorx.KindUnavailable)
			}
			if held.Spec.HolderIdentity == nil || *held.Spec.HolderIdentity != holder {
				return errorx.Wrap(defaultcluster.ErrNamespaceHeld,
					"the namespace "+namespace+" is not claimed for "+holder)
			}
			return nil
		case http.StatusNotFound:
		default:
			return fail("get the namespace's claim", code, body)
		}
		create, _ := json.Marshal(map[string]any{"apiVersion": "coordination.k8s.io/v1", "kind": "Lease",
			"metadata": map[string]any{"name": claimName, "namespace": namespace},
			"spec":     map[string]any{"holderIdentity": holder}})
		code, body, err = c.do(ctx, http.MethodPost, claimsPath(namespace), "application/json", create)
		if err != nil {
			return err
		}
		if code == http.StatusCreated || code == http.StatusOK {
			return nil
		}
		if code != http.StatusConflict {
			return fail("claim the namespace", code, body)
		}
	}
	return errorx.New(errorx.KindAborted, "the claim of "+namespace+" kept changing")
}

// apply writes the object by server-side apply.
func (c *Client) apply(ctx context.Context, path string, object []byte) (int, []byte, error) {
	return c.do(ctx, http.MethodPatch, path+"?fieldManager="+fieldManager+"&force=true",
		"application/apply-patch+yaml", object)
}

func plural(kind string) (string, error) {
	for _, r := range resources {
		if r.kind == kind {
			return r.plural, nil
		}
	}
	return "", errorx.New(errorx.KindInvalidArgument, "the kind "+kind+" is not a declared one")
}

func objectPath(namespace, plural, name string) string {
	return "/apis/" + declared.GroupVersion.Group + "/" + declared.GroupVersion.Version +
		"/namespaces/" + url.PathEscape(namespace) + "/" + plural + "/" + url.PathEscape(name)
}

// Put implements defaultcluster.Cluster.
func (c *Client) Put(ctx context.Context, namespace, kind, name string, object []byte) error {
	resource, err := plural(kind)
	if err != nil {
		return err
	}
	code, body, err := c.apply(ctx, objectPath(namespace, resource, name), object)
	if err != nil {
		return err
	}
	if code == http.StatusOK || code == http.StatusCreated {
		return nil
	}
	return fail("write the "+kind, code, body)
}

// Delete implements defaultcluster.Cluster.
func (c *Client) Delete(ctx context.Context, namespace, kind, name string) error {
	resource, err := plural(kind)
	if err != nil {
		return err
	}
	code, body, err := c.do(ctx, http.MethodDelete, objectPath(namespace, resource, name), "", nil)
	if err != nil {
		return err
	}
	if code != http.StatusOK && code != http.StatusAccepted && code != http.StatusNotFound {
		return fail("delete the "+kind, code, body)
	}
	return nil
}

// List implements defaultcluster.Cluster.
func (c *Client) List(ctx context.Context, namespace string) ([]defaultcluster.Stored, error) {
	var stored []defaultcluster.Stored
	for _, r := range resources {
		path := strings.TrimSuffix(objectPath(namespace, r.plural, "x"), "/x")
		code, body, err := c.do(ctx, http.MethodGet, path, "", nil)
		if err != nil {
			return nil, err
		}
		if code != http.StatusOK {
			return nil, fail("list the "+r.plural, code, body)
		}
		var list struct {
			Items []struct {
				Metadata struct {
					Name        string            `json:"name"`
					UID         string            `json:"uid"`
					Generation  int64             `json:"generation"`
					Labels      map[string]string `json:"labels"`
					Annotations map[string]string `json:"annotations"`
				} `json:"metadata"`
				Spec   json.RawMessage `json:"spec"`
				Status json.RawMessage `json:"status"`
			} `json:"items"`
		}
		if err := json.Unmarshal(body, &list); err != nil {
			return nil, errorx.Wrap(err, "read a list", errorx.KindUnavailable)
		}
		for _, item := range list.Items {
			object := defaultcluster.Stored{
				APIVersion: declared.GroupVersion.String(), Kind: r.kind,
				Name: item.Metadata.Name, UID: item.Metadata.UID,
				Generation: item.Metadata.Generation, Spec: item.Spec, Status: item.Status}
			if record, id, ok := declaration.OriginOf(item.Metadata.Labels, item.Metadata.Annotations); ok {
				object.Cluster, object.DeclarationID = record, id
			}
			stored = append(stored, object)
		}
	}
	return stored, nil
}

// DefinitionReleases implements defaultcluster.Cluster: each declared
// kind's CustomResourceDefinition, read by name. One the connector may not
// read, or the cluster does not hold, is left out.
func (c *Client) DefinitionReleases(ctx context.Context) (map[string]string, error) {
	releases := make(map[string]string, len(resources))
	for _, r := range resources {
		name := r.plural + "." + declared.GroupVersion.Group
		code, body, err := c.do(ctx, http.MethodGet,
			"/apis/apiextensions.k8s.io/v1/customresourcedefinitions/"+url.PathEscape(name), "", nil)
		if err != nil {
			return nil, err
		}
		switch code {
		case http.StatusOK:
		case http.StatusForbidden, http.StatusNotFound:
			continue
		default:
			return nil, fail("read the definition "+name, code, body)
		}
		var definition struct {
			Metadata struct {
				Annotations map[string]string `json:"annotations"`
			} `json:"metadata"`
		}
		if err := json.Unmarshal(body, &definition); err != nil {
			return nil, errorx.Wrap(err, "read a definition", errorx.KindUnavailable)
		}
		releases[r.kind] = definition.Metadata.Annotations[declared.AnnotationSpecRelease]
	}
	return releases, nil
}

// sameOrganization reports whether two annotations name one
// organization, each read in either form of its GRN, so a namespace an
// earlier connector annotated `grn:<id>` is still its organization's.
func sameOrganization(held, org string) bool {
	a, errA := grn.CanonicalOrganization(held)
	b, errB := grn.CanonicalOrganization(org)
	if errA != nil || errB != nil {
		return held == org
	}
	return a == b
}
