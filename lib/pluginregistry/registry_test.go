package pluginregistry_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/opencontainers/go-digest"
	ocispec "github.com/opencontainers/image-spec/specs-go/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/pluginregistry"
)

// fakeRegistry serves the distribution API's tags list, manifests and blobs of one repository, as a
// registry does to an anonymous reader.
type fakeRegistry struct {
	server    *httptest.Server
	repo      string
	tags      []string
	manifests map[string][]byte // by tag and by digest
	blobs     map[digest.Digest][]byte
	down      atomic.Bool
}

func newFakeRegistry(t *testing.T, repo string) *fakeRegistry {
	t.Helper()
	f := &fakeRegistry{repo: repo, manifests: map[string][]byte{}, blobs: map[digest.Digest][]byte{}}
	f.server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.server.Close)
	return f
}

func (f *fakeRegistry) host() string { return strings.TrimPrefix(f.server.URL, "http://") }

func (f *fakeRegistry) repository() string { return f.host() + "/" + f.repo }

// publish pushes a plugin of config under tag, under the names a plugin is built with now.
func (f *fakeRegistry) publish(t *testing.T, tag string, config pluginregistry.Config) digest.Digest {
	t.Helper()
	return f.publishAs(t, tag, pluginregistry.ArtifactType, pluginregistry.MediaTypeConfig, config)
}

// publishAs pushes a manifest of the given artifact type and config media type under tag.
func (f *fakeRegistry) publishAs(t *testing.T, tag, artifactType, configType string, config pluginregistry.Config) digest.Digest {
	t.Helper()
	rawConfig, err := json.Marshal(config)
	require.NoError(t, err)
	configDigest := digest.FromBytes(rawConfig)
	f.blobs[configDigest] = rawConfig
	manifest := ocispec.Manifest{
		MediaType:    ocispec.MediaTypeImageManifest,
		ArtifactType: artifactType,
		Config:       ocispec.Descriptor{MediaType: configType, Digest: configDigest, Size: int64(len(rawConfig))},
		Layers:       []ocispec.Descriptor{},
	}
	manifest.SchemaVersion = 2
	raw, err := json.Marshal(manifest)
	require.NoError(t, err)
	d := digest.FromBytes(raw)
	f.manifests[tag] = raw
	f.manifests[d.String()] = raw
	f.tags = append(f.tags, tag)
	return d
}

// publishOther pushes a manifest of another kind under tag, as a signature's referrer tag is.
func (f *fakeRegistry) publishOther(t *testing.T, tag string) {
	t.Helper()
	raw := []byte(`{"schemaVersion":2,"mediaType":"application/vnd.oci.image.manifest.v1+json","config":{"mediaType":"application/vnd.oci.empty.v1+json","digest":"sha256:44136fa355b3678a1146ad16f7e8649e94fb4fc21fe77e8310c060f61caaff8a","size":2},"layers":[]}`)
	f.manifests[tag] = raw
	f.tags = append(f.tags, tag)
}

