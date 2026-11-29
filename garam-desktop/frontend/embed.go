// Package frontend holds the built web front end the app serves in its
// window. dist/ is what `pnpm build` writes; only its .gitkeep is
// tracked, so the package compiles before the front end is built and
// the window is empty until it is.
package frontend

import "embed"

// Dist is the built front end, rooted at dist/.
//
//go:embed all:dist
var Dist embed.FS
