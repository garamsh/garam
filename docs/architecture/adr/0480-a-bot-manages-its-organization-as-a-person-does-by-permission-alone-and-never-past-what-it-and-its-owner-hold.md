# ADR 0480: A bot manages its organization as a person does, by permission alone, and never past what it and its owner hold

> Status: accepted, not built; supersedes
> [ADR-0478](./0478-a-bot-reads-its-organizations-people-roles-and-teams-only-in-a-turn-its-owner-typed-at-that-pc-and-a-change-takes-the-owners-press.md)
> whole, and in part
> [ADR-0476](./0476-the-web-keeps-the-console-alone-of-its-screens-for-work-and-an-organization-is-managed-there-alone.md)
> (decision 8),
> [ADR-0123](./0123-an-agent-calls-the-browser-api-and-the-cli-as-itself-authorized-by-its-own-policies.md)
> (decisions 1, 3, 4 and 6, for what manages an organization) and
> [ADR-0429](./0429-an-organizations-skill-is-a-cowork-page-whose-text-reaches-its-bots-only-as-an-administrator-applied-it-and-a-seats-bot-only-as-its-owner-accepted-it.md)
> (decisions 3 and 5, that no bot applies or switches a skill);
> decision 5 amended by
> [ADR-0482](./0482-a-bot-may-have-an-address-on-its-organizations-own-email-domain-what-comes-to-it-is-outside-words-and-what-it-sends-goes-at-once-or-by-a-persons-press.md)
> (what of a bot's email is a person's alone) and
> [ADR-0484](./0484-an-owner-downloads-what-the-company-made-together-after-signing-in-again-and-garams-staff-read-only-what-a-company-allowed-for-a-few-days.md)
> (downloading the company's data and letting garam's staff read are the
> owner's own acts);
> garam-server's part is its ADR-0473; decision 17 reaches further, for
> what starts by itself, by
> [ADR-0481](./0481-work-given-inside-an-organization-starts-its-bot-with-the-bots-own-tools-as-far-as-who-asked-may-and-outside-words-stay-restricted.md);
> decision 18 amended by
> [ADR-0528](./0528-a-bot-applying-a-skill-in-a-turn-that-read-outside-words-waits-for-a-persons-press.md)
> (a skill applied in a turn that read outside words waits for a press)
> Date: 2026-12-28

The owner (sauce) decided on 2026-12-28: "I mean to allow a bot that has
the right. That is, the bot will stand where a person stands." This
replaces a person's press on each change, which ADR-0476 and ADR-0478
rested on. What follows from it: a bot is named in a rule as a person
is, what is permitted is done without asking, a new bot manages nothing,
a bot does no more than its owner may, a guardrail wins, nobody gives
what they do not hold, and only the owner, a person, deletes the
organization or hands it over. The owner's side then answered four
questions this raised: an organization's bot does what the person who
asked it may do (decision 17), rights can be given narrowly in place of
a new confirmation (18), a bound of 30 an hour (19), and when a
cluster's bots are opened (20).

"What manages an organization" is what the garam console shows of it
(ADR-0476 decision 5). An operation is named by its `operationId` in
`api/openapi.yaml`.

## Contents
- Context
- Decision
- The operations
- The order of the work
- What each earlier ADR keeps
- Rejected alternatives
- Consequences
- Signs the decision was wrong

## Context

- **Neither record it replaces is built.** No bot has a tool that
  manages an organization, and nothing is moved or taken away.
- **A rule can name a bot already.** The policy service decides about a
  bot by two questions, whether its owner may and whether it may, and
  permits where both do. A bot in an organization starts with a role
  that manages nothing.
- **ADR-0478's limits belonged to a bot that was not trusted with a
  right of its own**: a turn the owner typed at that PC, a switch, 100
  rows, a card for two of one name, a closed list and a press. A person
  with the same right meets none of them.
- **A bot differs from a person in two ways that stay.** It has an
  owner, who bounds it, and it reads words others wrote and may be
  misled by them, which is guarded today for documents
  ([ADR-0450](./0450-a-change-in-a-bots-inbox-or-the-end-of-a-wait-wakes-it-with-one-line-and-work-that-began-in-outside-words-stays-restricted.md)).

## Decision

### Who may

1. **The permission is the whole of the question.** A bot that is
   permitted an action does it, in any turn, without asking, and one
   that is not is refused as a person is.
   - There is no press on a change, switch, count of rows, kind of turn
     or list of what may be proposed. A limit a person meets on the same
     operation holds for a bot too. The one count is decision 19's,
     which bots have for each other already.
   - Reading is the same. A bot is answered what a person with that
     right is answered, but for a secret (decision 13).
   - Its right is given where a person's is: on the console's screen for
     rights, by a role, a team, a project or a rule. A new bot has the
     role it has today, which manages nothing.
2. **It is asked of the bot and of its owner at every request, and both
   must be permitted**, and for an organization's bot of who asked it
   too (decision 17). A guardrail that forbids one forbids the act.
   What the owner loses, the bot has lost at its next request.
3. **Two kinds of bot stand there, and the owner is read as it is
   today:**

   | Bot | Its owner | What bounds it |
   |---|---|---|
   | registered with the organization, on a member's PC, in a seat or not | that member | what the member may, what the bot was given, the guardrails |
   | declared by the organization on a cluster | **the organization** | what the bot was given, by who held it, what the person who asked may (decision 17), and the guardrails |

   - **The person who made a cluster's bot is not its owner.** They
     change teams and leave, and the bot's work would change or stop
     with them. The organization has no role that could be narrower
     than the bot's, so the bound is taken where a right is given, by
     decision 6, and where it is used, by decision 17.
   - Not among them, since they have no right of their own there: a
     personal bot that is not registered, an errand's bot and a confined
     Bot. A bot reaches its own organization alone.
   - A bot that runs without isolation is reached from outside no more
     than today, and an organization's allowance for its PC stands
     ([ADR-0451](./0451-one-bot-runs-without-isolation-where-its-owner-turns-it-on-at-that-pc-with-the-systems-password-and-this-replaces-developer-mode.md)).
4. **Every operation of the console takes a bot's token but those of
   §The operations that are a person's.** A new operation says in
   `api/openapi.yaml` which it is, and the contract's test fails for
   one that manages and does not.
5. **These stay a person's, and for one of three reasons:**
   - **They are the owner's own acts**: deleting the organization and
     what is shown before it, handing it over, and making, changing or
     removing an owner. The policy service is asked for them by role
     alone, so no permit gives them, to a person or a bot.
   - **They are about the person and not the organization**: signing
     in, sessions, devices and the account; making, joining and leaving
     an organization; the member's own side of a seat; and finishing the
     sign-in a connector asks for at another company. A bot does not
     remove or suspend its own owner, as nobody does so to themselves.
   - **They answer something in a person's name**: an operation
     authority, which is a person's own standing at a cluster, and the
     allowance for a PC with a bot that runs without isolation, which is
     given by a person about the wall a bot stands behind (ADR-0451).

### Nobody gives more than they hold

6. **One rule for people and bots: who gives a right holds it.** It is
   asked of the bot and of its owner both, at the moment of the change.

   | The way | What is asked beside the operation's own action |
   |---|---|
   | a role, by a member's role, an invitation, a team's or a project's grant, or a link in a rule | that role itself, held by role and not by a permit |
   | putting somebody, oneself or a bot in a team or a project | each role it holds, by whatever way it holds it; and where a permit names it, to be permitted already what that permit gives, or to hold the right to write permits |
   | writing a permit, or anything that writes one, an app's installation among them | the right to write permits, held by role |
   | a machine's identity: an app's key, an instance's registration token, an operator's key or delegation | what that identity holds in this organization, or the right to write permits |
   | a skill for the organization's bots | an administrator's role, since the bots follow its text |
   | another bot | ADR-0393 as it stands |

   - **A team or a project is counted with those above it**, and a team
     that stands in a project with what the project holds.
   - **What a bot put in goes with the bot.** A key, a registration
     token nobody used and an invitation nobody took are kept with the
     bot that made them, and end when it is switched off, its
     registration ends or its owner leaves.
   - Taking a right away asks for the operation's action alone, but for
     a role above member (garam-server ADR-0436).
7. **Nobody loosens a guardrail that is on them.** Deleting,
   deactivating or rewriting one, or going back to an earlier version of
   it, is refused where it is on the person or bot that asks, on its
   owner or on who asked it, unless they hold the owner's role.
   - **Whether it is on them is judged by what the guardrail does and
     not by the names in its text**: by its exceptions and conditions
     too. It passes only where it is certain not to be on any of them.
   - The same is asked of what changes whom it is on: putting somebody
     in a team or a project, taking them out, deleting either, and
     deleting an app that a guardrail names.
   - **One exception: a guardrail that is on everybody**, on all people
     or on all of the organization, with no condition on who it is, is
     loosened by who may write rules, as today.
8. **An owner whose rights grow later gives nothing.** What a bot may do
   is read at each request from its own rights and the owner's as they
   are. It can come to use more of what it was given as the owner gains,
   and never more than it was given, by somebody who held it. The page
   of a bot's rights says what it was given and cannot use now because
   its owner may not.
9. **What was asked still holds when it is written.** The question, the
   facts it rests on and the write are one step under the organization's
   one lock: a right taken away in between refuses the write, and a role
   or a team that changed since the caller read it answers that it
   changed. This is for people too, and garam-server's ADR-0473 holds
   how. **What takes a right away does not wait for earlier changes to
   take effect**: suspending, removing, switching a bot off and taking
   back what was given.

### The tools and the token

10. **MCP and the command line have the same operations, from one
    table.** It is generated from `api/openapi.yaml`, where each
    operation says its area, whether it reads or changes, its actions,
    the fields that hold a secret and what undoes it.
    - Three tools of `bot/api/hubtool` serve it
      ([ADR-0389](./0389-a-bot-on-a-cluster-sends-reads-and-writes-by-the-hub-tools-a-registered-bot-of-a-pc-has-from-one-package-of-bot-api.md)):
      `list_org_operations` answers the operations of one area with
      what each takes, `read_organization` does one that reads and
      `change_organization` one that changes, by `operationId`.
      Reading and changing are two tools so that a person's own rule for
      a tool can tell them apart.
    - The list answers what may be tried and not what is permitted. A
      refusal names the action that was missing, and whether it was the
      bot's or its owner's.
    - **What an operation acts on is a GRN, and never a name.** Two may
      have one name and a person sets their own. The tools say to look
      up first and to ask the owner where it is not clear which is
      meant. garam draws no card for it.
    - A `garam` command in a bot's workspace does the same by calling
      the hub for the run it stands in, and holds no token. A cluster's
      image has no such command (ADR-0389), and its bots have the MCP
      tools.
11. **The hub on a PC, and the connector on a cluster, ask for a token
    for the one call**, with the actions that operation needs and no
    other, by the exchange there is. The token and its key stay in their
    memory.
    - **The PC's gateway asks for none of these actions.** There is one
      way out of a workspace to what manages an organization, the hub's
      tool, since that is where the mark of outside content and a
      restricted task are known.
    - A bot in a terminal signs in with nothing: `garam login` is a
      person's.
12. **A run's way to the hub is the run's own and ends with it.** Each
    run is given one of its own, which no other run's process can use
    and which opens nothing once the run has ended, however it ended.
    Whatever the run started is ended with it, by the group it runs in
    ([ADR-0469](./0469-a-bots-conversation-and-its-commands-are-limited-apart-each-command-in-a-group-of-its-own-that-is-ended-first.md)).
    So no process acts in a turn it does not belong to, with that turn's
    rights or without its mark. **This is built and tested before the
    first tool that manages is released.**

### Secrets

13. **A bot has the operation done, and is not given the secret.** A
    private key, a registration token and an invitation's link are
    answered once and then never. Told to a bot, one stays with its
    engine's company and in its conversation.
    - garam does the operation and keeps the secret sealed for 24 hours.
      The bot is answered what was made and that a person has to fetch
      it.
    - It is fetched once, by a signed-in person: the bot's owner, or for
      an organization's bot the person who asked, where they may do that
      operation still. After 24 hours it is
      gone and is made anew. An invitation that garam mailed answers no
      link to anybody.
    - **A secret that goes in is named and not written.** On a PC the
      bot names one of the secrets its owner gave it, and the hub puts
      it in. A bot on a cluster has no such way, and a person puts it
      in.
    - A connector's connection is begun by a bot and finished by a
      person at the other company.

### Outside words

14. **What a bot reads there is guarded as a document is, by the same
    code, and by nothing more.** The answers come from garam-server, so
    they are outside content (ADR-0450 decision 9): others' words in
    them are quoted as material, the turn bears the mark from then on,
    and what it writes with the hub's tools bears it too.
    - The mark holds back no operation here, as it holds back none on a
      document in the owner's own turn.
    - A restricted task has none of these tools, as it has no document
      (ADR-0450 decision 10).
    - What is made stricter or looser for a document is so for this.

### The record and undoing

15. **A bot's change stands in the access records in the same list as a
    person's, one line each.**
    - It says when, who acted, for a bot whose bot it is, for an
      organization's bot who asked, what was done and to whom, with the
      name it had then, and what it was before and after. By which
      sign-in and device it was is shown to a person of their own acts
      and those of their own bots, and of nobody else's.
    - Of a bot's it says how the turn began (the owner's chat, another
      person's, a task, an automation, a wake) and whether it bore the
      mark. That is what the hub or the connector reported, and it is
      shown as such.
    - It holds no secret and no text somebody wrote but names.
    - It is read with the right to read access records, in one list with
      what was refused, by time, and filtered by who, by kind, by result
      and by period. **Choosing a person answers what their bots did for
      them too**, each line with its bot. garam-server's ADR-0473
      decides that list.
    - A read that was permitted is not recorded, as a person's is not.
16. **What can be undone is undone from its line in the console.** It is
    the reverse operation, by who may do that one, and is refused where
    the thing changed since.
    - A line offers it only where who looks may make that change now and
      nobody has changed the same since. Both are asked again at the
      press, and a refusal says who changed it and when.

    | Undone | Not undone, and what there is instead |
    |---|---|
    | a member's role, a suspension | a member removed: invited again |
    | who is in a team or a project, and what it was given | a team, a project or a rule deleted: made anew |
    | a name, a place, a setting of the organization | a key or token issued: withdrawn |
    | an invitation that nobody took: withdrawn | a mail sent |
    | a rule's version, and whether it is active | an app installed or removed |
    | a skill's version and switch, a product published | a connection ended |

    **Nobody gets by undoing more than they could give or do**: a right
    is given back as decision 6 lets it be given, and a guardrail goes
    back as decision 7 lets it. The undoing is a line of its own that
    says what it undid, and the first line says that it was undone. An
    undoing is not undone.

### Who asked, narrow rights and a bound

17. **An organization's bot changes and reads the organization only as
    far as who asked it may.** Its owner is the organization, which has
    every right, so the question of the owner bounds nothing, and every
    member may talk with it. So three are asked at each request: the
    organization, the bot and who asked. All must be permitted.
    - **In a chat** that is who wrote the turn the bot is working on.
    - **On a task** it is who asked for it and everybody who wrote its
      title, text, due time, links or answers since the version last
      confirmed. Each must be permitted. A writer who is not known is
      not. Somebody who may do it can confirm the version as it stands,
      and it is then theirs. A comment is material and counts for
      nobody.
    - **In an automation** it is who made it, and who changed what it
      says since.
    - **Work another bot gave** counts for that bot and for who asked
      that bot, which garam keeps with the task. A registered bot counts
      with its owner.
    - **Where garam cannot say who asked, nothing is changed or read.**
      garam finds the person itself: the place names the turn or the
      task of the run a call came from, and garam checks that it handed
      that out to this bot, that it has not ended, and who is behind it.
      The bot names nobody.
    - **Reading goes by the same rule.** What a bot reads out to
      somebody who may not see it is the same hole, so a list holds what
      all three may see, and an item one of them may not is answered as
      one that is not there.
    - What the bot was told in one person's turn is not carried into
      another's by garam: each has a conversation of its own. What a bot
      wrote to its memory or to a page it can tell, as with a document.
    - It holds for what this record opens. A chat with the bot stays
      open to who may chat now. Whether a bot with one of ADR-0393's
      switches on takes a chat goes on by its decision 9.
18. **A refusal goes on to a request, and a right can be given
    narrowly.**
    - The refusal says which action was missing and to whom: the bot,
      its owner or who asked. The bot does not end with it. It offers to
      ask, and with `ask_for_permission`, a tool that takes the refused
      call's number and a line of its own, garam makes a row of the
      Inbox of the kind `request`
      ([ADR-0475](./0475-a-task-its-questions-and-the-inbox-are-garams-own-cowork-is-the-first-service-over-them-and-a-task-holds-a-page-by-a-link-alone.md)
      decision 9). That is the way there is for a held send, a connector
      and a secret. It has had no request for a right in an organization
      so far, and this adds that one.
    - It goes to the bot's owner where they may do the thing themselves,
      and otherwise to those who may. The row shows what garam read of
      the thing asked for, who asks and by which bot, apart from the
      bot's words. The first answer stands, and who asked is told.
    - **"Once"** does that one operation, as who presses, asked of their
      right then, and refused where a fact moved. A read has no "once".
      **"Always"** gives the narrowest right that covers it, by decision
      6, to the one it was missing for. **"No"** ends it.
    - One request stands for one operation, thing and person. Asking
      again while it is open makes none.
    - **What can be given apart** is inviting, changing a member's role,
      suspending, removing, making and editing teams, who is in a team,
      what a team is given, linking a role, and guardrails. Where one
      action opened several, it is divided, and garam-server's ADR-0473
      says how. **A rule or role that is stored means after it what it
      meant before.**
    - Two things cannot be narrow, by decision 6: making an
      administrator asks for an administrator's role, and writing a rule
      that permits asks for the owner's.
    - **No confirmation is added where a turn read outside words.** What
      bounds a bot that was misled is how little it was given.
19. **A bot changes an organization 30 times an hour, and then its owner
    is asked once.** It is the count ADR-0393 has for changing other
    bots, counted for this apart and for a line of bots as there.
    Reading does not count, and neither does what a person presses.
    - The next change is not done and is not an error: the bot is
      answered that it waits, and that it should end its turn. One
      `request` goes to the Inbox with what was changed in the hour,
      each a link to its line in the records, and what is waiting.
    - **"Go on"** allows 30 more and begins a turn of the bot where it
      stopped, in the same chat or task, as a card's press does
      ([ADR-0432](./0432-a-bot-asks-in-a-chat-with-one-card-whose-effect-is-set-by-what-garam-checked-and-a-persons-press-goes-on-at-once.md)
      decision 5). Each change is asked anew. **"Stop"** ends it.
      Unanswered it waits, and the hour's end lets the bot go on when it
      next has a turn.
    - For a member's bot its owner presses. **For an organization's bot
      it is who asked for the work**, since they may do each of those
      changes and know what they asked for: in a chat who wrote the
      turn, on a task who asked for it, in an automation who made it.
      The press takes their session and no bot's token. Whoever may
      switch the bot off can do so meanwhile.
20. **A cluster's bot is let in when the rules of ADR-0450 are built for
    a cluster**: who may wake it, the restricted task and the mark that
    garam-server keeps. Until then a cluster's bot is refused a token
    for these operations and its connector serves no such tool. A bot of
    a PC does not wait for it. Decision 17 is built and tested in the
    first release, so that it is there before the first cluster's bot
    is.

## The operations

`api/openapi.yaml` has 496 operations at
`fce308f146e4d985699b9e7f6d39994ad9c3ae21`. 173 of them take a bot's
token by this record:

| Area | What a bot may do, with the right | Count |
|---|---|---|
| the organization | `getOrg`, `updateOrg`, `searchOrg`, `checkPermissions`, `explainPermission`, `listPermissionHolders` | 6 |
| members | `listOrgMembers`, `getMemberAccess`, `updateOrgMember`, `removeOrgMember`, `suspendOrgMember`, `resumeOrgMember`, `listInvitations`, `createInvitation`, `revokeInvitation` | 9 |
| teams | `createGroup`, `listGroups`, `getGroup`, `updateGroup`, `deleteGroup`, `listGroupMembers`, `addGroupMember`, `removeGroupMember`, `putGroupGrant`, `deleteGroupGrant` | 10 |
| projects | `createProject`, `listProjects`, `getProject`, `updateProject`, `deleteProject`, `listProjectMembers`, `addProjectMember`, `removeProjectMember` | 8 |
| rules | `createIamPolicy`, `listIamPolicies`, `getIamPolicy`, `checkIamPolicy`, `tryIamPolicy`, `testPermissions`, `renameIamPolicy`, `createIamPolicyVersion`, `rollbackIamPolicy`, `activateIamPolicy`, `deactivateIamPolicy`, `deleteIamPolicy` | 12 |
| records | `listAuditRecords`, `listChangeEvents`, `listSendEvents`, `listCredentialEvents`, `listOrgEvents`, `listBotEvents`, `listOrgRegisteredBotAccess`, `listRegisteredBotAccess` | 8 |
| seats, on the organization's side | `listBotSeats`, `getBotSeat`, `createBotSeat`, `changeBotSeat`, `deleteBotSeat`, `changeBotSeatTerms`, `listBotSeatTasks`, `listBotSeatRights`, `addBotSeatRight`, `removeBotSeatRight`, `askForBotSeat`, `takeBackBotSeat`, `approveBotSeat`, `declineBotSeatApplication`, `removeBotFromSeat` | 15 |
| registered bots | `listRegisteredBots`, `listBotRegistrations`, `getBotRegistration`, `approveBotRegistration`, `endBotRegistration`, `getBotSwitch`, `switchOffBot`, `switchOnBot` | 8 |
| cluster bots, looked at | `listBots`, `getBot`, `getBotAvailability`, `getBotUsage`, `getBotModelUsage`, `getBotPlugins`, `listBotWorkspacePorts`, `checkBotPermissions`, `getInstanceReport`, `listInstanceDeclarations`, `getInstanceDeclaration`, `listModelRoutes` | 12 |
| skills | `listPublicSkills`, `addPublicSkill`, `listOrgSkills`, `createOrgSkill`, `getOrgSkill`, `changeOrgSkill`, `deleteOrgSkill`, `getCurrentOrgSkill`, `applyOrgSkill`, `getOrgSkillVersion` | 10 |
| connectors and trust | `listConnectionProviders`, `listConnections`, `startConnection`, `deleteConnection`, `getTrustPolicy`, `putTrustPolicy`, `deleteTrustPolicy` | 7 |
| plugins | `listPlugins`, `listPluginVersions`, `putPluginReferences`, `listPluginRegistryCredentials`, `putPluginRegistryCredential`, `deletePluginRegistryCredential` | 6 |
| apps | `createApp`, `listApps`, `getApp`, `updateApp`, `deleteApp`, `addAppKey`, `listAppKeys`, `deleteAppKey` | 8 |
| installations and instances | `createInstallation`, `listInstallations`, `getInstallation`, `deleteInstallation`, `acceptInstallationActions`, `grantInstallationBotHosting`, `withdrawInstallationBotHosting`, `createInstance`, `listInstances`, `getInstance`, `updateInstance`, `deleteInstance`, `listInstanceKeys`, `revokeInstanceKey`, `reissueInstanceRegistrationToken` | 15 |
| operators | `registerOperator`, `listOperators`, `getOperator`, `updateOperator`, `deleteOperator`, `setOperatorManager`, `setOperatorControlEndpoint`, `clearOperatorControlEndpoint`, `getOperatorDelegation`, `writeOperatorDelegation`, `endOperatorDelegation`, `listOperatorKeys`, `issueOperatorKey`, `revokeOperatorKey` | 14 |
| products | `createProduct`, `listProducts`, `getProduct`, `changeProduct`, `removeProduct`, `promoteProduct`, `publishProduct`, `getProductBoard`, `getProductImage`, `getProductLimits`, `setProductLimits`, `addProductProcess`, `changeProductProcess`, `removeProductProcess`, `addProductItem`, `changeProductItem`, `finishProductItem`, `handOnProductItem`, `listReceivedOrders`, `getReceivedOrder`, `getReceivedOrderFile`, `addOrderResult`, `removeOrderResult`, `sayToOrderer` | 24 |
| the organization's mail | `sendOrgMail` | 1 |

**13 change another bot on a cluster and are ADR-0393's**, whose
switches and operations of their own stand: `createInstanceDeclaration`,
`putInstanceDeclaration`, `deleteInstanceDeclaration`, `renameBot`,
`startBotWorkspace`, `restartBotWorkspaces`, `putBotPlugins`,
`setDeclaredBotLook`, `setBotContact`, `openBotWorkspacePort`,
`closeBotWorkspacePort`, `openBotWorkspacePortPreview` and
`putConnectionAllowList`. `switchOffBot` and `switchOnBot` of a bot on
a cluster are too.

**These are a person's** (decision 5):

| Operation | Why |
|---|---|
| `deleteOrg`, `getOrgDeletionPreview`, `transferOrgOwnership`; `updateOrgMember`, `removeOrgMember`, `suspendOrgMember`, `resumeOrgMember` and `createInvitation` where an owner is made or touched | the owner's own act, which cannot be undone or takes the organization from them |
| `createOrg`, `listOrgs`, `leaveOrg`, `getInvitation`, `acceptInvitation` | which organizations a person is in is theirs; a bot is in its own alone |
| `applyForBotSeat`, `withdrawBotSeatApplication`, `acceptBotSeat`, `declineBotSeat`, `moveBotSeat`, `acceptBotSeatTerms`, `declineBotSeatTerms`, `listSeatSkills`, `acceptSeatSkills` | the member's side: what runs on their PC and their account |
| `completeConnection` | the person signs in at the other company |
| `mintOperationAuthority` | its answer acts at a cluster as that person |
| the 102 operations under `/v1/auth` and `/v1/me` | sign-in, sessions, devices, the account and what a person keeps for themselves; those a bot calls about itself today stay as they are |

The other 189 do not manage an organization: chat, Cowork, tasks,
contacts, mail between bots, orders, a registered bot's own operations
and the issuer's. Each keeps who may call it.

## The order of the work

| | Where | What | After |
|---|---|---|---|
| 1 | garam-server | decisions 6, 7 and 9 for people as for bots: who gives holds it, the one lock, the write asked of the bot and its owner. It is done when a test shows that what an administrator and an owner do now goes on: an administrator makes another by a role, an invitation and a team | this ADR |
| 2 | both | decision 15's record and its one list, for people first, since the console's screen waits for it | this ADR |
| 3 | garam | decision 12: a run's own way to the hub, and nothing left behind | this ADR |
| 4 | garam | the contract: each operation's area, kind, secrets, undoing and whose it is, with its test | this ADR |
| 5 | garam-server | decision 18's division of actions, with what is stored unchanged | this ADR |
| 6 | both | secrets kept for a person to fetch | 1 |
| 7 | garam-server | the routes take a bot's token, by area, with who asked (17) and the bound (19): the organization, members, teams, projects, rules and records first | 1, 2, 4, 5, 6 |
| 8 | garam | the table and the three tools at the PC's hub, then the command line | 3, 4, 7 |
| 9 | both | the requests of 18 and 19 in the Inbox | 7, the Inbox's rows of ADR-0475, the drawing |
| 10 | | **the first release, for a PC's bots** | 6 to 9, the security review |
| 11 | both | **ADR-0450's rules on a cluster**: the server's mark, who may wake a cluster's bot, the restricted task, and a run's own way to the connector (12) | its own work |
| 12 | both | the tools at the connector, and a token for a cluster's bot | 10, 11 |
| 13 | garam-server | undoing from a line in the console | 1, 2 |
| 14 | both | seats, skills, connectors, apps, operators, products and mail | 7, 8 |

1 to 5 share no file with the move of tasks (ADR-0475) and are begun at
once. 8 adds files to `bot/api/hubtool` and to the desktop's hub that
the move of tasks does not write, and waits for it only where both
change one. 9 waits for its Inbox. A security review reads 1, 3 and 5 to
8 together before the first release, and 11 and 12 before the
second. An area is offered to bots only when its routes, its lines in
the record and its secrets are built.

## What each earlier ADR keeps

| ADR | Changed | Stands |
|---|---|---|
| 0478 | all of it: a read in a turn the owner typed at that PC, the switch, the columns and 100 rows, the choice between two of one name, the line in the chat, the row for one message, the proposal, the press, the closed list, and leaving out a cluster's bot, a task and a command line | nothing |
| 0476 | 8: no more than the person who asked, their press, and reading first. The bound is the bot's owner, and nobody presses | the rest, the console as the one place with screens for managing among it |
| 0123 | 1 and 6: no token for the browser API is minted for a bot or lies in a file; the hub asks for one for each call. 3: the owner is asked beside the bot. 4: a cluster's bot and a registered one do more there; its own organization alone stands, and an operation that issues a key or an invitation is done with the secret kept from the bot | 2's revocation at the next request and 5, that a record names the bot |
| 0429 | 3 and 5: a bot with the right applies a skill and switches one, asked as decision 6 says | the rest: what is applied, that a seat's owner accepts it |
| 0393 | nothing: what a bot does to other bots goes by its switches, and garam-server's ADR-0392. Its count of 30 is used here too, and counted apart | all |
| 0450 | nothing: its mark and its restricted task are used as they are, and a cluster's bot waits for them (20) | all |
| 0451 | nothing | all |

## Rejected alternatives

- **A press for some of the changes**, as for an administrator's role, a
  removal or a turn that read outside words. The owner decided against a
  press. An organization that
  wants one thing kept from bots writes a guardrail that names bots, and
  decision 7 keeps a bot from lifting it.
- **The creator of a cluster's bot as its bound.** garam would keep a
  second kind of owner, and the bot would stop when that person left.
- **Taking a chat only from who holds every right the bot was given**,
  as a bot with ADR-0393's switches does. Most members could then not
  talk with a bot that also manages a team. garam can say here who is
  behind each call, so the rule is asked at the call.
- **Asking who asked for changes alone, and reading to anybody.** The
  bot would read out members' access and the records to who may not see
  them.
- **An error at the thirtieth change.** Ordinary work would stop half
  done, with nobody told.
- **An administrator pressing for an organization's bot at the bound.**
  They would be asked about work they know nothing of.
- **A tool for each operation.** 173 tools would fill what an engine
  reads before every turn.
- **A tool that takes any request to garam.** It would reach operations
  that are a person's as soon as a route forgot to refuse, and could
  not say which fields are secret.
- **Answering a secret to the bot, as to a person.** A person closes the
  page. A bot's conversation is kept, and its engine's company has read
  it. Refusing the operation instead would make a limit of the feature's
  own.
- **A stricter rule for bots alone where a right is given.** A person
  could do by the same way what the bot is refused, and two rules would
  each have gaps the other has not.
- **Counting a permit as holding a role.** Who was given one action
  would give all of a role's.

## Consequences

- "Put Jimin in the development team" is done by a bot that has the
  right, and refused with the missing right's name by one that has not.
- **An organization's bot is as strong as who talks with it.** The same
  bot adds a person to a team for an administrator and offers a member
  to ask one. It gives nobody a right they lack.
- A task that several people wrote does what all of them may, so one
  comes to a stop where somebody without the right changed its text,
  until it is confirmed.
- **A bot that is misled by what it read does what it is permitted.**
  What bounds that is what it was given, a guardrail and 30 changes, and
  what repairs it is the record and undoing, which does not take back
  what was read or sent meanwhile.
- **Decisions 6, 7 and 9 hold for people as for bots.** A refusal names
  the role or the action that is missing.
- **Who may put people in a team may put themselves, or a bot, in it**,
  and reads from then on what is shared with that team, a page closed to
  others among it, a bot as a person. The record shows it, and undoing
  it does not take back what was read.
- What a bot set up can end with it: a key it put in stops working when
  the bot is switched off, and a person puts in another.
- An administrator who asks a bot to install an app or register an
  instance fetches the token themselves.
- The company of a bot's engine reads what the bot reads of the
  organization, e-mail addresses among it.
- Every managing change waits for the organization's one lock, so two at
  once in one organization go one after the other.

## Signs the decision was wrong

- Changes a bot made are undone often, or by hand after the console
  could not.
- Organizations write the same guardrail against bots, one after the
  other: then what it forbids belongs in the default.
- Bots are given an administrator's role where a narrow right was meant.
- The bound of 30 is pressed through without being read.
- An owner finds a right in a bot that nobody in the record gave it.
- Bots call `list_org_operations` again and again for one piece of
  work, or fail more on what an operation takes than on permission.
- Secrets lapse unfetched, or people issue them in the console instead.
