// Package claudeadapter is the claude-code adapter of the agent interface, v1alpha1
// (api/agent/v1alpha1): an HTTP server that runs the Claude Code CLI in a workspace, one `claude -p`
// per task, and reports what it did as events.
//
// The harness is given a model gateway and tool servers by the session, and a token file for each,
// which the interface wants read again for every request. Claude Code reads a credential once or
// on a timer, so each of them is a loopback proxy of internal/harnessproxy's: the harness is
// pointed at the proxy, which reads the file for each request and sets the Authorization header.
// The harness is given no credential of its own.
//
// A session with model.userLogin has no model gateway: the harness runs with the user's own home and
// configuration directory, where their login is, and is given no model credential or endpoint.
//
// # Limits are the process's alone
//
// What a Bot's harness may do is set on the one process the adapter starts, by its arguments and by
// files of the session's own that those arguments name, and nowhere else (bot ADR 0101, garam#3004).
// On a PC the same Claude Code is the person's own, run by them beside the Bot, so a limit put
// anywhere shared would change their Claude Code too, and a setting of theirs would reach the Bot.
// The adapter therefore writes no managed settings (/etc/claude-code), nothing in the user's
// configuration folder or ~/.claude, and sets no variable but in the harness's own environment.
//
//   - --restricted, with --setting-sources "": no settings file of the user, of the project in the
//     working folder or of its local override is read, so a hook, plugin or permission rule the
//     person or the repository wrote does not run in the Bot. --restricted also confines the file
//     tools to the working folder and the folders --add-dir names (claude --help, 2.1.329 and
//     2.1.348).
//   - --tools names the built-in tools the Bot is given, Bash among them since --restricted drops
//     it otherwise; --disallowedTools takes web reading away.
//   - --settings names the Bot's own settings file in the session's folder: the home's settings.json
//     where the Bot's definition names one, with the adapter's allow rules for those tools and the
//     session's tool servers, and its deny rules for the user's Claude folder, over it. The harness
//     runs in dontAsk mode, which --restricted takes in place of bypassPermissions, so what no rule
//     allows is refused rather than asked.
//   - --strict-mcp-config with --mcp-config: the session's tool servers alone.
//   - A home's skills, agents and commands are given as a plugin of the session's folder
//     (--plugin-dir), and its CLAUDE.md is appended to the system prompt, since the harness reads
//     neither from its configuration folder under these limits.
//
// The CLAUDE.md files of the working folder and of the user are not read either. Each argument the
// adapter adds is held to this: it is the process's, or names a file of the session's.
package claudeadapter
