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

// userNamespacePrefix opens the namespace of every person's bots on
// the default cluster, and the owner segment of a person's own
// installation and instances. The platform mints an organization's
// identifier as sixteen hex digits (api.CreateOrg), which never hold a
// dash, so no organization the platform made has a segment equal to a
// person's. The short forms `grn:<id>` that [OrganizationID] still
// reads are earlier clients' spelling of such an identifier.
const userNamespacePrefix = "user-"

// UserID answers the identifier of the person an owner GRN names, the
// canonical `grn:root/iam/user/<id>`.
func UserID(owner string) (string, error) {
	g, err := Parse(owner)
	if err != nil || g.Organization != RootOwner || g.Service != "iam" ||
		g.ServiceType != "user" || g.Ancestors != "" || g.Locator != "" {
		return "", errorx.New(errorx.KindInvalidArgument,
			"the owner "+owner+" is no person")
	}
	return g.Identifier, nil
}

// IsPerson reports whether owner names a person rather than an
// organization.
func IsPerson(owner string) bool {
	_, err := UserID(owner)
	return err == nil
}

// OwnerSegment answers the organization segment that every resource of
// owner's own default-cluster installation carries in its GRN: the
// organization's identifier, or `user-<id>` for a person.
func OwnerSegment(owner string) (string, error) {
	if id, err := UserID(owner); err == nil {
		return userNamespacePrefix + id, nil
	}
	return OrganizationID(owner)
}

// CanonicalOwner answers the canonical GRN of the organization or the
// person owner names.
func CanonicalOwner(owner string) (string, error) {
	if id, err := UserID(owner); err == nil {
		return New(RootOwner, "user", id).String(), nil
	}
	return CanonicalOrganization(owner)
}

// NamespaceOf answers the namespace a bot of owner is declared in on
// the default cluster (ADR-0246, ADR-0250): for the organization
// `grn:acme` (in either form), `org-acme`, and for the person
// `grn:root/iam/user/ada`, `user-ada`. The platform writes it into the
// declaration and the default-cluster connector accepts no other, so
// the two read this one rule.
func NamespaceOf(owner string) (string, error) {
	var name string
	if id, err := UserID(owner); err == nil {
		name = userNamespacePrefix + id
	} else if id, err := OrganizationID(owner); err == nil {
		name = namespacePrefix + id
	}
	if name == "" || len(name) > namespaceMax || !legacyOrganization.MatchString("grn:"+name) {
		return "", errorx.New(errorx.KindInvalidArgument,
			"the owner "+owner+" has no namespace name")
	}
	return name, nil
}
