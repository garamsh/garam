// Package pluginregistry reads a workspace plugin's versions from its OCI registry: the repository's
// tags, and each tag's manifest and config blob, which carry the Feature's id, version and option
// schema (garam-bot ADR 0098, mvmd ADR 0122 items 1 and 14). It pulls no layer and verifies no
// signature: mvmd does both.
package pluginregistry

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"

	"github.com/opencontainers/go-digest"
	ocispec "github.com/opencontainers/image-spec/specs-go/v1"
	"golang.org/x/sync/errgroup"
	"oras.land/oras-go/v2/registry"
	"oras.land/oras-go/v2/registry/remote"
	"oras.land/oras-go/v2/registry/remote/auth"
	"oras.land/oras-go/v2/registry/remote/retry"
)

// The media types of a plugin artifact as MICA builds it (garamsh/mica lib/plugin).
const (
	ArtifactType    = "application/vnd.garam.mica.plugin.v1"
	MediaTypeConfig = "application/vnd.garam.mica.plugin.config.v1+json"
)

// The media types mvmd built plugins under, which registries still hold. They are read and never
// written.
const (
	legacyArtifactType    = "application/vnd.garam.mvmd.plugin.v1"
	legacyMediaTypeConfig = "application/vnd.garam.mvmd.plugin.config.v1+json"
)

// isPlugin says whether the manifest is a plugin artifact under either set of names. Its config's
// media type says which set, and an artifact type it names must be of the same one.
func isPlugin(manifest ocispec.Manifest) bool {
	var artifactType string
	switch manifest.Config.MediaType {
	case MediaTypeConfig:
		artifactType = ArtifactType
	case legacyMediaTypeConfig:
		artifactType = legacyArtifactType
	default:
		return false
	}

	return manifest.ArtifactType == "" || manifest.ArtifactType == artifactType
}

// The bounds of one read, so a registry cannot make the reader hold more than a listing needs.
const (
	// DefaultMaxTags is how many tags a repository's versions are read from.
	DefaultMaxTags = 200
	// maxManifest and maxConfig bound a manifest and a config blob.
	maxManifest = 1 << 20
	maxConfig   = 1 << 20
	// reads is how many tags are read at once.
	reads = 8
)

// ErrNotPlugin answers a reference whose manifest is not a plugin artifact.
var ErrNotPlugin = errors.New("pluginregistry: the reference is not a workspace plugin")

// ErrInvalidReference answers a reference that is not <registry>/<repository>[:tag|@digest].
var ErrInvalidReference = errors.New("pluginregistry: not an OCI reference")

// Config is the part of a plugin's config blob a listing shows (mvmd lib/plugin Config).
type Config struct {
	// Name and Version are the plugin's: its source Feature's id and version.
	Name     string       `json:"name"`
	Version  string       `json:"version"`
	Base     Base         `json:"base"`
	Requires Requirements `json:"requires"`
	Feature  Feature      `json:"feature"`
}

// Base is what a plugin was built for: an OS by its os-release ID and VERSION_ID, and an
// architecture.
type Base struct {
	OSID         string `json:"osID"`
	OSVersionID  string `json:"osVersionID"`
	Architecture string `json:"architecture"`
}

// Requirements are what a plugin needs of its VM, which a running VM cannot be given: a plugin that
// names one waits for a restart (mvmd ADR 0122 item 6).
type Requirements struct {
	NestedVirtualization bool   `json:"nestedVirtualization,omitempty"`
	GPU                  bool   `json:"gpu,omitempty"`
	MemoryBytes          uint64 `json:"memoryBytes,omitempty"`
}

// NeedsRestart reports whether a plugin of these requirements waits for a restart to apply.
func (r Requirements) NeedsRestart() bool {
	return r.NestedVirtualization || r.GPU || r.MemoryBytes > 0
}

// Feature is the devcontainer Feature the plugin was built from.
type Feature struct {
	ID      string            `json:"id"`
	Version string            `json:"version"`
	Ref     string            `json:"ref"`
	Options map[string]string `json:"options,omitempty"`
	// OptionSchema is devcontainer-feature.json's options, as written: each option's type, default,
	// description and proposals.
	OptionSchema map[string]json.RawMessage `json:"optionSchema,omitempty"`
}

