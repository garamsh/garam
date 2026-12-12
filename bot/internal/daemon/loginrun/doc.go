// Package loginrun runs an engine's own device sign-in, and a minimal authenticated call of it, on the
// host in a sandbox of its own, and keeps the login in the engine's folder of --engine-login-dir (bot
// ADR 0068; interface 12 LOGIN-2 to LOGIN-8). It is the production daemon.LoginHarness of codex and
// opencode. It runs no Claude login: a Claude account is a Claude Code configuration folder the
// person signs in to, and the daemon keeps no token (bot ADR 0077).
package loginrun
