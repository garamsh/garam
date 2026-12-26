# ADR 0438: An organization's permit or guardrail is checked before it is saved, and the policy service alone reads it into choices

> Status: accepted, not built
> Date: 2026-12-26

This is the browser API's part. garam-server ADR 0427 decides how the
policy service reads and writes the text.

## Context

- **sauce asked for an editor** (2026-12-26): a policy shows as one line
  that is hard to check, and the screen is to work as an editor with
  choices above it: who, what they may do, where and when.
- **A permit or a guardrail is Cedar text** that the policy service
  parses, validates and stores. Nothing else reads it, and a writer
  learns what is wrong only by saving.
- **Two readers of one text disagree.** A console that parsed Cedar
  itself could draw a policy as less than it says.

## Decision

1. **The text is the policy.** Choices are a view of it. They are stored
   nowhere and a save sends text.
2. **One operation checks without storing.** `checkIamPolicy`
   (`POST /v1/orgs/{org}/iam-policies/check`) takes the kind,
   `guardrail` or `permit`, and either a `text` or `choices`, never
   both. It answers:
   - `problems`: what a save would refuse, each with a short message and,
     where it is about one place, the `line` and `column`, both counted
     from 1;
   - `choices`: present where the text says exactly what some choices
     say, and absent otherwise;
   - `text`: the same policy laid out, or the text of the given choices.
   Where there are problems it answers neither `choices` nor `text`.
3. **A save and a check refuse the same things in the same words**,
   because one piece of code decides both. A problem naming another
   organization's entity says what a save says, and nothing about
   whether that entity exists.
4. **Choices are four lists.** An item of `who` or `where` is one of:
   one entity by GRN; all that are in one by GRN; all of a kind; all of
   a kind that are in one by GRN, as every person among an
   organization's members is. `actions` are catalogue names. `when` is
   each a context key the manifests declare and a value it equals.
   Within a list any one suffices, and the lists all hold.
5. **Choices are answered back as they were given.** For `choices`, the
   service writes the text, reads it, and answers it only where the
   reading equals what was given.
6. **Nothing is left out of a reading.** A text holding anything the
   choices do not say, a comment or an annotation included, has no
   `choices`. A client then shows the text alone and says so.
7. **Only a writer of the kind may ask**, by the right a save of that
   kind asks, read current. The text is bounded as a save bounds it, and
   one person is answered 60 checks a minute; past it the answer is
   429. An editor then keeps the marks it has and asks again a little
   later.
8. **A role link is not checked here.** It is not text.

## Consequences

- A console draws choices without reading Cedar, and another client can
  offer the same editor.
- A policy written by hand may be shown as text alone. It works as
  before.
- Editing by choices replaces the text with the laid-out one.
- A failed check does not block a save. The save decides.

## Signs the decision was wrong

- Most policies people write have no choices.
- The bound on checks is met by ordinary typing.

## Options considered

- **Parse Cedar in the browser.** A second reader of the policy, which
  can differ from the one that decides.
- **Store the choices beside the text.** Two truths that drift.
- **Check by saving a draft.** Every pause in typing would write a
  version and an audit record.

## Errata

- 2026-12-26 — §Decision item 4's "Within a list any one suffices, and the
  lists all hold" was wrong when written about `when`: every entry of
  `when` must hold, as garam-server writes and reads it, one `when`
  clause for each entry. Within `who`, `actions` and `where` any one
  suffices, and the four lists all hold. The decision that the choices
  are four lists is unchanged.
