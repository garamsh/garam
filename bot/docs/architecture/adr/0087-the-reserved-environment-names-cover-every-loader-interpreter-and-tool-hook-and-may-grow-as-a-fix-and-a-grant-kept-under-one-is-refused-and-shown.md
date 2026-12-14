# ADR 0087: The reserved environment names cover every loader, interpreter and tool hook and may grow as a fix, and a grant kept under one is refused and shown

> Status: accepted
> Date: 2026-12-14

Decided for garamsh/garam#2601, the follow-up of the security review of garamsh/garam#2584, after ADR 0066.

## Context

- ADR 0066 gives a task the variables its owner granted, and interface 2's ENV-1 reserves the names an owner's grant can neither set nor redirect (`ReservedEnvironmentName`). The list held the harness's own prefixes, the proxies and eleven loader and shell names.
- More variables load code into, or redirect, what a harness runs: the loader's `LD_AUDIT` and macOS's `DYLD_*`, Python's `PYTHONPATH` and `PYTHONSTARTUP`, git's `GIT_SSH_COMMAND`, `GIT_CONFIG_*` and `GIT_EXEC_PATH`, Perl's `PERL5OPT`, Ruby's `RUBYOPT`, the JVM's `JAVA_TOOL_OPTIONS`, glibc's `GCONV_PATH`, the shell's `SHELLOPTS` and `PS4`, the programs a tool runs (`EDITOR`, `PAGER`), where it reads its configuration (`XDG_CONFIG_HOME`, npm's `npm_config_*`) and whom it trusts (`SSL_CERT_FILE`, `NODE_EXTRA_CA_CERTS`).
- Interface 2's versioning asks a new version to tighten a rule of `check.go`. A reserved name is a boundary, not a shape a caller relies on: the one caller that gives an environment, garam's desktop, already refuses a reserved name when the grant is made.
- A grant the desktop kept before a name was reserved reaches the adapter, which refuses the task 400 `invalid`, so every message to that bot ended refused and the desktop showed no reason.

## Decision

1. **The list covers families, not instances.** ENV-1 reserves the prefixes `LD_`, `DYLD_`, `GIT_`, `PYTHON`, `npm_config_` and `NPM_CONFIG_` beside the harness's own, and the names `NODE_PATH`, `SHELLOPTS`, `BASHOPTS`, `PS4`, `PROMPT_COMMAND`, `IFS`, `GCONV_PATH`, `GLIBC_TUNABLES`, `PERL5OPT`, `PERL5LIB`, `PERLLIB`, `PERL5DB`, `RUBYOPT`, `RUBYLIB`, `JAVA_TOOL_OPTIONS`, `_JAVA_OPTIONS`, `JDK_JAVA_OPTIONS`, `CLASSPATH`, `EDITOR`, `VISUAL`, `PAGER`, `XDG_CONFIG_HOME`, `SSH_AUTH_SOCK`, `SSL_CERT_FILE`, `SSL_CERT_DIR`, `NODE_EXTRA_CA_CERTS`, `REQUESTS_CA_BUNDLE` and `CURL_CA_BUNDLE` beside the earlier ones. A prefix is taken where a tool reads a family of variables, so a hook it adds later is reserved already; a name is taken where the family also holds variables a bot's code names for itself.
2. **The list may grow in a release, as a fix.** ENV-1 says so. Adding a name is not a new version: what it refuses is a grant that could redirect the harness, which no caller is meant to rely on.
3. **A grant kept under a name reserved since is refused, named and shown.** The desktop's secrets answer it `refused` in the list, and its environment of the bot answers `ErrEnvRefused` naming each such variable and no value, which ends the message refused. The Secrets page shows the use with the reason, and the owner renames the variable (giving the secret again under another name) or takes the secret back.
4. **An adapter's own variable wins over a task's of the same name, and a test holds it.** The claude-code and ACP adapters put a task's variables first and their own after, as ADR 0066 decided; each adapter's internal test starts the environment through `exec.Cmd` and asserts the adapter's value is the one a process gets, since ENV-1 keeps such a task from arriving over the interface.
5. **The desktop's secrets build only with the reserved names.** `secret.NewService` answers an error for none, rather than a Service that fails at the first variable it checks.

## Consequences

- A bot whose code read one of the newly reserved names, given it by an owner, gets no message until the owner renames it; the page says why. The bot's code reads the new name.
- The list is longer, and every adapter that checks a task with `CheckEnvironment` refuses the new names at once, with no change of its own.
- A message to such a bot ends refused, as it did, with the variable named in the hub's log and the grant shown on the Secrets page.

## Rejected

- **Give the message without the refused variable.** The bot's code counts on it, so it would fail in a way the owner does not see; refusing names the cause.
- **Rename the variable for the owner.** The bot's code reads a name the owner chose; only the owner knows the new one.
- **A new version of interface 2 for the longer list.** Callers would keep giving the old, wider set until they moved, which keeps the hole the list closes.
- **An allow-list of names.** It would refuse the ordinary names a bot's code uses for its keys, which the owner chooses.

## Signs the decision was wrong

Owners hit the refusal often for a name that is no hook, or a harness's tool turns out to read a family the prefixes miss and the list has to grow again soon after.
