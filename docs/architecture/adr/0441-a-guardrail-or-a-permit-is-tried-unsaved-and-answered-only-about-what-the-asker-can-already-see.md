# ADR 0441: A guardrail or a permit is tried unsaved, and answered only about what the asker can already see

> Status: accepted, not built
> Date: 2026-12-26

This is the browser API's part. garam-server ADR 0430 decides how the
policy service answers it.

## Context

- **The policy editor of ADR-0438 says what a text says**, and not what
  it would do. The owner asked to try a policy before saving it
  (2026-12-26).
- **A decision answers about real things.** An allow tells whether an
  entity exists and who is in what, so a trial open to any GRN would
  read an organization a writer cannot otherwise read.

## Decision

1. **One operation tries without storing.** `tryIamPolicy`
   (`POST /v1/orgs/{org}/iam-policies/try`) takes the kind, `guardrail`
   or `permit`, the `text`, a `subject`, a catalogue `action`, one
   `resource`, the values of the action's context, and, for a next
   version, the `policy` it would replace.
2. **It answers two decisions.** `now` is what is decided today.
   `applied` is what would be decided with the text in force: added to
   the policies that are on for a new policy, or in place of the named
   policy's default version. It is not the state of a policy saved and
   left off. For a bot the two are what is decided where it acts on
   its own, and for a bot a user owns `forOwner` adds what is decided
   where it acts for that user, where that differs.
3. **Each is `allow`, `deny` or `unknown`.** `unknown` is a decision
   that met a condition it had no value for, and is never shown as a
   denial. Where the action's context declares a value the request
   leaves out, the answer names it in `needs` and decides nothing.
4. **A text a save would refuse is not decided.** The answer carries the
   problems of a check alone.
5. **Only what the asker can see is answered.** The asker may write a
   policy of the kind, read current. The resource is one of the
   organization's that the asker may read now. The subject is a person
   or a bot of the organization the asker may list. A replaced policy is
   the organization's and one the asker may read. Every entity the text,
   or the replaced policy, names is one the asker may read. Anything
   else, whether or not it exists, is one 404 with one message.
6. **The answer names no policy**, only the decisions.
7. **A trial is recorded, or not answered.** The organization's audit
   holds it as a record of kind `trial`, naming who asked and both
   answers, apart from writes and denials, and without the text.
8. **An action a person takes only as a bot's owner is tried with a
   bot.** A person as its subject is a 400.
9. **A trial shares the bound of a check**: 60 a minute for each person
   between them, refused questions included.

## Consequences

- An owner who cannot read a document cannot try a policy against it.
- The audit's kinds gain `trial`, whose `outcome` is `tried`, so a
  reader that counts denials counts none of them.

## Signs the decision was wrong

- Writers try policies on things they may not read, and are refused.

## Options considered

- **Answer for any GRN of the organization.** It reads what the asker
  cannot.
- **Name the deciding policies.** A writer of guardrails would learn of
  permits they may not read.
- **Try by saving and activating.** The text would decide real requests
  while it is tried.
