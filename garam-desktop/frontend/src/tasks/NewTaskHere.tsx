import { TaskPagesProvider } from "@garam/design/task-pages/env";
import type { Start } from "@garam/design/task-pages/draft";
import { NewTask } from "@garam/design/task-pages/new-task";
import type { TaskPort } from "@garam/design/task-pages/port";
import { useShare } from "@garam/design/task-pages/share";
import { useMemo } from "react";

import type { CoworkCore } from "../core/coworkCore";
import { type WorkTaskCalls, workTaskCalls } from "../core/workTasks";
import { useT } from "../i18n";
import { ownPeople } from "./ownPeople";
import { taskPort } from "./taskPort";
import { useTaskPagesEnv } from "./useTaskPagesEnv";

export interface NewTaskHereProps {
  core: CoworkCore;
  // The organization the task is made in, empty for the person's own.
  org: string;
  orgName: string;
  open: boolean;
  // What the window holds from the start, and what the task links.
  start?: Start;
  links?: { link: string; title: string }[];
  prefer?: readonly string[];
  // Where the task is made from, as `chat/<message>` or `page/<id>`.
  origin?: string;
  close: () => void;
  made?: (task: string) => void;
  calls?: WorkTaskCalls;
}

// The one window a task is written in, opened from another screen than
// the tasks' own, with the question whether to share what the task
// links. What was written stays while it is closed, so keep it mounted.
export function NewTaskHere(props: NewTaskHereProps) {
  const { core, org, origin, calls = workTaskCalls } = props;
  const t = useT();
  const cowork = useMemo(() => core.coworkSpace(org), [core, org]);
  const own = useMemo(() => core.coworkSpace(""), [core]);
  const ownName = t("taskPages.personal");
  const port = useMemo(
    () =>
      taskPort(
        org,
        props.orgName,
        {
          ...calls,
          create: (space, draft) => calls.create(space, { ...draft, origin }),
        },
        () => cowork.taskPeople(),
        () => ownPeople(own, calls),
        ownName,
      ),
    [org, props.orgName, calls, origin, cowork, own, ownName],
  );
  const { env, picker } = useTaskPagesEnv(cowork, org);
  return (
    <TaskPagesProvider env={env}>
      <Window {...props} port={port} />
      {picker}
    </TaskPagesProvider>
  );
}

function Window({
  port,
  open,
  start,
  links,
  prefer,
  close,
  made,
}: NewTaskHereProps & { port: TaskPort }) {
  const share = useShare((task, link) => port.share(task, link));
  return (
    <>
      <NewTask
        port={port}
        open={open}
        start={start}
        links={links}
        prefer={prefer}
        close={close}
        made={(task, unshared) => {
          made?.(task);
          share.ask(task, unshared);
        }}
      />
      {share.question}
    </>
  );
}
