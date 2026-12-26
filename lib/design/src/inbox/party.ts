import type { Party, Task } from "../cowork/port/model";

/**
 * Whose name a task stands under, as `person` is told. Where their turn
 * came of a question or a hand-back it is whoever made that move. Where
 * it waits in their review after another move, which may be their own,
 * it is the assignee's. Otherwise it is the other party's, and the one
 * waited for where the person gave the task to themselves, so it is the
 * person only for a task that is theirs alone. Where it is not yet known
 * who the person is, nobody is named who could be them.
 */
export function partyOf(task: Task, person: string): Party;
export function partyOf(
  task: Task,
  person: string | undefined,
): Party | undefined;
export function partyOf(
  task: Task,
  person: string | undefined,
): Party | undefined {
  const { stage, status, last, assignee, requestedBy, next } = task;
  if (stage === "yours") {
    const moved = last.move === "ask" || last.move === "return";
    if (moved && last.by.id !== person) return last.by;
    if (status === "review") return assignee;
  }
  if (person === undefined) {
    if (stage === "delivered") return assignee;
    const given = stage === "yours" && requestedBy.id !== assignee.id;
    return given ? requestedBy : undefined;
  }
  const other = requestedBy.id === person ? assignee : requestedBy;
  if (stage === "waiting" && other.id === person && next) return next;
  return other;
}
