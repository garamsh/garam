import { useHeld } from "@garam/design/hooks/use-held";
import {
  type TaskPagesEnv,
  TaskPagesProvider,
} from "@garam/design/task-pages/env";
import { TasksScreen } from "@garam/design/task-pages/screen";
import { useEffect, useMemo } from "react";

import type { CoworkCore } from "../core/coworkCore";
import { type WorkTaskCalls, workTaskCalls } from "../core/workTasks";
import { useT } from "../i18n";
import { ownPeople } from "./ownPeople";
import { TaskErrand } from "./TaskErrand";
import { taskPort } from "./taskPort";
import { useTaskPagesEnv } from "./useTaskPagesEnv";

// An organization's tasks (ADR-0475) with the person's own beside them,
// the screens the phone draws too. `org` is empty for a person in no
// organization, who has their own alone.
export function TasksPage({
  core,
  org,
  name,
  openPage,
  opened,
  seen,
  calls = workTaskCalls,
  leftOut,
  board,
  write,
  written,
}: {
  core: CoworkCore;
  org: string;
  name: string;
  openPage: (org: string, page: string) => void;
  // The task another screen opened this one on, and what hears that it
  // is shown.
  opened?: string;
  seen?: () => void;
  calls?: WorkTaskCalls;
  // This PC has a bot of an engine no task of an organization goes to.
  leftOut?: boolean;
  // Drawn as a tab of the Cowork screen, and asked there for a new task.
  board?: boolean;
  write?: boolean;
  written?: () => void;
}) {
  const t = useT();
  const cowork = useMemo(() => core.coworkSpace(org), [core, org]);
  const own = useMemo(() => core.coworkSpace(""), [core]);
  const ownName = t("taskPages.personal");
  const port = useMemo(
    () =>
      taskPort(
        org,
        name,
        calls,
        () => cowork.taskPeople(),
        () => ownPeople(own, calls),
        ownName,
        board && org ? () => cowork.tree() : undefined,
      ),
    [org, name, calls, cowork, own, ownName, board],
  );
  const [open, choose] = useHeld({ org, screen: "tasks" }, "");
  useEffect(() => {
    if (!opened) return;
    choose(opened);
    seen?.();
  }, [opened, choose, seen]);
  const { env, picker } = useTaskPagesEnv(cowork, org, openPage);
  // The errand with a bot is this app's own, drawn under a task of an
  // organization.
  const withErrand = useMemo(
    (): TaskPagesEnv => ({
      ...env,
      leftOut: org && leftOut ? t("assign.leftOut") : undefined,
      errand: (task, changed) => {
        const read = port.errandTask(task.id);
        return (
          !!read?.org &&
          core.tasks && (
            <TaskErrand
              core={core}
              calls={core.tasks}
              task={read}
              changed={changed}
              openPage={openPage}
            />
          )
        );
      },
    }),
    [env, core, port, openPage, org, leftOut, t],
  );
  return (
    <TaskPagesProvider env={withErrand}>
      <TasksScreen
        port={port}
        task={open || undefined}
        choose={(id) => choose(id ?? "")}
        board={board}
        write={write}
        written={written}
      />
      {picker}
    </TaskPagesProvider>
  );
}
