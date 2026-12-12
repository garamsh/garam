# ADR 0080: An organization's decision on a bot it is shown is fetched from the platform by the desktop and stands over the PC's rules, deny winning

> Status: accepted; the later layer ADR 0074 names
> Date: 2026-12-12

Decided for garamsh/garam#2708; the decision is the lead's comment on it (2026-12-12), narrowed to the desktop half once garamsh/garam#2760 (platform ADR-0248) merged.

## Context

- ADR 0074 said later releases put a Bot under an organization, with a policy service between it and its owner, and listed as a sign the decision was wrong that an organization's policy might need to govern what a Bot may do. This is that layer for a Bot's tools, the sites it reaches and the secrets it uses.
- The PC already decides each of them. The owner's grants decide a connector's tools and a secret (`permission.Check`, ADR-0219 decision 12), a secret's own list of sites decides where the hub sends it, and a Bot's declaration holds the hosts its workspace reaches (ADR 0074).
- The only evaluator of an organization's policy is the platform's policy service. Platform ADR-0248 gave it `bot.tool-call`, `bot.site-reach` and `bot.secret-use` with the tool, site or secret as the request's context, and `POST /orgs/{org}/bots/{bot}/permission-checks` asks up to fifty at once, answering allow or deny and never why.
- Garam does not yet know a joined PC's Bot except by what the PC shows it: the representative the owner chose or defaulted to, and the Bots published to the organization (ADR-0225).

## Decision

1. **The desktop core asks the platform and evaluates nothing.** For a Bot shown to a joined organization it puts the Bot's action and its target to that organization's route as the signed-in person. It re-implements no rule of the organization's policy.
2. **A decision is kept with the time it was fetched.** Each answer is stored on the PC by organization, Bot, action and target (`organization_decisions`). One fetched in the last minute stands without asking again, so a burst of calls is one request; an older one is asked for again.
3. **Deny wins at the place where the PC's rules stand.** `permission.Check` answers the PC's rule first and then the organizations' decision: an organization's deny turns a PC allow, or a grant the owner could still give, into a deny; an organization's allow changes nothing, so it never lifts a PC deny and never stands for a grant the owner has not given. A Bot shown to several organizations is denied where any of them denies. The sites a secret is sent to are checked the same way, by the host of the request, before any value leaves the PC.
4. **Offline, the last decision stands.** Where garam.sh cannot be asked, the decision last fetched for that action and target applies. Where none was fetched, the actions an organization's policy could cover are denied with the reason, and the Bot's Permissions tab says so. A PC with nobody signed in is the same case.
5. **An organization that holds no declaration of the Bot decides nothing.** The route's 404 for a Bot the organization does not know is not a decision: the organization covers nothing of that Bot, and only the PC's rules apply. This keeps a Bot shown to an organization that garam cannot yet name from being denied everything.
6. **The Bot's Permissions tab shows it.** For each organization that holds the Bot, the tab lists the connectors, secrets and sites that organization denies, or has not yet decided offline, with the time of the decisions and whether the last ones are in use. The sites asked are the Bot's declared hosts and the hosts of the secrets it is given. A standing allow of chat, mail or wake is outside this decision: the platform decides it by `iam:message.send`, not by these three actions.

## Consequences

- A tool call, a secret use and a secret's request are one request to garam.sh at most once a minute for each target, and none when the Bot is shown to no organization.
- An organization forbids a site or a tool by name in its policy, and a PC that is online sees it within a minute; one that is offline keeps the last answer for as long as it stays offline.
- A Bot's declared egress hosts are enforced by the daemon, which holds no organization decision, so the tab shows an organization's deny of one and the workspace's network is not narrowed (garamsh/garam#2762).

## Signs the decision was wrong

- Organizations need a decision to take effect faster than a minute, which would need the platform to push it.
- The last decision kept offline lets a Bot do for long what the organization has since forbidden, which a bound on its age would answer.
- The platform comes to name every PC Bot it is shown, which would make decision 5's 404 an error and not an absence.

## Rejected

- **Re-implementing the organization's policy on the PC.** Two evaluators drift, and the PC holds neither the entities nor the policies.
- **Denying everything while offline with a decision never fetched, for every Bot of an organization, including a Bot the organization does not hold.** It would stop a Bot the organization has no say over.
