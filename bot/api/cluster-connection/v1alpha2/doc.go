// Package v1alpha2 is version v1alpha2 of interface 4, the protocol between garam's connection service
// and the connector a user's cluster runs: v1alpha1, unchanged at its own paths, and the live channel
// the connector opens to garam for the calls a person makes on a bot's workspace (root ADR-0338).
// README.md beside this file is the normative specification. This package holds the channel's paths,
// its calls and problems, and the server's end of the channel; the connector holds the client's.
package v1alpha2

// SpecRelease is the release of v1alpha2's specification this package states.
const SpecRelease = "0.2.0"
