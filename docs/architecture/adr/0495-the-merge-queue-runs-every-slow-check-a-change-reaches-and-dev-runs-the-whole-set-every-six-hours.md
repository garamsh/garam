# ADR 0495: The merge queue runs every slow check a change reaches, and `dev` runs the whole set every six hours

> Status: accepted
> Date: 2027-01-01

## Context

ADR 0460 runs the whole set on `dev` after merges, and has a pull request
on a sensitive path run the slow checks it reaches before its merge, again
on every push. In the 24 hours before this, 83 pull requests merged and
the checks took about 12,700 runner minutes: 5,160 for pull requests'
fast checks, 4,980 for their slow ones and 2,550 on `dev`. The macOS
runners, five for the whole account, were waited for 25 minutes by one
job in ten.

GitHub's merge queue builds the commit a pull request would become on
`dev`, over those queued before it, and moves `dev` to it when its checks
pass. garam-server runs its whole set there (its ADR-0488). Here the
whole set takes about 131 minutes and a change reaches a part of it: of
the 83, 28 reached the phone app and 23 garam-bot. The whole set for
each would have cost more than what it replaced, about 15,400 minutes
with the fast checks.

Read against what each suite compiles, two lists of paths were wrong: the
connector's run compiles the commands of all of `bot/` and was chosen for
`bot/pkg` and three Dockerfiles, and the operator imports packages of
`bot/pkg` and `bot/internal` and was chosen for none of them.

This supersedes ADR 0460, and ADR 0466 in which changes run the slow
checks and where: its fast gates and its use of cached results stand.

## Decision

1. **A pull request runs the fast checks it reaches and nothing slower.**
   The `full-ci` label runs the slow ones it reaches too.
2. **The merge queue runs every check the change reaches, the slow ones
   included**, on the commit that will land. `ci-ok` and `bot-ok` are both
   required. No path is named sensitive: what such a path ran before its
   merge runs in the queue, and `tooling/ci/affected-test.sh` holds that.
3. **A change no list can place runs the whole set in the queue**: the
   workflows and `tooling/ci/`, what the root's builds run by, a lock of
   what is depended on, and a path nothing names.
4. **`dev` runs the whole set every six hours where it moved**, and by
   hand. Until a failure there is fixed or reverted, nothing but that
   merges.
5. **A push to `dev` runs nothing the queue has passed**, and the whole
   set where no queue read it.
6. **A miss is repaired in the list at once.** A failure the run on `dev`
   finds, in a check the queue did not choose for the change that caused
   it, is a miss.
7. **A release and a tag come only from a commit whose run took every
   job and passed**, in `dev`'s merge queue, on `dev` or by hand.

## Consequences

- At the rate above the queue takes about 5,650 runner minutes a day and
  the runs on `dev` at most 524, so about 11,300 with the fast checks,
  and the macOS runners about 1,370 minutes where they took 2,570.
- A change that reaches the phone app waits in the queue for the iOS
  build, 26 minutes at the median and 35 at most, and any other for about
  21 at most, the connector's run, before any wait for a runner. Three such
  builds at once want six macOS runners and have five.
- What the lists miss is found up to six hours after it lands, where a
  push found it before, and has every change since as a suspect.
- Most commits of `dev` have no run of the whole set, so a tag usually
  takes one by hand first.

## Rejected

- **The whole set in the queue for every change**, as garam-server: about
  a fifth more runner time than before.
- **The whole set once a day on `dev`**: a miss would stand for a day.

## Signs the decision was wrong

The lists miss more than twice in a week: the queue then goes back to the
whole set for every change, or to wider lists. `dev` stops merges for
hours because a failure there has too many suspects, or the wait for a
macOS runner holds up changes that reach no phone.
