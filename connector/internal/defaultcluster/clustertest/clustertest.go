// Package clustertest holds an in-memory defaultcluster.Cluster for
// tests: it keeps what is written, holds each namespace to its owner
// and refuses an object past the ResourceQuota the way the API server
// does, so no test reaches a real cluster.
package clustertest

import (
	"context"
	"encoding/json"
	"sync"

	"k8s.io/apimachinery/pkg/api/resource"

	declared "github.com/garamsh/garam/bot/api/declaration/v1alpha1"

	"github.com/garamsh/garam/connector/internal/declaration"
	"github.com/garamsh/garam/connector/internal/defaultcluster"
)

// stringMembers answers the string members of a decoded map.
func stringMembers(decoded map[string]any) map[string]string {
	read := map[string]string{}
	for key, value := range decoded {
		if text, ok := value.(string); ok {
			read[key] = text
		}
	}
	return read
}

// Memory is a defaultcluster.Cluster held in memory.
type Memory struct {
	mu         sync.Mutex
	namespaces map[string]*namespace
	// Calls records each call as "<call> <namespace>[/<kind>/<name>]".
	calls []string
}

type namespace struct {
	org     string
	claim   string
	quota   map[string]resource.Quantity
	objects map[string]map[string]any // kind/name -> object
}

var _ defaultcluster.Cluster = (*Memory)(nil)

// New answers an empty cluster.
func New() *Memory { return &Memory{namespaces: map[string]*namespace{}} }

// Calls answers what was called, in order.
func (m *Memory) Calls() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]string(nil), m.calls...)
}

// Namespaces answers the names of the namespaces made.
func (m *Memory) Namespaces() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	names := []string{}
	for name := range m.namespaces {
		names = append(names, name)
	}
	return names
}

// Quota answers the hard limits of the namespace's quota.
func (m *Memory) Quota(name string) map[string]resource.Quantity {
	m.mu.Lock()
	defer m.mu.Unlock()
	if n := m.namespaces[name]; n != nil {
		return n.quota
	}
	return nil
}

// Count answers how many objects of kind the namespace holds.
func (m *Memory) Count(name, kind string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	count := 0
	if n := m.namespaces[name]; n != nil {
		for key := range n.objects {
			if len(key) > len(kind) && key[:len(kind)+1] == kind+"/" {
				count++
			}
		}
	}
	return count
}

// Annotations answers the annotations of the object the namespace holds as kind/objectName, nil
// where there is none.
func (m *Memory) Annotations(name, kind, objectName string) map[string]string {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := m.namespaces[name]
	if n == nil {
		return nil
	}
	metadata, _ := n.objects[kind+"/"+objectName]["metadata"].(map[string]any)
	annotations, _ := metadata["annotations"].(map[string]any)
	out := map[string]string{}
	for key, value := range annotations {
		out[key], _ = value.(string)
	}
	return out
}

// Claim answers the release the namespace is claimed for, empty where
// it is claimed for none.
func (m *Memory) Claim(name string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if n := m.namespaces[name]; n != nil {
		return n.claim
	}
	return ""
}

// SeedClaim claims the namespace for release, as another writer would.
func (m *Memory) SeedClaim(name, org, release string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := m.namespaces[name]
	if n == nil {
		n = &namespace{org: org, objects: map[string]map[string]any{}}
		m.namespaces[name] = n
	}
	n.claim = release
}

// Seed puts an object into the namespace as written by another owner,
// past the quota's check.
func (m *Memory) Seed(name, org, kind, objectName string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := m.namespaces[name]
	if n == nil {
		n = &namespace{org: org, objects: map[string]map[string]any{}}
		m.namespaces[name] = n
	}
	n.objects[kind+"/"+objectName] = map[string]any{"kind": kind,
		"metadata": map[string]any{"name": objectName}}
}

func (m *Memory) record(call string) { m.calls = append(m.calls, call) }

// EnsureNamespace implements defaultcluster.Cluster.
func (m *Memory) EnsureNamespace(_ context.Context, name, org string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.record("namespace " + name)
	if n := m.namespaces[name]; n != nil {
		if n.org != org {
			return defaultcluster.ErrNamespaceHeld
		}
		return nil
	}
	m.namespaces[name] = &namespace{org: org, objects: map[string]map[string]any{}}
	return nil
}

// EnsureClaim implements defaultcluster.Cluster.
func (m *Memory) EnsureClaim(_ context.Context, name, holder string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.record("claim " + name)
	n := m.namespaces[name]
	switch n.claim {
	case "":
		n.claim = holder
	case holder:
	default:
		return defaultcluster.ErrNamespaceHeld
	}
	return nil
}

// EnsureQuota implements defaultcluster.Cluster.
func (m *Memory) EnsureQuota(_ context.Context, name string,
	hard map[string]resource.Quantity) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.record("quota " + name)
	m.namespaces[name].quota = hard
	return nil
}

// Put implements defaultcluster.Cluster. An object that would pass the
// quota's count of its kind is refused with ErrQuota.
func (m *Memory) Put(_ context.Context, name, kind, objectName string, object []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.record("put " + name + "/" + kind + "/" + objectName)
	n := m.namespaces[name]
	key := kind + "/" + objectName
	if _, exists := n.objects[key]; !exists && kind == "Bot" {
		if hard, ok := n.quota["count/bots.bot.garam.sh"]; ok {
			count := 0
			for held := range n.objects {
				if held[:4] == "Bot/" {
					count++
				}
			}
			if int64(count) >= hard.Value() {
				return defaultcluster.ErrQuota
			}
		}
	}
	var stored map[string]any
	if err := json.Unmarshal(object, &stored); err != nil {
		return err
	}
	n.objects[key] = stored
	return nil
}

// Object answers the object stored under kind and objectName in the
// namespace name, nil where there is none.
func (m *Memory) Object(name, kind, objectName string) map[string]any {
	m.mu.Lock()
	defer m.mu.Unlock()
	if n := m.namespaces[name]; n != nil {
		return n.objects[kind+"/"+objectName]
	}
	return nil
}

// Delete implements defaultcluster.Cluster.
func (m *Memory) Delete(_ context.Context, name, kind, objectName string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.record("delete " + name + "/" + kind + "/" + objectName)
	if n := m.namespaces[name]; n != nil {
		delete(n.objects, kind+"/"+objectName)
	}
	return nil
}

// List implements defaultcluster.Cluster.
func (m *Memory) List(_ context.Context, name string) ([]defaultcluster.Stored, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.record("list " + name)
	n := m.namespaces[name]
	if n == nil {
		return nil, nil
	}
	var stored []defaultcluster.Stored
	for _, object := range n.objects {
		meta, _ := object["metadata"].(map[string]any)
		labels, _ := meta["labels"].(map[string]any)
		annotations, _ := meta["annotations"].(map[string]any)
		item := defaultcluster.Stored{APIVersion: declared.GroupVersion.String(),
			Kind: object["kind"].(string), Name: meta["name"].(string),
			UID: "uid-" + meta["name"].(string)}
		if record, id, ok := declaration.OriginOf(stringMembers(labels), stringMembers(annotations)); ok {
			item.Cluster, item.DeclarationID = record, id
		}
		stored = append(stored, item)
	}
	return stored, nil
}
