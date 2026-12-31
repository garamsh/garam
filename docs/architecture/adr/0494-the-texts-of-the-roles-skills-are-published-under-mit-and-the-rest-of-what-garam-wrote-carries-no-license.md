# ADR 0494: the texts of the roles' skills are published under MIT, and the rest of what garam wrote carries no license

> Status: accepted
> Date: 2027-01-01

## Context

A role a bot is made with offers skills, which a person adds from the
public list. A skill in that list states a license, and garam's
repository holds none.

## Decision

The 16 texts of the roles' skills are published in `skills/roles/` under
the MIT license, which applies to the texts in that folder alone; the
rest of what garam wrote, code and documents, carries no license, and
what others made keeps its own. Permission given by a published version
cannot be taken back, so a text is changed by publishing a new version.

## Consequences

Anyone may copy, change and pass on a published text. A version already
published stays available to whoever has it, whatever is published
after it.

## Signs the decision was wrong

The license of the folder is read as covering the repository, or a
published text has to be withdrawn.
