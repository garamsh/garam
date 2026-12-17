package controller

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path"

	botv1 "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"k8s.io/apimachinery/pkg/fields"
	"k8s.io/apimachinery/pkg/util/validation"
	"sigs.k8s.io/controller-runtime/pkg/cache"
)

// ControllerBinding is one of the place's controller bindings (garam-bot ADR 0051 decision 2, operator
// ADR 0113): what a Bot whose bot.garam.sh/managed-by names it is given to reach its controller's
// messages. Its controller's token is interface 6's, served by the place's connector.
type ControllerBinding struct {
	// Name is the binding's name, a DNS label other than cluster.
	Name string `json:"name"`
	// MessageSourceURL is the controller's message source as a Bot's Pod dials it, and MessageOrigin the
	// controller's origin, which each proof of a poll names and every message's signature is issued by.
	MessageSourceURL string `json:"messageSourceUrl"`
	MessageOrigin    string `json:"messageOrigin"`
	// Trust names, in the release's namespace, the ConfigMap and its key holding the roots the
	// controller's certificate chains to.
	Trust BindingTrust `json:"trust"`
	// HTTPSProxy is the proxy a Bot's Pod reaches the controller through, empty for none, and NoProxy
	// what it reaches directly.
	HTTPSProxy string `json:"httpsProxy,omitempty"`
	NoProxy    string `json:"noProxy,omitempty"`

	// Cache, under TrustCacheOptions, holds the binding's trust ConfigMap alone, which the manager's
	// cache does not: the trust is read through it, and every Bot is woken by its change.
	Cache cache.Cache `json:"-"`
}

// BindingTrust names the ConfigMap holding a binding's trust, and its key.
type BindingTrust struct {
	ConfigMap string `json:"configMap"`
	Key       string `json:"key"`
}

// ReadControllerBindings reads the bindings file at file, a JSON array of ControllerBinding, as the
// chart renders its controllers value. A binding the file does not define fully, a member it does not
// name, and two bindings of one name fail the read.
func ReadControllerBindings(file string) ([]ControllerBinding, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("read the controller bindings: %w", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var bindings []ControllerBinding
	if err := decoder.Decode(&bindings); err != nil {
		return nil, fmt.Errorf("the controller bindings: %w", err)
	}
	seen := map[string]bool{}
	for _, b := range bindings {
		if err := b.validate(); err != nil {
			return nil, err
		}
		if seen[b.Name] {
			return nil, fmt.Errorf("the controller binding %s is named twice", b.Name)
		}
		seen[b.Name] = true
	}
	return bindings, nil
}

func (b ControllerBinding) validate() error {
	if b.Name == botv1.ManagedByCluster || len(validation.IsDNS1123Label(b.Name)) > 0 {
		return fmt.Errorf("the controller binding %q: its name is a DNS label other than %q", b.Name, botv1.ManagedByCluster)
	}
	if u, err := url.Parse(b.MessageSourceURL); err != nil || u.Scheme != "https" || u.Host == "" {
		return fmt.Errorf("the controller binding %s: messageSourceUrl is not an https URL", b.Name)
	}
	if b.MessageOrigin == "" || b.Trust.ConfigMap == "" || b.Trust.Key == "" {
		return fmt.Errorf("the controller binding %s: messageOrigin, trust.configMap and trust.key are required", b.Name)
	}
	if b.HTTPSProxy == "" && b.NoProxy != "" {
		return fmt.Errorf("the controller binding %s: noProxy needs httpsProxy", b.Name)
	}
	return nil
}

// runtimeFile is the binding as the runtime reads it in --controller-binding-file (garam-bot
// runtime.md §The controller binding), its trust at the trust copy's mount.
func (b ControllerBinding) runtimeFile() ([]byte, error) {
	file, err := json.Marshal(map[string]string{
		"name": b.Name, "messageSourceUrl": b.MessageSourceURL, "messageOrigin": b.MessageOrigin,
		"trustFile": path.Join(trustDir, controllerTrustName),
	})
	if err != nil {
		return nil, fmt.Errorf("render the controller binding %s: %w", b.Name, err)
	}
	return file, nil
}

// TrustCacheOptions narrow the cache of a binding's trust to the ConfigMap name of namespace, by a
// field selector on its name, which RBAC applies resourceNames to.
func TrustCacheOptions(namespace, name string) cache.Options {
	return cache.Options{DefaultNamespaces: map[string]cache.Config{namespace: {
		FieldSelector: fields.OneTermEqualSelector("metadata.name", name),
	}}}
}

// botController is what one Bot of a binding is given of it: the binding, its file as the runtime
// reads it, and its trust as last read.
type botController struct {
	binding *ControllerBinding
	file    []byte
	trust   string
}
