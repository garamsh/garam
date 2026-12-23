# ADR 0070: The daemon keeps more than one login of an engine and moves a Bot to the next at a usage limit or a refusal

> Status: accepted; its Claude accounts are kept as folders by ADR 0077, which supersedes decision 8 for Claude (the sign-in session runs `claude auth login` in a new folder, not `claude setup-token`); its decision 3 and the moves of decisions 4 and 5 are replaced by ADR 0114
> Date: 2026-12-12

## Context

- A Codex or opencode subscription has a usage limit that resets after hours or days. A Bot that reaches it fails every task until then, though the owner holds another login that would work (garam#2490).
- The place keeps one login for each engine in the engine login store (ADR 0064): the owner's own, renewed by the daemon alone (ADR 0069). More logins of one engine are the same material and have the same rules: a refresh token only the daemon holds, a copy without it in each workspace, and no credential in any answer.
- The lead decided that account secrets are files of the daemon's account with mode 0600 that never reach the garam server or the desktop app; that a Bot declares an ordered list of accounts, an empty list meaning the place's order; that at a usage limit the daemon rests the account until its reset and retries with the next; that a refused login (401) marks the account expired and tells the owner; and that when none is usable the Bot shows "auth exhausted, resumes HH:MM". A paid API key is a switch of each Bot, off by default.
- Neither engine reports a usage limit through a status the daemon reads: the limit shows in the words of the failed task.

## Decision

1. **An engine's accounts are folders of the daemon.** The engine's own store, `<engine login dir>/<harness>`, is the account `default`. Each further account is a folder `<engine login dir>/accounts/<harness>/<id>/`, laid out as the store is (the login files and the `.account` record) with mode 0700 and files 0600, owned by the daemon's account, bound into no workspace, and renewed by the same code (ADR 0069), which renews each account folder of a harness in turn. The account's label, kind and state are the file `<id>.json` beside the folder, and the place's order is the file `order`; neither holds a credential. An account is identified by the account its tokens name (ADR 0064's reader), so the same login is not added twice; its `id` is a digest of that account.
2. **A workspace is seeded from one account.** The daemon chooses the account when it acquires the Bot's workspace (`EngineAccount`) and gives the provider its id as the workspace's label `garam.sh/engine-account`; the provider seeds the workspace's login copy from that account, with the refresh token emptied as before. An engine that is not kept as accounts is seeded as it was.
3. **A Bot's list and the place's order.** `spec.agent.accounts` of the Bot (declaration release 0.8.0) is an ordered list of account ids, and `spec.agent.paidKeys` allows an account of kind `apiKey`, false unless set. The choice is the first account of the Bot's list that is ready; with no list, the first in the place's order. A listed account the place does not hold is skipped. An account of kind `apiKey` is chosen only where `paidKeys` is true.
4. **A usage limit rests the account.** When a task of a Bot fails, the daemon classifies the last 8 KiB of the failed task's result, per engine (`accounts.Classify`, from the words each engine prints). A pattern matches the shape an engine writes an error in: a line that begins with the engine's own sentence after an error label, or a member of a JSON `error` object. Free text never matches, so a program the task ran that prints "401 Unauthorized", or a Bot that writes about a usage limit, does not rest or expire an account; a bare "too many requests" or `rate_limit_error` is a rate limit and no usage limit, and is not read. A usage limit rests the account the task ran on, the one the Bot used when the task started and not the one it uses when the task ends, until the reset the words name (an epoch, a date, or a duration), and an hour where they name none; a resting account whose time has passed is ready again with no further action. The Bot then runs on the next account: the daemon seeds its running workspaces from it (`SwitchAccount`, through the same placement that writes a renewed access token, ADR 0069) and chooses it for the workspaces it starts. Where the words name a limit of one model ("You've hit your Opus limit"), the account rests for the Bots whose tasks run on that model alone: `spec.agent.workerModel`, else `model`, holds the name. The task that met it may run on the engine's own default, which the daemon cannot name, so the account then rests for the Bots that name no model too. The others go on there.
5. **A refusal expires the account.** A login the engine's provider refused (a 401, or the engine's own words for a refresh token that was used) marks the account expired, which stays until the owner signs it in again (`Replace`), logs an error without a token, shows in the accounts list and the Bot's condition ("auth expired, the account needs a new sign-in"), and moves the Bot to the next account as at a limit.
6. **When none is usable the Bot waits.** A Bot whose engine has no ready account is not available, with reason `AuthExhausted` and message "auth exhausted, resumes <time>" (the first resting account's reset, an RFC 3339 time that the client words), and its workspace is not acquired until one is. The daemon looks again each tick, so the Bot resumes by itself at the reset.
7. **The owner changes them over interface 12.** `GET /accounts/{harness}`, `PUT …/order`, `PUT` and `DELETE …/{id}` (ACCT-1 to ACCT-4, interface 12 release 0.10.0), served to the owner uids as a login is (T-5). `garam-bot engine-login import HARNESS --as-account --label NAME` adds a login folder the owner made as a further account.
8. **A sign-in session can name the account it signs in** (ACCT-5, release 0.11.0). `POST …/logins/{harness}/session` takes `{"account": "new"}` to add a further account or an account's id to sign an expired one in again; the engine's device sign-in, verified as for the engine's own login, hands its login folder to the store (`Add`, or `ReplaceAccount`, which refuses a login of another account), and the engine's own login is not written. A harness keeps one session at a time whichever account it names, so a second one is 409, and a running session holds no lock the accounts API takes, so listing and ordering go on.

Rejected:

- **Retrying the failed task with the next account in the same turn.** It needs the host child to take a task back and run it again, which the host does not do, and an engine may have changed files before it failed. The failed task stays failed; the next task, and a task running in a workspace that was seeded again, use the next account. garam#2644 holds the retry.
- **Accounts as records of the garam server.** The secrets would leave the place, which the lead excluded.
- **Reading the limit from a status.** Neither engine reports one the daemon can read.

## Consequences

- The task that reached a limit is lost; the Bot's next one runs.
- A limit is read from words an engine prints, which a new release may change. A task whose start the daemon did not see (a daemon that restarted while it ran) charges no account. The classifier is fixtured from the wording each engine documents, not from output recorded from a live account; the final verify-on-pc run records a real message of each engine and checks the classifier against it; a message it does not recognise rests nothing, and the Bot's next task fails as the last did.
- Each account's refresh token rotates at each renewal, as the store's does, so an account folder belongs to one daemon.
- The accounts list of a place that keeps no engine login dir is empty and answers 404; the engines run as before.
- The desktop app does not show or change accounts yet; garam#2642 holds it.

## Signs the decision was wrong

- A usage limit that no pattern recognises is common, so Bots fail repeatedly on a resting account.
- An engine's workspace does not read the login the daemon writes over its copy when it switches account until it restarts.
- Owners add accounts of the same person, which share one limit, and the Bot cycles through all of them in an hour.
