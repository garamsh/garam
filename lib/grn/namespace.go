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

// legacyOrganization is the short form of an organization an earlier
// client wrote, `grn:` and the identifier.
var legacyOrganization = regexp.MustCompile(`^grn:([a-z0-9]([-a-z0-9]*[a-z0-9])?)$`)

// OrganizationID answers the identifier of the organization an owner
// GRN names. The canonical form is [Org]'s, `grn:root/iam/org/<id>`;
// the short `grn:<id>` that an earlier client wrote is read as well.
func OrganizationID(owner string) (string, error) {
	if match := legacyOrganization.FindStringSubmatch(owner); match != nil {
		return match[1], nil
	}
	g, err := Parse(owner)
	if err != nil || g.Organization != RootOwner || g.Service != "iam" ||
		g.ServiceType != ServiceTypeOrg || g.Ancestors != "" || g.Locator != "" ||
		!legacyOrganization.MatchString(prefix+g.Identifier) {
		return "", errorx.New(errorx.KindInvalidArgument,
			"the owner "+owner+" is no organization")
	}
	return g.Identifier, nil
}

// CanonicalOrganization answers the canonical GRN of the organization
// an owner GRN names, in either form.
func CanonicalOrganization(owner string) (string, error) {
	id, err := OrganizationID(owner)
	if err != nil {
		return "", err
	}
	return Org(id).String(), nil
}

// NamespaceOf answers the namespace a bot of owner is declared in on
// the default cluster (ADR-0246): for the organization `grn:acme` (in
// either form), `org-acme`. The platform writes it into the
// declaration and the default-cluster connector accepts no other, so
// the two read this one rule.
func NamespaceOf(owner string) (string, error) {
	id, err := OrganizationID(owner)
	if err != nil || len(namespacePrefix+id) > namespaceMax {
		return "", errorx.New(errorx.KindInvalidArgument,
			"the owner "+owner+" has no namespace name")
	}
	return namespacePrefix + id, nil
}
