# ADR 0080: An organization's decision on a bot it is shown is fetched from the platform by the desktop and stands over the PC's rules, deny winning

> Status: accepted; the later layer ADR 0074 names
> Date: 2026-12-12

Decided for garamsh/garam#2708; the decision is the lead's comment on it (2026-12-12), narrowed to the desktop half once garamsh/garam#2760 (platform ADR-0248) merged.

## Context

- ADR 0074 said later releases put a Bot under an organization, with a policy service between it and its owner, and listed as a sign the decision was wrong that an organization's policy might need to govern what a Bot may do. This is that layer for a Bot's tools, the sites it reaches and the secrets it uses.
- The PC already decides each of them. The owner's grants decide a connector's tools and a secret (`permission.Check`, ADR-0219 decision 12), a secret's own list of sites decides where the hub sends it, and a Bot's declaration holds the hosts its workspace reaches (ADR 0074).
- The only evaluator of an organization's policy is the platform's policy service. Platform ADR-0248 gave it `bot.tool-call`, `bot.site-reach` and `bot.secret-use` with the tool, site or secret as the request's context, and `POST /orgs/{org}/bots/{bot}/permission-checks` asks up to fifty at once, answering allow or deny and never why.
- The organizations a Bot is shown to are the PC's own record: the representative the owner chose or defaulted to, and the Bots published to the organization (ADR-0225). The platform may not hold a declaration of such a Bot, and answers 404 then; a 404 cannot tell a Bot never declared from one removed or an organization named wrongly.

## Decision

1. **The desktop core asks the platform and evaluates nothing.** For a Bot shown to a joined organization it puts the Bot's action and its target to that organization's route as the signed-in person. It re-implements no rule of the organization's policy.
2. **A decision is kept with the time it was fetched, for the account that fetched it.** Each answer is stored on the PC by account, organization, Bot, action and target (`organization_decisions`). Each answer is matched to its question by action and target; a response that misses one, repeats one or holds one not asked is an error that is not kept and denies, and is not read by position. One fetched in the last minute stands without asking again, so a burst of calls is one request and opening or refreshing the Bot's Permissions tab inside that minute asks nothing and shows the kept decisions with the time they were fetched; an older one is asked for again.
3. **Deny wins at the place where the PC's rules stand.** `permission.Check` answers the PC's rule first and then the organizations' decision: an organization's deny turns a PC allow, or a grant the owner could still give, into a deny; an organization's allow changes nothing, so it never lifts a PC deny and never stands for a grant the owner has not given. A Bot shown to several organizations is denied where any of them denies. The sites a secret is sent to are checked the same way, by the host of the request, before any value leaves the PC.
4. **Offline, the last decision stands, up to a maximum age.** Where garam.sh cannot be asked, the decision last fetched for that action and target applies while it is no older than the maximum age, 24 hours unless the PC sets another: `GARAM_DECISION_MAX_AGE`, a Go duration such as `12h`, read when the desktop starts and refused at start where it is not a positive duration. A decision older than that is treated as one never fetched, so the covered action is denied; the maximum age bounds only offline use, since a decision garam.sh can be asked for is asked for again at a minute. Where none was fetched or the one kept is too old, the actions an organization's policy could cover are denied, and the Bot's Permissions tab says so. A PC with nobody signed in is the same case. What is kept is dropped at sign-out and sign-in, when the platform names another account than the one the kept decisions were fetched for, and for an organization when this PC leaves it, so a decision never outlives the account or the membership it was fetched for.
5. **A 404 is a denial, not an absence.** An organization that answers it holds no declaration of the Bot denies every action it could cover, whatever was kept before, and the tab says the organization does not know the Bot. Showing a Bot to an organization is the owner's act on this PC, so unpublishing it from one ends that organization's decision over it; that is intended, since the organization has no claim on a Bot not shown to it.
6. **The Bot's Permissions tab shows it.** For each organization that holds the Bot, the tab lists the connectors, secrets and sites that organization denies, or has not yet decided offline, with the time of the decisions and whether the last ones are in use. Each denial carries one reason text, written by the core, that is shown in the tab and appended to the error the denied call, secret use or site reach is reported with (`call "shell": the organization acme denies this`), so a person meets the same words where the action fails and where the tab explains it. The sites asked are the Bot's declared hosts and the hosts of the secrets it is given. A standing allow of chat, mail or wake is outside this decision: the platform decides it by `iam:message.send`, not by these three actions (garamsh/garam#2764).

## Consequences

- A tool call, a secret use and a secret's request are one request to garam.sh at most once a minute for each target, and none when the Bot is shown to no organization.
- An organization forbids a site or a tool by name in its policy, and a PC that is online sees it within a minute; one that is offline keeps the last answer for as long as it stays offline and no older than the maximum age, past which its Bot is denied what the organization could have decided.
- A Bot's declared egress hosts are enforced by the daemon, which holds no organization decision, so the tab shows an organization's deny of one and the workspace's network is not narrowed (garamsh/garam#2762).

## Signs the decision was wrong

- Organizations need a decision to take effect faster than a minute, which would need the platform to push it.
- The 24-hour maximum age denies a Bot a PC held offline over a long absence, or lets one do for a day what the organization has since forbidden; a PC with other needs sets the age, and one that wants no offline use at all would need a distinct rule.
- A 404 for a Bot an organization has never been told of denies it everything until the platform declares it, which a distinct error for "never declared" would let the tab say apart from "removed".

## Rejected

- **Re-implementing the organization's policy on the PC.** Two evaluators drift, and the PC holds neither the entities nor the policies.
- **Reading a 404 as the organization deciding nothing.** It turns a standing deny into an allow the moment a Bot is removed or the organization is misnamed.
