# ADR 0112: How much of an engine account's usage limits is used is what its engine says of it

> Status: accepted
> Date: 2026-12-23

It adds to ADR 0070, which has a limit's failure rest an account, and keeps ADR 0097: garam reads no login.

## Context

- A person with several accounts of an engine wants to see how much of each one's five-hour, weekly and monthly limits is used. Until now the daemon learned of a limit only once a task failed, from the words of the failure, and Claude Code 2.1.354's "You've hit your 5-hour limit · resets 7:10pm (Asia/Seoul)" was in none of the forms it knew.
- Claude Code writes a line `rate_limit_event` in its stream when its provider's answer says how the account stands: the limit it warns of or was refused over, and, in `unifiedWindows`, the five-hour and the weekly limit with the part used, from 0 to 1, and when each begins anew. The shape was read from release 2.1.354 against a stand-in of its provider. No real account's line has been read.
- The provider has an address that answers the same for a login's token. Asking there would have garam take the token out of the engine's login.
- Codex 0.179.0's app server answers `account/rateLimits/read` with the part used of each limit, how many minutes it counts over and when it begins anew. Codex asks its provider with its own login, no model is called. Against a stand-in of its provider the question renewed no login, but where the renewal for the question before it had failed in passing: Codex then answers whose the login is all the same, and renews it for this one. The daemon asks the same app server whose the login is (ADR 0109 decision 14). No real account has been asked.

## Decision

1. **The engine's own words are the one source.** Claude Code says them during a Bot's task: the claude-code adapter passes on what the line says as interface 2's event `usage`, the Bot's host reports it as interface 9's `usage` of the task, and the daemon keeps it with the account the task started on and answers it over interface 12. None of them reads a login or asks a provider. Codex is asked, in the run that says whose the login is and after that answer, so as often as that is asked and never more. It is asked for once in a check, however often the check asks whose the login is. A Bot that waits for that waits ten seconds at most for the usage too, and goes on without it. Codex is not ended while it renews the login, so where it does the wait goes on until that is over, 40 seconds more at most (ADR 0109 decision 22). Usage that Codex says is of another workspace than the login's is left out.
2. **Each limit stands by itself,** named by its window, with the part used, whether it was reached, when it begins anew and when the engine said so. A limit the engine did not name stays as it was last said; one whose window has ended is not answered, and is not answered as 0. Only the three known windows are kept: five hours, seven days and thirty days, each by the length the engine says it counts over. Codex 0.179.0 says thirty days for a free account.
3. **A limit of one model alone is not reported as usage,** since the account's other models go on. A failure whose words name such a limit rests the account for the Bots on that model alone (ADR 0070 decision 4).
4. **A refusal the engine reported is surer than the words of the failure.** A task that fails while its account is refused rests the account until the time the engine named, whatever the failure says, except where it says the login was refused.
5. **A report is a Bot's word.** A workspace could make one up, so it decides no more than the words of a failure already did: it rests the account the Bot's own task ran on, only once that task failed, and no longer than the window reached is long: five hours, seven days or thirty, and seven days where the words do not say which, but thirty for Codex, whose words name a reset and no window. What is shown of a limit ends then too, whatever reset was named.
6. **A sign-in drops what was known and ends the account's rest,** and a task that began before it adds nothing and rests nothing, since the login may be another provider account's. That holds with login folders and without.

## Consequences

- A Claude account no Bot has run on shows nothing, and one the person uses elsewhere shows what it was when a Bot last ran on it, with the time it was said.
- A release of Claude Code may change the line. A member that is gone is absent and not guessed, and the words of a failure still rest the account.
- A Codex account shows its usage once it is signed in, without a task, as old as the last question of whose it is. A task of Codex reports none.
- The engines behind the ACP adapter report nothing by this.
