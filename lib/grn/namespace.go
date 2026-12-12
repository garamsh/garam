package grn

import (
	"regexp"

	"github.com/garamsh/garam/lib/errorx"
)

// namespacePrefix opens the namespace of every organization's bots on
// the default cluster.
const namespacePrefix = "org-"

// namespaceMax is the longest name a Kubernetes namespace may have.
const namespaceMax = 63

// ownerOrganization is an organization as the owner of a bot on the
// default cluster: `grn:` and the organization's identifier.
var ownerOrganization = regexp.MustCompile(`^grn:([a-z0-9]([-a-z0-9]*[a-z0-9])?)$`)

// OwnerOf answers the owner GRN of the resources of organization id:
// `grn:` and the identifier, the form a resource's GRN opens with.
func OwnerOf(organization string) string {
	return prefix + organization
}

// NamespaceOf answers the namespace a bot of owner is declared in on
// the default cluster (ADR-0246): for an organization `grn:acme`,
// `org-acme`. The platform writes it into the declaration and the
// default-cluster connector accepts no other, so the two read this one
// rule.
func NamespaceOf(owner string) (string, error) {
	match := ownerOrganization.FindStringSubmatch(owner)
	if match == nil || len(namespacePrefix+match[1]) > namespaceMax {
		return "", errorx.New(errorx.KindInvalidArgument,
			"the owner "+owner+" has no namespace name")
	}
	return namespacePrefix + match[1], nil
}
