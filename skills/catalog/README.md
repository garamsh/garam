# garam's public skills

The list of public skills the apps and garam-server read (ADR-0431
decision 6), one folder for each skill. garam has not checked whether a
skill here is safe to follow, and no screen says that it has.

## An entry

A folder named by the skill's ID, holding these and nothing else:

| File | Holds |
|---|---|
| `SKILL.md` | the source's file, byte for byte |
| `entry.yaml` | `version`, `name` and `summary` (`ko`, `en`), `categories`, `author`, `repository`, `path`, `commit`, `license`, `left` |
| `LICENSE.txt` | the licence of the source's folder, or of its repository, and its `NOTICE` where it has one |

- `categories` are among `docs`, `mail`, `calendar`, `research`,
  `support`, `development` and `design`.
- `left` counts the files of the source's folder that are not taken.
- `version` starts at 1 and goes up whenever the text, the source, the
  licence or `left` changes. An app shows a new version by it.
- An ID is not given to another skill once it has been published.

## What is taken

- Only a text whose licence allows giving it on, and whose `LICENSE` is
  there to copy.
- Nothing partners wrote, and nothing that works only with a program or
  a file of its own, or with one particular service.
- A text is not edited. garam writes the name and the one line that says
  what it is for.

## Taking a skill off the list

One pull request that deletes its folder. Once it is merged into `dev`
the list is published without it, and no app offers it within the hour.
Bots that were given it keep it.

## Publishing

`.github/workflows/skills-catalog.yml` builds the file and publishes it
when a change here is merged into `dev`. `make -C tooling ci` builds the
list, and `ci.yml` holds a change to the versions.

The file carries a `sequence`, the time of the commit it was built from.
An app that holds a list takes none of a lower sequence, so an earlier
file served again changes nothing. To undo a change, merge a change that
undoes it; running an earlier publication again does not reach an app
that has read a later one.