func (f *fakeRegistry) serve(w http.ResponseWriter, r *http.Request) {
	if f.down.Load() {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
		return
	}
	prefix := "/v2/" + f.repo + "/"
	switch {
	case r.URL.Path == "/v2/":
		w.WriteHeader(http.StatusOK)
	case r.URL.Path == prefix+"tags/list":
		_ = json.NewEncoder(w).Encode(map[string]any{"name": f.repo, "tags": f.tags})
	case strings.HasPrefix(r.URL.Path, prefix+"manifests/"):
		raw, ok := f.manifests[strings.TrimPrefix(r.URL.Path, prefix+"manifests/")]
		if !ok {
			http.Error(w, `{"errors":[{"code":"MANIFEST_UNKNOWN"}]}`, http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", ocispec.MediaTypeImageManifest)
		w.Header().Set("Docker-Content-Digest", digest.FromBytes(raw).String())
		if r.Method != http.MethodHead {
			_, _ = w.Write(raw)
		}
	case strings.HasPrefix(r.URL.Path, prefix+"blobs/"):
		raw, ok := f.blobs[digest.Digest(strings.TrimPrefix(r.URL.Path, prefix+"blobs/"))]
		if !ok {
			http.Error(w, `{"errors":[{"code":"BLOB_UNKNOWN"}]}`, http.StatusNotFound)
			return
		}
		_, _ = w.Write(raw)
	default:
		http.NotFound(w, r)
	}
}

func nodeConfig(version string) pluginregistry.Config {
	return pluginregistry.Config{
		Name: "node", Version: version,
		Base: pluginregistry.Base{OSID: "debian", OSVersionID: "12", Architecture: "amd64"},
		Feature: pluginregistry.Feature{
			ID: "node", Version: version, Ref: "ghcr.io/devcontainers/features/node:1",
			OptionSchema: map[string]json.RawMessage{"version": json.RawMessage(`{"type":"string","default":"lts"}`)},
		},
	}
}

// The names are written out: they are what MICA admits and what the registries already hold.
func TestVersions_ReadsAPluginUnderMICAsNamesAndUnderMvmds(t *testing.T) {
	const (
		micaType, micaConfig = "application/vnd.garam.mica.plugin.v1", "application/vnd.garam.mica.plugin.config.v1+json"
		mvmdType, mvmdConfig = "application/vnd.garam.mvmd.plugin.v1", "application/vnd.garam.mvmd.plugin.config.v1+json"
	)
	assert.Equal(t, micaType, pluginregistry.ArtifactType)
	assert.Equal(t, micaConfig, pluginregistry.MediaTypeConfig)

	f := newFakeRegistry(t, "plugins/node")
	f.publishAs(t, "4.0.0", micaType, micaConfig, nodeConfig("4.0.0"))
	f.publishAs(t, "3.0.0", mvmdType, mvmdConfig, nodeConfig("3.0.0"))
	f.publishAs(t, "2.0.0", "", micaConfig, nodeConfig("2.0.0"))
	f.publishAs(t, "1.0.0", "", mvmdConfig, nodeConfig("1.0.0"))
	f.publishAs(t, "mixed-mica", micaType, mvmdConfig, nodeConfig("9.0.0"))
	f.publishAs(t, "mixed-mvmd", mvmdType, micaConfig, nodeConfig("9.0.1"))
	r := pluginregistry.New(plain)

	versions, err := r.Versions(context.Background(), f.repository())
	require.NoError(t, err)
	tags := make([]string, 0, len(versions))
	for _, v := range versions {
		tags = append(tags, v.Tag)
	}
	assert.Equal(t, []string{"4.0.0", "3.0.0", "2.0.0", "1.0.0"}, tags)

	old, err := r.Resolve(context.Background(), f.repository(), "3.0.0")
	require.NoError(t, err)
	assert.Equal(t, "3.0.0", old.Config.Version)
	_, err = r.Resolve(context.Background(), f.repository(), "mixed-mica")
	assert.ErrorIs(t, err, pluginregistry.ErrNotPlugin)
}

func TestVersions_ReadsEachPluginTagsConfigNewestFirst(t *testing.T) {
	f := newFakeRegistry(t, "plugins/node")
	older := f.publish(t, "1.2.0-debian-12-amd64", nodeConfig("1.2.0"))
	newer := f.publish(t, "1.10.0-debian-12-amd64", nodeConfig("1.10.0"))
	f.publish(t, "2.0.0-rc.1-debian-12-amd64", nodeConfig("2.0.0-rc.1"))
	f.publishOther(t, "sha256-"+strings.Repeat("a", 64)+".sig")

	versions, err := pluginregistry.New(plain).Versions(context.Background(), f.repository())
	require.NoError(t, err)

	require.Len(t, versions, 3, "the signature's tag is no version")
	assert.Equal(t, "2.0.0-rc.1-debian-12-amd64", versions[0].Tag)
	assert.False(t, versions[0].Stable())
	assert.Equal(t, "1.10.0-debian-12-amd64", versions[1].Tag)
	assert.True(t, versions[1].Stable())
	assert.Equal(t, newer.String(), versions[1].Digest)
	assert.Equal(t, older.String(), versions[2].Digest)
	assert.Equal(t, "node", versions[1].Config.Feature.ID)
	assert.JSONEq(t, `{"type":"string","default":"lts"}`, string(versions[1].Config.Feature.OptionSchema["version"]))
	assert.Equal(t, f.repository()+"@"+newer.String(), versions[1].Ref(f.repository()))
}

func TestResolve_PinsATagToItsDigest(t *testing.T) {
	f := newFakeRegistry(t, "plugins/node")
	d := f.publish(t, "1.2.0-debian-12-amd64", nodeConfig("1.2.0"))
	registry := pluginregistry.New(plain)

	v, err := registry.Resolve(context.Background(), f.repository(), "1.2.0-debian-12-amd64")
	require.NoError(t, err)
	assert.Equal(t, d.String(), v.Digest)
	assert.Equal(t, "1.2.0", v.Config.Version)

	f.publishOther(t, "not-a-plugin")
	_, err = registry.Resolve(context.Background(), f.repository(), "not-a-plugin")
	require.ErrorIs(t, err, pluginregistry.ErrNotPlugin)
}

func TestParseReference(t *testing.T) {
	ref, err := pluginregistry.ParseReference("ghcr.io/devcontainers/features/node:1")
	require.NoError(t, err)
	assert.Equal(t, pluginregistry.Reference{Repository: "ghcr.io/devcontainers/features/node", Tag: "1"}, ref)
	assert.Equal(t, "node", pluginregistry.FeatureID(ref.Repository))

	pinned := "ghcr.io/garamsh/plugins/go@sha256:" + strings.Repeat("b", 64)
	ref, err = pluginregistry.ParseReference(pinned)
	require.NoError(t, err)
	assert.Equal(t, "sha256:"+strings.Repeat("b", 64), ref.Digest)

	for _, bad := range []string{"", "node", "ghcr.io/Upper/Case:1", "ghcr.io/x/y:bad tag"} {
		_, err := pluginregistry.ParseReference(bad)
		assert.ErrorIs(t, err, pluginregistry.ErrInvalidReference, bad)
	}
}

func TestCache_AnswersTheLastReadMarkedStaleWhereTheRegistryIsDown(t *testing.T) {
	f := newFakeRegistry(t, "plugins/node")
	f.publish(t, "1.2.0-debian-12-amd64", nodeConfig("1.2.0"))
	cache := pluginregistry.NewCache(pluginregistry.New(plain), time.Nanosecond)

	first, err := cache.Versions(context.Background(), f.repository())
	require.NoError(t, err)
	require.Len(t, first.Versions, 1)
	assert.False(t, first.Stale)

	f.down.Store(true)
	time.Sleep(time.Millisecond)
	stale, err := cache.Versions(context.Background(), f.repository())
	require.NoError(t, err)
	assert.True(t, stale.Stale)
	assert.Equal(t, first.Versions, stale.Versions)
	assert.Equal(t, first.ReadAt, stale.ReadAt)

	// With nothing read before, the registry's failure is answered.
	_, err = pluginregistry.NewCache(pluginregistry.New(plain), 0).
		Versions(context.Background(), f.host()+"/plugins/other")
	require.Error(t, err)
}

type countingSource struct{ reads atomic.Int32 }

func (c *countingSource) Versions(context.Context, string) ([]pluginregistry.Version, error) {
	c.reads.Add(1)
	return nil, errors.New("not reached twice")
}

func TestCache_AnswersAFreshCopyWithoutReading(t *testing.T) {
	source := &countingSource{}
	cache := pluginregistry.NewCache(source, time.Hour)
	_, _ = cache.Versions(context.Background(), "r")
	assert.Equal(t, int32(1), source.reads.Load())
}

func TestDefaults_AreTheFirstVersionsSixWithDockerAndDisplayBaked(t *testing.T) {
	defaults := pluginregistry.Defaults()
	ids := []string{}
	for _, d := range defaults {
		ids = append(ids, d.ID)
		assert.NotEmpty(t, d.Description["en"], d.ID)
		assert.NotEmpty(t, d.Description["ko"], d.ID)
		assert.Equal(t, d.ID == "docker" || d.ID == "display", d.Baked, d.ID)
	}
	assert.Equal(t, []string{"node", "python", "go", "rust", "docker", "display"}, ids)
	assert.Equal(t, "ghcr.io/garamsh/plugins/node", defaults[0].Repository("ghcr.io/garamsh/plugins/"))
}

// plain reaches the test registry over http, with no retry, so a registry that is down fails at once.
var plain = pluginregistry.Options{PlainHTTP: true, HTTPClient: http.DefaultClient}
