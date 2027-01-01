import { useHeld } from "@garam/design/hooks/use-held";
import { TaskPagesProvider } from "@garam/design/task-pages/env";
import { TasksScreen } from "@garam/design/task-pages/screen";
import { useEffect, useMemo } from "react";

import type { CoworkCore } from "../core/coworkCore";
import { type WorkTaskCalls, workTaskCalls } from "../core/workTasks";
import { useT } from "../i18n";
import { ownPeople } from "./ownPeople";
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
        () => cowork.people(),
        () => ownPeople(own, calls),
        ownName,
      ),
    [org, name, calls, cowork, own, ownName],
  );
  const [open, choose] = useHeld({ org, screen: "tasks" }, "");
  useEffect(() => {
    if (!opened) return;
    choose(opened);
    seen?.();
  }, [opened, choose, seen]);
  const { env, picker } = useTaskPagesEnv(cowork, org, openPage);
  return (
    <TaskPagesProvider env={env}>
      <TasksScreen
        port={port}
        task={open || undefined}
        choose={(id) => choose(id ?? "")}
      />
      {picker}
    </TaskPagesProvider>
  );
}
