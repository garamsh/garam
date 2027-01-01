import type { PageTaskEnv } from "@garam/design/cowork/env/env";
import { TaskPagesProvider } from "@garam/design/task-pages/env";
import { useMemo, useRef, useState } from "react";

import { answeredInTime } from "../core/tasks";
import { type WorkTaskCalls, workTaskCalls } from "../core/workTasks";
import { useT } from "../i18n";
import type { Word } from "../messages.en";
import type { TaskFrameOf } from "../cowork/taskFrame";
import { NewTaskHere } from "./NewTaskHere";
import { ownPeople } from "./ownPeople";
import { taskPort } from "./taskPort";
import { useTaskPagesEnv } from "./useTaskPagesEnv";

type Making = Parameters<PageTaskEnv["make"]>[0] & {
  // Which asking this is: another starts the window afresh.
  asked: number;
  page?: { link: string; title: string };
  made: Parameters<PageTaskEnv["make"]>[1];
};

// A page as a task links it: an organization's, or the reader's own.
const linkOf = (space: string, page: string) =>
  space ? `grn:${space}/iam/document/${page}` : `page/${page}`;

// What a space's documents ask of garam's tasks (ADR-0475), with the
// window a task is written in, which stands beside the page.
export function PageTasksFrame({
  core,
  space,
  spaceName,
  pages,
  titleOf,
  openPage,
  children,
  open,
  calls = workTaskCalls,
}: TaskFrameOf & {
  // Shows a task's screen.
  open: (org: string, task: string) => void;
  calls?: WorkTaskCalls;
}) {
  const t = useT();
  const cowork = useMemo(() => core.coworkSpace(space), [core, space]);
  const own = useMemo(() => core.coworkSpace(""), [core]);
  const ownName = t("taskPages.personal");
  const port = useMemo(
    () =>
      taskPort(
        space,
        spaceName,
        calls,
        () => cowork.people(),
        () => ownPeople(own, calls),
        ownName,
      ),
    [space, spaceName, calls, cowork, own, ownName],
  );
  const [making, setMaking] = useState<Making>();
  const [shown, setShown] = useState(false);
  const asked = useRef(0);
  // What a task's line on a page asks of the shared task parts.
  const parts = useTaskPagesEnv(cowork, space, (_, page) => openPage(page));
  const tasks: PageTaskEnv | undefined = core.tasks
    ? {
        port,
        getPage: (id) => answeredInTime(pages.getPage(id)),
        open: (task) => open(space, task),
        make: (from, made) => {
          // The page the words are of, which the origin names.
          const page = /^(?:page|comment)\/([^/]+)/.exec(from.origin)?.[1];
          setMaking({
            ...from,
            made,
            asked: ++asked.current,
            page: page
              ? {
                  link: linkOf(space, page),
                  title: titleOf(page) || t("cowork.untitled"),
                }
              : undefined,
          });
          setShown(true);
        },
        words: {
          make: t("cowork.task.make" as Word),
          new: t("cowork.task.new" as Word),
          shut: t("cowork.task.shut" as Word),
        },
      }
    : undefined;
  return (
    <TaskPagesProvider env={parts.env}>
      {children(tasks)}
      {parts.picker}
      {making && (
        <NewTaskHere
          key={making.asked}
          core={core}
          org={space}
          orgName={spaceName}
          calls={calls}
          open={shown}
          start={{ title: making.title, text: making.text }}
          links={making.page ? [making.page] : []}
          origin={making.origin}
          close={() => setShown(false)}
          made={(task) => making.made(task)}
        />
      )}
    </TaskPagesProvider>
  );
}
