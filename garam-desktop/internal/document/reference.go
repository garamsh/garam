package document

import "strings"

// A body refers to a node and mentions a person or a bot as markdown
// links, so a bot reads them as text (ADR-0298):
// `[name](node:<id>)` links the node <id>, and `[@name](person:<id>)`
// mentions <id>, a participant of this PC's hub as the organization's
// Cowork names a GRN. The rules are the platform's, copied as the node
// rules are (ADR-0290). The editors' `#` and `@` chips are written so.

// LinkTarget is what a link to the node id is written to, which a
// search for the node's backlinks looks for.
func LinkTarget(id string) string { return "(node:" + id + ")" }

// linkText is a name as a link's text: what would end the text or the
// line is left out.
var linkText = strings.NewReplacer("[", "", "]", "", "\n", " ", "\r", "")

// LinkTo is the markdown that links the node id named name.
func LinkTo(name, id string) string { return "[" + linkText.Replace(name) + "]" + LinkTarget(id) }
