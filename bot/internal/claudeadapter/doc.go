// Package claudeadapter is the claude-code adapter of the agent interface, v1alpha1
// (api/agent/v1alpha1): an HTTP server that runs the Claude Code CLI in a workspace, one `claude -p`
// per task, and reports what it did as events.
//
// The harness is given the egress gateway's LLM listener and tool servers by the session, with a key
// file for the one and a token file for each other, which the interface wants read again for every
// request. Claude Code reads a credential once or
// on a timer, so each of them is a loopback proxy of internal/harnessproxy's: the harness is
// pointed at the proxy, which reads the file for each request and sets the Authorization header.
// The harness is given no credential of its own.
//
// A session with model.userLogin has no egress gateway's listener: the harness runs with the user's own home and
// configuration directory, where their login is, and is given no model credential or endpoint.
// That folder is the user's, which the Bot never writes (bot ADR 0099 decision 3).
//
// The run reads no settings source (garam#3004), so neither that folder nor the gateway's
// CLAUDE_CONFIG_DIR is read for a home's config files. On either path they are written in a folder
// of the Bot's own under the workspace, emptied at each task's start, and reach the harness by the
// run's arguments (garam#3044, garam#3136): the home's settings.json is the base of the Bot's
// settings file, under the Bot's rules; its skills, agents and commands are the plugin --plugin-dir
// loads for the run alone; and its CLAUDE.md is in the prompt.
//
// The limits on the harness are process-only (garam#3004): they are the arguments of the one
// `claude -p` and the environment of that process alone, and the files they name are the Bot's own.
// No managed settings, no file in the user's home, and no environment variable of the adapter or of
// the machine carries a limit, so a limit binds the processes garam spawned for one Bot and binds
// no one else's. An argument added to a run is re-examined against this: it confines the process it
// is given to, or it does not belong here.
package claudeadapter
