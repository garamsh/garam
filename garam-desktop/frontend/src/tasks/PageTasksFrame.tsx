import type { PageTaskEnv } from "@garam/design/cowork/env/env";
import type { PageTaskPort } from "@garam/design/page-tasks/port";
import { TaskPagesProvider } from "@garam/design/task-pages/env";
import type { TaskPort } from "@garam/design/task-pages/port";
import { useShare } from "@garam/design/task-pages/share";
import { TaskSide } from "@garam/design/task-pages/side";
import { type RefObject, useEffect, useMemo, useRef, useState } from "react";

import { answeredInTime } from "../core/tasks";
import { type WorkTaskCalls, workTaskCalls } from "../core/workTasks";
import { useT } from "../i18n";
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

type Ask = ReturnType<typeof useShare>["ask"];

// The share question, which is drawn inside the task parts' words.
function Sharing({ port, ask }: { port: TaskPort; ask: RefObject<Ask> }) {
  const share = useShare((task, link) => port.share(task, link));
  useEffect(() => {
    ask.current = share.ask;
  });
  return share.question;
}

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
  newFrame,
}: TaskFrameOf & {
  // A task opens beside the page, not on a screen of its own.
  newFrame?: boolean;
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
        () => cowork.taskPeople(),
        () => ownPeople(own, calls),
        ownName,
      ),
    [space, spaceName, calls, cowork, own, ownName],
  );
  const [making, setMaking] = useState<Making>();
  const [shown, setShown] = useState(false);
  const asked = useRef(0);
  // The task open beside the page.
  const [beside, setBeside] = useState("");
  // What a task's line on a page asks of the shared task parts.
  const parts = useTaskPagesEnv(cowork, space, (_, page) => openPage(page));
  // Asks whether to share the page with whom a line was given to.
  const ask = useRef<Ask>(() => {});
  // The lines of a page, and giving one, are the new frame's.
  const pagePort = useMemo<PageTaskPort>(() => {
    if (!newFrame || !port.lines) return { ...port, lines: undefined };
    return {
      ...port,
      holders: () => port.people(false),
      assign: async ({ page, title, holders }) => {
        const id = crypto.randomUUID();
        const [assignee, ...helpers] = holders;
        const unshared = await port.create({
          id,
          title,
          assignee,
          helpers,
          madeIn: page.id,
          links: [linkOf(space, page.id)],
          buttons: [],
        });
        ask.current(id, unshared);
        return id;
      },
    };
  }, [port, newFrame, space]);
  const tasks: PageTaskEnv | undefined = core.tasks
    ? {
        port: pagePort,
        getPage: (id) => answeredInTime(pages.getPage(id)),
        open: (task) => (newFrame ? setBeside(task) : open(space, task)),
        make: (from, made) => {
          // The page the words are of, which the origin names.
          const page = /^(?:page|comment)\/([^/]+)/.exec(from.origin)?.[1];
          const mine = ++asked.current;
          const show = (title?: string) => {
            // A later asking has the window.
            if (mine !== asked.current) return;
            setMaking({
              ...from,
              made,
              asked: mine,
              page: page
                ? {
                    link: linkOf(space, page),
                    title: title || titleOf(page) || t("cowork.untitled"),
                  }
                : undefined,
            });
            setShown(true);
          };
          if (!page) return show();
          // The page's own title: the tree's is the one it was listed
          // with.
          answeredInTime(pages.getPage(page)).then(
            (read) => show(read.title),
            () => show(),
          );
        },
        words: {
          make: t("cowork.task.task.make"),
          new: t("cowork.task.task.new"),
          shut: t("cowork.task.task.shut"),
        },
      }
    : undefined;
  return (
    <TaskPagesProvider env={parts.env}>
      {/* The same two holders whether or not a task is open, so the page
          is not drawn afresh as one opens. */}
      <div
        className={beside ? "relative flex min-h-0 min-w-0 flex-1" : "contents"}
      >
        <div
          className={
            beside ? "flex min-h-0 min-w-0 flex-1 flex-col" : "contents"
          }
        >
          {children(tasks)}
        </div>
        {beside && (
          <TaskSide
            port={port}
            id={beside}
            resizeLabel={t("chatPanel.resize")}
            close={() => setBeside("")}
          />
        )}
      </div>
      {parts.picker}
      <Sharing port={port} ask={ask} />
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
