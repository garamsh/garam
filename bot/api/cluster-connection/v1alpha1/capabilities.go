package v1alpha1

import (
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// AnnotationCapabilities is the RuntimeClass annotation a cluster's sandbox implementation announces its
// capabilities in (garamsh/sandbox-capabilities, capabilities.md §Announcement).
const AnnotationCapabilities = "sandbox.garam.sh/capabilities"

// MaxCapabilitiesPerReport is REP-16's bound on the entries of a report's capabilities.
const MaxCapabilitiesPerReport = 100

// capabilityName is the form of a capability's name: lower-case kebab-case.
var capabilityName = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)

// capabilityVersion is the form of a version after its v: a whole number from 1, with no leading zero.
var capabilityVersion = regexp.MustCompile(`^[1-9][0-9]*$`)

// Capability is one entry <name>/v<Version> of an announcement.
type Capability struct {
	Name    string
	Version int
}

// String is the entry as an announcement and a report write it.
func (c Capability) String() string { return c.Name + "/v" + strconv.Itoa(c.Version) }

// known is what garam understands of each capability it names: the versions of garamsh/sandbox-capabilities
// v1.0.0-rc.1, and multi-container of rc.2. A capability or a version not here is not turned on.
var known = map[string][]int{
	"node-api":         {1},
	"suspend-memory":   {1},
	"snapshot":         {1},
	"template-restore": {1},
	"node-wake":        {1},
	"plugins":          {1},
	"display":          {1},
	"grow-disk":        {1},
	"egress":           {1},
	"trust-policy":     {1},
	// multi-container: a workspace Pod holds several containers, and the node API takes a container
	// to act in (the node API's `container` query).
	"multi-container": {1},
}

// ParseCapability reads one entry of the form <name>/v<N>, which an announcement and a report carry. It
// answers false for an entry of any other form.
func ParseCapability(entry string) (Capability, bool) {
	name, version, ok := strings.Cut(entry, "/v")
	if !ok || !capabilityName.MatchString(name) || !capabilityVersion.MatchString(version) {
		return Capability{}, false
	}
	n, err := strconv.Atoi(version)
	if err != nil {
		return Capability{}, false
	}
	return Capability{Name: name, Version: n}, true
}

// ParseCapabilities reads an announcement: a comma-separated list of entries, space around an entry
// ignored. It leaves out an entry that is not of the form and an entry it has already read; an empty
// announcement is none. It reads every name, known to garam or not, so that a report carries what the
// cluster announced.
func ParseCapabilities(announcement string) []Capability {
	var out []Capability
	for entry := range strings.SplitSeq(announcement, ",") {
		c, ok := ParseCapability(strings.TrimSpace(entry))
		if ok && !slices.Contains(out, c) {
			out = append(out, c)
		}
	}
	return out
}

// Enabled answers, for each capability garam knows that the announcement holds, the highest version of it
// that garam also knows. A name garam does not know, and a name announced only at versions it does not
// know, are not in the answer: garam turns on nothing it cannot read.
func Enabled(announced []Capability) map[string]int {
	enabled := make(map[string]int)
	for _, c := range announced {
		if slices.Contains(known[c.Name], c.Version) && c.Version > enabled[c.Name] {
			enabled[c.Name] = c.Version
		}
	}
	return enabled
}

// ErrCapabilities is a report's capabilities a server refuses with 400 invalid_request (REP-16).
var ErrCapabilities = errors.New("REP-16: capabilities holds an entry that does not check")

// CheckCapabilities answers ErrCapabilities for more than MaxCapabilitiesPerReport entries, or an entry
// that is not of the form <name>/v<N> or repeats another.
func CheckCapabilities(entries []string) error {
	if len(entries) > MaxCapabilitiesPerReport {
		return ErrCapabilities
	}
	seen := make(map[string]bool, len(entries))
	for _, entry := range entries {
		if _, ok := ParseCapability(entry); !ok || seen[entry] {
			return ErrCapabilities
		}
		seen[entry] = true
	}
	return nil
}

// CapabilityEntries writes capabilities as a report carries them.
func CapabilityEntries(capabilities []Capability) []string {
	out := make([]string, 0, len(capabilities))
	for _, c := range capabilities {
		out = append(out, c.String())
	}
	return out
}
