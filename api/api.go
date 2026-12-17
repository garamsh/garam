// Package api carries garam's API specifications and the test vectors
// both sides of an API rule are held to (ADR-0334). The files are the
// sources: the clients in this repository generate from them in place,
// and garam-server, which serves them, takes this module by version and
// reads the same bytes through the variables below rather than keeping
// a copy.
package api

import _ "embed"

// OpenAPI is the browser API's specification, openapi.yaml: what the
// console, the CLI and the desktop app call.
//
//go:embed openapi.yaml
var OpenAPI []byte

// Machine is the machine API's specification, machine.yaml: what a
// bot, a connector or an operator calls with a machine credential.
//
//go:embed machine.yaml
var Machine []byte

// ReturnPathVectors is return-path-vectors.json, the cases the Go rule
// and the TypeScript rule (lib/platform-sdk-ts/src/return-path.ts) of
// which return paths a sign-in hands back to are both tested against.
//
//go:embed return-path-vectors.json
var ReturnPathVectors []byte
