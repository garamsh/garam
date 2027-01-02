import { BotTasks } from "@garam/design/task-pages/bot-tasks";
import { TaskPagesProvider } from "@garam/design/task-pages/env";
import { useMemo, useState } from "react";

import type { CoworkCore } from "../core/coworkCore";
import { type WorkTaskCalls, workTaskCalls } from "../core/workTasks";
import { useT } from "../i18n";
import { NewTaskHere } from "./NewTaskHere";
import { ownPeople } from "./ownPeople";
import { taskPort } from "./taskPort";
import { useTaskPagesEnv } from "./useTaskPagesEnv";

// The tasks of one bot on its own page, with the window that gives it
// one. A task of an organization names a bot as this PC does.
export function BotTasksHere({
  core,
  org,
  orgName,
  bot,
  openTask,
  openPage,
  calls = workTaskCalls,
}: {
  core: CoworkCore;
  // The organization whose tasks are read beside the person's own,
  // empty for a person in none.
  org: string;
  orgName: string;
  bot: { name: string; called: string };
  openTask: (task: string) => void;
  openPage: (org: string, page: string) => void;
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
        orgName,
        calls,
        () => cowork.taskPeople(),
        () => ownPeople(own, calls),
        ownName,
      ),
    [org, orgName, calls, cowork, own, ownName],
  );
  const { env, picker } = useTaskPagesEnv(cowork, org, openPage);
  const [giving, setGiving] = useState(false);
  const [given, setGiven] = useState(0);
  return (
    <TaskPagesProvider env={env}>
      <BotTasks
        // Read again once a task is given from here.
        key={given}
        port={port}
        bot={{ grn: bot.name, name: bot.called }}
        onOpen={openTask}
        onGive={() => setGiving(true)}
      />
      {picker}
      <NewTaskHere
        core={core}
        org={org}
        orgName={orgName}
        open={giving}
        prefer={[bot.name]}
        close={() => setGiving(false)}
        made={() => setGiven((n) => n + 1)}
        calls={calls}
      />
    </TaskPagesProvider>
  );
}
