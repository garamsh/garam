# ADR 0137: Claude Code signs in to a Claude Console account without an API key, by the request its own SDK sends

> Status: accepted
> Date: 2026-12-27

It adds a second kind of login to [ADR 0109](./0109-an-engine-account-has-one-login-folder-on-the-pc-and-each-bot-an-engine-folder-of-its-own.md)'s login folders, and one exception to its decision 1.

## Context

- A person whose Claude Code runs on a Claude Console account, billed as the API's use is, had no sign-in in garam: ADR 0109 runs `claude auth login`, which is the subscription's.
- `claude auth login --console` (2.1.358) always makes an API key, one without an end, and keeps it where every Bot on the account reads it.
- Claude Code also signs in to a Console account without one. It then keeps a login that ends and is renewed, [a profile](https://code.claude.com/docs/en/authentication#anthropic-profiles-and-federation-credentials) of the folder `ANTHROPIC_CONFIG_DIR` names. Its `/login` offers it, and so does the control request `claude_authenticate` with `consoleProfile`, over the same stream the Agent SDK uses. The request is in no documentation.
- Measured with 2.1.354 and 2.1.358 in garam's sandbox, against a stand-in for the provider that takes each renewal token once: four workspaces on one such login renew it once each time it ends, under the folder `credentials.lock` beside it. `claude auth status` repeats of such a login what its file says and asks the provider nothing.

## Decision

1. **The sign-in is Claude Code's own, asked for by that request.** A session started with `method` `console` (interface 12 LOGIN-13) runs Claude Code in the sandbox and the new folder of ADR 0109 decisions 7 and 8, sends it no message, and hands it the code the person pasted. The answer to the request repeats `consoleProfile`; where it does not, that Claude Code would make a key, so the session fails with the reason `unsupported` before the person is shown an address, and the app says that this sign-in cannot be used now. garam never runs `--console` and falls back to no API key.
2. **The login folder says which kind of login it holds.** One with `credentials/default.json` is a Console login, and any other is the usual one. A sign-in replaces the folder whole, so an account changes its kind by a sign-in and holds one at a time. A Bot that puts a login of the other kind there changes the login file, which the guard then asks about (decision 14 of ADR 0109).
3. **Claude Code's configuration beside that login is garam's.** `configs/` is shown read-only over whatever a Bot left there, since it names the address a login is renewed at.
4. **The provider is asked whose the login is, with its access token alone.** Claude Code renews the login where it has to. The script that runs in the sandbox of the question then writes the access token, without the renewal token, as a login of the usual kind in a folder of that sandbox, and has Claude Code ask the provider of it as ADR 0109 decision 14 says. The folder ends with the sandbox. This is the exception to "garam copies and reads no login file": the daemon itself still reads none, and what the script prints is Claude Code's answer. The script also says a digest of the file it read. A file that two readers could read two tokens from has no answer, so no Bot is given work on it.
5. **A renewal is told by the lock.** Claude Code renews this login at `api.anthropic.com`, which it also works with, so a connection there counts as a renewal (ADR 0109 decision 22) only while `credentials.lock` is there.
6. **A Bot on a Console login is one on a login, not on an API key.** Its `authKind` is `subscription`, and the account's plan is one that others may share, so all that is refused or asked on that ground is as with a subscription.
7. **No Bot goes from or to a Console account by itself.** Its use is billed, so only the person has Bots run there: at a usage limit a Bot goes on from one subscription to another alone ([ADR 0114](./0114-the-bots-of-an-engine-run-on-the-account-the-person-has-in-use-and-go-on-with-another-only-where-they-allow-it.md) decision 5), and where the person removes the account in use, the Bots go on with no Console account. A Bot whose own list has not the account in use passes over a Console account in it, but where the list names nothing else. Where none is in use, a sign-in to a Console account chooses it. The daemon keeps with each account which kind the person signed in with, and shows it (interface 12 ACCT-1). In a record from before that it is filled in once, by decision 2's file.
8. **A login whose owner the provider does not name is used as long as its file is what the sign-in left.** The provider may answer that it does not say whose a Console token is. A login the person signed in to a moment ago, on which no Bot has run, is then kept as one of an unknown owner, with a keyed digest of its file in the owner's place. It is good while the file has that digest. Where the provider names the owner later, of the same file, that owner takes the digest's place.
9. **Where the use and the check disagree, the check wins.** Of such a login a file that changed needs a new sign-in: a renewal and another person's login put there by a Bot cannot be told apart. So does one on which the provider refused a task, since it does not say that the login is good. One of which the provider named the owner before is refused, or waits for an answer, as ADR 0109 decision 14 has it.

## Consequences

- A session without `method` is the usual sign-in, so a client gives it again when the person signs in to the account again.
- While the provider names no owner of a Console login, the person signs in anew each time it was renewed, which is each time its access token ends.
- An older daemon does not know this login: after a return to one, the person signs in again.
- The request is in no documentation, so a Claude Code may rename it, change it or drop it without a word. It then has no Console sign-in in garam until this is changed, and logins that are there go on. `TestEngines_AConsoleSignInKeepsALoginAndMakesNoKey` signs in with the real program and fails then. It is part of `make test-login-engine`, which `bot-ci` runs on the version the Makefile pins and a new version is taken there first.
- An organization that lets its members make API keys only, or that signs in through a cloud provider, is not served by this.
- That the provider answers the question of decision 4 for a Console account's token was shown with the stand-in alone, for want of a Console account to test with. Where it does not, decisions 8 and 9 hold.
- A usage limit in windows is not known of such an account, so none is shown.
