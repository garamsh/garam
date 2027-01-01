import { useHeld } from "@garam/design/hooks/use-held";
import { TaskPagesProvider } from "@garam/design/task-pages/env";
import { TasksScreen } from "@garam/design/task-pages/screen";
import type { Word as TaskWord } from "@garam/design/task-pages/words";
import { useEffect, useMemo, useState } from "react";

import type { CoworkCore, CoworkNode } from "../core/coworkCore";
import { type WorkTaskCalls, workTaskCalls } from "../core/workTasks";
import { useFormat, useLanguage, useT } from "../i18n";
import { message } from "../lib/message";
import { PagePicker } from "../cowork/PagePicker";
import { TaskErrand } from "./TaskErrand";
import { taskPort } from "./taskPort";

// A page of an organization, as a task links one.
const PAGE = /^grn:([^/]+)\/iam\/document\/([^#]+)/;

const DAY = 24 * 60 * 60 * 1000;

// The days from today to the day of `at`, in this PC's time.
const daysFrom = (at: Date) =>
  Math.round(
    (new Date(at).setHours(0, 0, 0, 0) - new Date().setHours(0, 0, 0, 0)) / DAY,
  );

// A page of the person's own, as a task of theirs links one.
const OWN_PAGE = /^page\/([^/]+)$/;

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
  const { spoken } = useLanguage();
  const format = useFormat();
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
        () => own.people(),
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
  // What waits on the page being picked.
  const [picking, setPicking] = useState<{
    done: (page?: CoworkNode) => void;
  }>();
  const env = useMemo(() => {
    const near = new Intl.RelativeTimeFormat(spoken, { numeric: "auto" });
    const day = (at: Date) => {
      const from = daysFrom(at);
      if (from === 0 || from === -1) return near.format(from, "day");
      const year = at.getFullYear() !== new Date().getFullYear();
      return format.date(at, {
        year: year ? "numeric" : undefined,
        month: "short",
        day: "numeric",
      });
    };
    return {
      t: (word: TaskWord, values?: Record<string, string>) => t(word, values),
      when: (at: string) => {
        const then = new Date(at);
        return daysFrom(then) === 0
          ? format.time(then, { hour: "2-digit", minute: "2-digit" })
          : day(then);
      },
      // A day is a day here, not an instant of another time zone's.
      due: (due: string) =>
        day(new Date(due.length === 10 ? `${due}T00:00:00` : due)),
      language: spoken,
      why: (error: unknown) => message(error, t),
      errand: (task: { id: string }, changed: () => void) => {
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
      openLink: (link: string) => {
        const page = PAGE.exec(link);
        if (page) openPage(page[1]!, page[2]!);
        const mine = OWN_PAGE.exec(link);
        if (mine) openPage("", mine[1]!);
      },
      pickDocument: org
        ? () =>
            new Promise<{ link: string; title: string } | undefined>((picked) =>
              setPicking({
                done: (page) => {
                  setPicking(undefined);
                  picked(
                    page && {
                      link: `grn:${org}/iam/document/${page.id}`,
                      title: page.name,
                    },
                  );
                },
              }),
            )
        : undefined,
    };
  }, [t, spoken, format, org, openPage, core, port]);
  return (
    <TaskPagesProvider env={env}>
      <TasksScreen
        port={port}
        task={open || undefined}
        choose={(id) => choose(id ?? "")}
      />
      {picking && <PagePicker cowork={cowork} choose={picking.done} />}
    </TaskPagesProvider>
  );
}
