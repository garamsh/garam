// Package screen is the daemon's `screen` MCP server, version 1: the tools a Bot works a screen
// target through (bot ADR 0106, garam ADR 0366). A Target is one screen the daemon holds the raw
// endpoint of, and the engine holds none: the tools here are all it reaches. The browser target is
// driven over the DevTools pipe of a hostworkspace browser sandbox.
package screen
