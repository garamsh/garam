// Package loginrun runs Claude Code's own sign-in, `claude auth login`, into the folder of a further
// Claude account on the host (bot ADR 0077); Claude Code writes the login and the daemon keeps no
// token. Another engine's login is the PC's own folder, which the engine renews itself in the host
// sandbox (bot ADR 0099), so nothing here signs another engine in or keeps its login.
package loginrun
