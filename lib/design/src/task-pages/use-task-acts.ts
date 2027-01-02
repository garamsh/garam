import { useState } from "react";

import type { MoveKind, TaskSummary, Unshared } from "./model";
import type { TaskPort } from "./port";
import { useShare } from "./share";

/**
 * The changes a screen makes of tasks: which are on their way, what
 * failed, and what a change asks back, sharing a page or why a task is
 * handed back. `changed` reads the tasks again, and `removed` hears of
 * one that is gone.
 */
export function useTaskActs(
  port: TaskPort,
  changed: () => void,
  removed: (id: string) => void,
) {
  const [returning, setReturning] = useState<TaskSummary>();
  const [busy, setBusy] = useState<ReadonlySet<string>>(new Set());
  const [failed, setFailed] = useState<{ error: unknown }>();
  const share = useShare((one, link) => port.share(one, link));

  // One change of one task: it shows as on its way at once, and what is
  // drawn after it is what garam then says.
  const act = (id: string, call: () => Promise<void>, after?: () => void) => {
    setFailed(undefined);
    setBusy((was) => new Set(was).add(id));
    void call()
      .then(after, (error: unknown) => setFailed({ error }))
      .finally(() => {
        setBusy((was) => {
          const left = new Set(was);
          left.delete(id);
          return left;
        });
        changed();
      });
  };
  // A task given asks about the pages its assignee cannot read.
  const giving = (id: string, call: () => Promise<readonly Unshared[]>) =>
    act(id, () => call().then((pages) => share.ask(id, pages)));
  const move = (one: TaskSummary, to: MoveKind, assignee?: string) => {
    // A task is handed back with why, which is written first.
    if (to === "return") setReturning(one);
    else giving(one.id, () => port.move(one, to, assignee));
  };
  const handBack = async (one: TaskSummary, note: string) => {
    const pages = await port.move(one, "return", undefined, note);
    share.ask(one.id, pages);
    changed();
  };
  const remove = (one: TaskSummary) =>
    act(
      one.id,
      () => port.remove(one),
      () => removed(one.id),
    );
  return {
    busy,
    failed,
    act,
    giving,
    move,
    remove,
    share,
    handBack,
    returning,
    setReturning,
  };
}
