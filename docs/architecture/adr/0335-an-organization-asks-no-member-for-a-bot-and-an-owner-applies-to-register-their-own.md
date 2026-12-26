# ADR 0335: An organization asks no member for a bot, and an owner applies to register their own

> Status: accepted; amended by
> [ADR-0377](./0377-a-task-is-a-cowork-page-with-an-assignee-that-reaches-their-inbox-by-reference-its-moves-follow-one-rule-in-lib-cowork-and-no-task-wakes-a-bot.md)
> (an application to register is kept in a table of its own, not as an
> ask of ADR-0281);
> decisions 1, 3 and 5 superseded by
> [ADR-0394](./0394-an-organization-keeps-a-seat-for-a-members-bot-that-either-side-may-start-and-both-agree-to-and-every-bot-shows-which-ai-runs-it-and-where.md)
> Date: 2026-12-17

The owner's decision of 2026-12-16 (sauce), recorded on #2794. It
supersedes
[ADR-0257](./0257-an-organization-asks-a-member-to-create-a-bot-and-an-acceptance-creates-it-as-the-organizations-own-agent.md)
and
[ADR-0315](./0315-a-members-acceptance-of-a-bot-request-approves-their-pc-as-its-host-and-leaving-the-organization-revokes-it.md)
in full, and in part
[ADR-0251](./0251-a-registered-personal-bot-is-a-soul-its-owner-hands-an-organization-by-a-handshake-and-nothing-else-of-it-crosses.md)
(decision 3's `invited` state, decision 13, and the `cluster` run
place),
[ADR-0325](./0325-garam-sh-offers-no-bot-cluster-in-the-first-release-and-an-organization-runs-its-bots-on-a-cluster-it-registers-and-operates.md)
decision 2,
[ADR-0323](./0323-a-personal-bot-runs-only-on-its-owners-pc-and-servers-and-clusters-hold-an-organizations-things-alone.md)
decision 3,
[ADR-0328](./0328-garam-ships-no-standalone-host-and-a-pc-hosts-a-bot-only-through-a-members-enrollment.md)
decisions 2 and 3, and the request and invitation parts of
[ADR-0271](./0271-admin-holds-an-overview-members-bots-and-requests-and-people-is-a-directory-of-the-organizations-people-and-bots.md)
and
[ADR-0273](./0273-the-desktops-admin-reads-and-decides-an-organizations-bot-requests-access-log-and-invitations-and-its-bots-detail-embeds-the-registered-bots-screen.md).

## Context

- **Two ways in made one bot two things.** A bot on a PC reached an
  organization either by its owner's application (ADR-0251) or by the
  organization's request to a member, which made it the organization's
  own agent hosted on that member's PC (ADR-0257, ADR-0315), or by an
  invitation the member answered. The second and third ways needed a
  member-hosted supervisor, a PC enrollment the server approved, a
  `runsOn` choice and an `invited` state, all for bots that ADR-0323
  says run only on their owner's PC anyway.
- **An organization's own bots have their place.** Since ADR-0325 an
  organization runs its own bots on a cluster it registers (#2996). A
  PC is not that place (ADR-0331).

## Decision

1. **Only the owner offers a bot.** A bot on a PC is created by its
   owner, who applies to register it with an organization they joined
   (`requestBotRegistration`), and an administrator approves or
   declines the application. An organization asks no member to create
   a bot and invites no member to register one. There is no other
   path, under any name, for an organization's bot on a PC.
2. **Removed from the specification, with no alias:** the
   organization's and the member's `bot-creation-requests` routes
   (withdraw, accept, refuse, host and its isolation),
   `inviteBotRegistration`, `answerBotInvitation`, the registration's
   `invited` state, `startedBy`, `runsOn` and `setBotRunsOn`,
   `approveBotEnrollment` and the machine API's standalone enrollment
   (`enrollStandaloneBot`). The SDKs and the CLI are regenerated.
3. **A registration is `requested`, `active` or `ended`,** and it runs
   on its owner's PC. Its isolation is the only thing about its place
   that changes while it is active.
4. **The desktop hosts no organization's bot.** Its hosted-bot
   supervisor, its request and invitation screens and their store go;
   a desktop migration drops `hosted_bots`, the invited rows and the
   `started_by` column.
5. **An assistant may ask the owner to apply, and only the owner
   sends.** The hub tool `apply_to_register` keeps an owner ask
   (ADR-0281) that shows the bot's SOUL, the organization and the name.
   The application is sent through `RegisteredBotService.Request` only
   when the owner chooses `register` on that ask; a bot cannot offer
   that choice through `ask_owner`. The tool is served to the owner's
   own bots alone, never to a registered bot.
6. **The server drops the request side.** garam-server removes the bot
   creation requests, the member-hosted supervisor, the registration's
   invitation, `approveAgentEnrollment` and `enrollStandaloneAgent`,
   and a new migration drops what its migrations 000112 and 000140
   created, the `invited` state and the `runs_on` column. That lands
   after this specification.

## Consequences

- An administrator's Requests view holds owners' applications only.
- What a supervisor or an enrollment already approved stays readable
  and revocable through the routes ADR-0328 kept; removing those is its
  own decision (#3062).
- A bot that runs on a member's PC is always the member's own; an
  organization that wants its own bot registers a cluster (#2996).