// Version is one tag of a plugin's repository.
type Version struct {
	Tag string
	// Digest is the manifest's, which a declaration pins (bot ADR 0098 decision 2).
	Digest string
	Config Config
}

// Stable reports whether the plugin's version is a release: semantic version with no pre-release.
func (v Version) Stable() bool {
	s, ok := parseSemver(v.Config.Version)
	return ok && s.pre == ""
}

// Ref is the version's reference pinned by digest: <repository>@<digest>.
func (v Version) Ref(repository string) string {
	return repository + "@" + v.Digest
}

// Options are how a Registry reaches registries.
type Options struct {
	// HTTPClient carries the requests; nil is PublicClient, which reaches public addresses alone. A
	// Registry with PlainHTTP and no client uses retry's default client, which reaches any address.
	HTTPClient *http.Client
	// PlainHTTP reaches registries over http, for a test registry alone.
	PlainHTTP bool
	// MaxTags bounds the tags one listing reads; zero is DefaultMaxTags.
	MaxTags int
	// Credential answers a registry's credential, and is nil for anonymous reads.
	Credential func(ctx context.Context, host string) (auth.Credential, error)
}

// Registry reads plugins' versions from their registries.
type Registry struct {
	client    *auth.Client
	plainHTTP bool
	maxTags   int
}

// New returns a Registry under o.
func New(o Options) *Registry {
	base := o.HTTPClient
	switch {
	case base != nil:
	case o.PlainHTTP:
		base = retry.DefaultClient
	default:
		base = PublicClient()
	}
	client := &auth.Client{Client: base, Cache: auth.NewCache()}
	if o.Credential != nil {
		client.Credential = o.Credential
	}
	if o.MaxTags <= 0 {
		o.MaxTags = DefaultMaxTags
	}
	return &Registry{client: client, plainHTTP: o.PlainHTTP, maxTags: o.MaxTags}
}

// Reference is a parsed OCI reference: a repository, and a tag or a digest or neither.
type Reference struct {
	Repository string
	Tag        string
	Digest     string
}

// ParseReference reads <registry>/<repository>[:tag][@digest], the form a Feature reference takes,
// such as ghcr.io/devcontainers/features/node:1.
func ParseReference(s string) (Reference, error) {
	ref, err := registry.ParseReference(strings.TrimSpace(s))
	if err != nil || !strings.Contains(ref.Repository, "/") && ref.Registry == "" {
		return Reference{}, fmt.Errorf("%w: %q", ErrInvalidReference, s)
	}
	out := Reference{Repository: ref.Registry + "/" + ref.Repository}
	if d, err := ref.Digest(); err == nil {
		out.Digest = d.String()
	} else if ref.Reference != "" {
		out.Tag = ref.Reference
	}
	return out, nil
}

// FeatureID is the last path segment of a repository, a Feature's id by devcontainer's convention.
func FeatureID(repository string) string {
	return repository[strings.LastIndex(repository, "/")+1:]
}

func (r *Registry) repository(repository string) (*remote.Repository, error) {
	repo, err := remote.NewRepository(repository)
	if err != nil {
		return nil, fmt.Errorf("%w: %q: %w", ErrInvalidReference, repository, err)
	}
	repo.Client = r.client
	repo.PlainHTTP = r.plainHTTP
	return repo, nil
}

