package grn

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"

	"github.com/garamsh/garam/lib/errorx"
)

// modelKeyName is a model key's name: a DNS label, as a Bot's
// `agent.accounts` names it.
var modelKeyName = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)

// modelKeyMax is the longest a model key's name may be.
const modelKeyMax = 63

// CheckModelKeyName refuses a model key's name that is not a DNS label
// of at most 63 characters.
func CheckModelKeyName(key string) error {
	if len(key) > modelKeyMax || !modelKeyName.MatchString(key) {
		return errorx.New(errorx.KindInvalidArgument,
			"a model key's name is a DNS label of at most 63 characters")
	}
	return nil
}

// ModelKeyBinding answers the name of the sealed secret that holds the
// model key named key of the organization owner names, in a garam-run
// cluster's gateway, which is also the binding of the LLM gateway's
// base URL (ADR-0247 decision 4, ADR-0307). The cluster's caller holds
// every organization's secrets under one namespace of names, so the
// name is a digest of the canonical organization and the key: one
// organization's key never names another's secret, and the platform,
// which puts the secret, and the default-cluster connector, which binds
// a bot to it, read this one rule.
func ModelKeyBinding(owner, key string) (string, error) {
	if err := CheckModelKeyName(key); err != nil {
		return "", err
	}
	canonical, err := CanonicalOrganization(owner)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(canonical + "\n" + key))
	return "mk-" + hex.EncodeToString(sum[:])[:40], nil
}
