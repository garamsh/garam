import type { PageTaskEnv } from "@garam/design/cowork/env/env";
import type { CoworkPort } from "@garam/design/cowork/port/port";
import { type ReactNode, useMemo, useRef, useState } from "react";

import type { CoworkCore } from "../core/coworkCore";
import { answeredInTime } from "../core/tasks";
import { type WorkTaskCalls, workTaskCalls } from "../core/workTasks";
import { useT } from "../i18n";
import type { Word } from "../messages.en";
import { NewTaskHere } from "../tasks/NewTaskHere";
import { ownPeople } from "../tasks/ownPeople";
import { taskPort } from "../tasks/taskPort";

type Making = Parameters<PageTaskEnv["make"]>[0] & {
  // Which asking this is: another starts the window afresh.
  asked: number;
  page?: { link: string; title: string };
  made: Parameters<PageTaskEnv["make"]>[1];
};

// A page as a task links it: an organization's, or the reader's own.
const linkOf = (space: string, page: string) =>
  space ? `grn:${space}/iam/document/${page}` : `page/${page}`;

// What a space's documents ask of garam's tasks (ADR-0475), undefined
// where the core keeps none, and the window a task is written in, which
// stands beside the page.
export function usePageTasks({
  core,
  space,
  spaceName,
  pages,
  titleOf,
  open,
  calls = workTaskCalls,
}: {
  core: CoworkCore;
  // The organization's id, empty for the person's own space.
  space: string;
  spaceName: string;
  pages: Pick<CoworkPort, "getPage">;
  titleOf: (page: string) => string | undefined;
  // Shows a task's screen; absent where no screen does.
  open?: (org: string, task: string) => void;
  calls?: WorkTaskCalls;
}): { tasks: PageTaskEnv | undefined; window: ReactNode } {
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
  const tasks: PageTaskEnv | undefined =
    core.tasks && open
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
  return {
    tasks,
    window: making && (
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
    ),
  };
}
