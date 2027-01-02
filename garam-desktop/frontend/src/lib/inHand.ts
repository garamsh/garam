import type * as worktask from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/worktask";

// What each assignee is on, by their ID: the title of one of the tasks
// `keep` takes that are under way, and `more` where there are others.
// Read of the viewer's own list, so it names only a task that names
// them.
export function inHand(
  tasks: readonly worktask.Task[],
  keep: (task: worktask.Task) => boolean,
  more: (title: string, others: number) => string,
): Map<string, string> {
  const titles = new Map<string, string[]>();
  for (const task of tasks) {
    if (task.stage !== "doing" || !keep(task)) continue;
    const held = titles.get(task.assignee.id);
    if (held) held.push(task.title);
    else titles.set(task.assignee.id, [task.title]);
  }
  return new Map(
    [...titles].map(([id, [first, ...rest]]) => [
      id,
      rest.length ? more(first, rest.length) : first,
    ]),
  );
}