// Versions reads the repository's plugin versions, newest first: each tag whose manifest is a plugin
// artifact, with its digest and config. A tag that is not one, such as a signature's, is left out.
func (r *Registry) Versions(ctx context.Context, repository string) ([]Version, error) {
	repo, err := r.repository(repository)
	if err != nil {
		return nil, err
	}
	var tags []string
	err = repo.Tags(ctx, "", func(page []string) error {
		tags = append(tags, page...)
		if len(tags) >= r.maxTags {
			tags = tags[:r.maxTags]
			return errEnough
		}
		return nil
	})
	if err != nil && !errors.Is(err, errEnough) {
		return nil, fmt.Errorf("list the tags of %s: %w", repository, err)
	}

	found := make([]*Version, len(tags))
	group, ctx := errgroup.WithContext(ctx)
	group.SetLimit(reads)
	for i, tag := range tags {
		group.Go(func() error {
			v, err := r.read(ctx, repo, tag)
			switch {
			case errors.Is(err, ErrNotPlugin):
				return nil
			case err != nil:
				return err
			}
			found[i] = &v
			return nil
		})
	}
	if err := group.Wait(); err != nil {
		return nil, fmt.Errorf("read the versions of %s: %w", repository, err)
	}
	versions := make([]Version, 0, len(found))
	for _, v := range found {
		if v != nil {
			versions = append(versions, *v)
		}
	}
	slices.SortStableFunc(versions, newestFirst)
	return versions, nil
}

var errEnough = errors.New("enough tags")

// Resolve reads the version a tag or a digest names, so a declaration pins its digest.
func (r *Registry) Resolve(ctx context.Context, repository, reference string) (Version, error) {
	repo, err := r.repository(repository)
	if err != nil {
		return Version{}, err
	}
	v, err := r.read(ctx, repo, reference)
	if err != nil {
		return Version{}, fmt.Errorf("resolve %s:%s: %w", repository, reference, err)
	}
	return v, nil
}

// read reads one tag's or digest's manifest and config blob.
func (r *Registry) read(ctx context.Context, repo *remote.Repository, reference string) (Version, error) {
	desc, body, err := repo.FetchReference(ctx, reference)
	if err != nil {
		return Version{}, err
	}
	defer body.Close()
	if desc.MediaType != ocispec.MediaTypeImageManifest {
		return Version{}, ErrNotPlugin
	}
	raw, err := readAll(body, maxManifest)
	if err != nil {
		return Version{}, fmt.Errorf("read the manifest of %s: %w", reference, err)
	}
	if digest.FromBytes(raw) != desc.Digest {
		return Version{}, fmt.Errorf("the manifest of %s does not match its digest", reference)
	}
	var manifest ocispec.Manifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return Version{}, fmt.Errorf("decode the manifest of %s: %w", reference, err)
	}
	if !isPlugin(manifest) {
		return Version{}, ErrNotPlugin
	}
	if manifest.Config.Size > maxConfig {
		return Version{}, fmt.Errorf("the config of %s is %d bytes, above %d", reference, manifest.Config.Size, maxConfig)
	}
	blob, err := repo.Blobs().Fetch(ctx, manifest.Config)
	if err != nil {
		return Version{}, fmt.Errorf("fetch the config of %s: %w", reference, err)
	}
	defer blob.Close()
	rawConfig, err := readAll(blob, maxConfig)
	if err != nil {
		return Version{}, fmt.Errorf("read the config of %s: %w", reference, err)
	}
	if digest.FromBytes(rawConfig) != manifest.Config.Digest {
		return Version{}, fmt.Errorf("the config of %s does not match its digest", reference)
	}
	var config Config
	if err := json.Unmarshal(rawConfig, &config); err != nil {
		return Version{}, fmt.Errorf("decode the config of %s: %w", reference, err)
	}
	tag := reference
	if strings.HasPrefix(reference, "sha256:") {
		tag = ""
	}
	return Version{Tag: tag, Digest: desc.Digest.String(), Config: config}, nil
}

func readAll(r io.Reader, limit int64) ([]byte, error) {
	raw, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(raw)) > limit {
		return nil, fmt.Errorf("above %d bytes", limit)
	}
	return raw, nil
}

// newestFirst orders versions by their plugin's semantic version, newest first, a release before its
// pre-releases, and versions that are not semantic after all others, by tag.
func newestFirst(a, b Version) int {
	sa, okA := parseSemver(a.Config.Version)
	sb, okB := parseSemver(b.Config.Version)
	switch {
	case okA && okB:
		if c := compareSemver(sb, sa); c != 0 {
			return c
		}
	case okA:
		return -1
	case okB:
		return 1
	}
	return strings.Compare(b.Tag, a.Tag)
}
