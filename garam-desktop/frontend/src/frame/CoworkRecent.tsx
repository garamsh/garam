import {
  FirstUse,
  ListBar,
  type ListKind,
  type ListOrder,
  RecentList,
  type RecentRow,
} from "@garam/design/cowork/home/recent";
import { CircleCheckIcon, CircleIcon, ContrastIcon } from "lucide-react";
import { useCallback, useMemo, useState } from "react";

import type { CoworkCore, Person, StoredPage } from "../core/coworkCore";
import { type WorkTaskCalls, workTaskCalls } from "../core/workTasks";
import { kindIcon } from "../cowork/CoworkPicker";
import { useLocale, useT } from "../i18n";
import { useRead } from "../lib/useRead";

// The most rows the tab lists, as the home of a space does (ADR-0415).
const LATEST = 20;

// A space of the list: the organization's ID, or empty for the person's
// own, and what it is called.
export interface RecentSpace {
  id: string;
  name: string;
}

// A page as a task links it.
const linkOf = (space: string, page: string) =>
  space ? `grn:${space}/iam/document/${page}` : `page/${page}`;

// What changed last across the person's documents and the
// organization's: pages, files, and the tasks that stand on no page.
// With `all`, every page and file instead, to narrow and order.
export function CoworkRecent({
  core,
  spaces,
  openPage,
  openTask,
  newDocument,
  giveTask,
  all,
  calls = workTaskCalls,
}: {
  core: CoworkCore;
  spaces: readonly RecentSpace[];
  openPage: (space: string, page: string) => void;
  openTask: (space: string, task: string) => void;
  /** Makes a page among the person's own documents. */
  newDocument: () => void;
  giveTask?: () => void;
  all?: boolean;
  calls?: WorkTaskCalls;
}) {
  const t = useT();
  const locale = useLocale();
  const [kind, setKind] = useState<ListKind>("all");
  const [order, setOrder] = useState<ListOrder>("changed");
  // The spaces as one value, so a read keeps its identity.
  const ids = spaces.map((one) => one.id).join("\n");
  const read = useCallback(async () => {
    const own = ids.split("\n");
    // A space or a side of the tasks that cannot be read is left out:
    // its own screen says why.
    const [pages, people, open, done] = await Promise.all([
      Promise.allSettled(
        own.map((id) => core.coworkSpace(id).pages.list(false)),
      ),
      Promise.allSettled(own.map((id) => core.coworkSpace(id).taskPeople())),
      calls.list(false).catch(() => undefined),
      calls.list(true).catch(() => undefined),
    ]);
    if (pages.every((one) => one.status === "rejected"))
      throw (pages[0] as PromiseRejectedResult).reason;
    return {
      pages: pages.flatMap((one, i) =>
        one.status === "fulfilled"
          ? [{ space: own[i]!, pages: one.value.pages }]
          : [],
      ),
      people: people.flatMap((one) =>
        one.status === "fulfilled" ? one.value : [],
      ),
      tasks: [...(open?.tasks ?? []), ...(done?.tasks ?? [])].filter((task) =>
        own.includes(task.org),
      ),
    };
  }, [core, ids, calls]);
  const { data, failure, refresh } = useRead(read);
  const names = useMemo(
    () => new Map(spaces.map((one) => [one.id, one.name])),
    [spaces],
  );

  const every = data && rowsOf();
  const rows =
    every &&
    (all
      ? every
          .filter((row) => row.key.startsWith("page:"))
          .filter((row) => kind === "all" || (kind === "files") === !!row.file)
          .sort((a, b) =>
            order === "title" ? a.title.localeCompare(b.title, locale) : 0,
          )
      : every.slice(0, LATEST));

  function rowsOf(): RecentRow[] {
    const { pages, people, tasks } = data!;
    const known = new Map<string, Person>(people.map((one) => [one.id, one]));
    const faceOf = (id: string, name: string, bot: boolean) => ({
      id,
      name: known.get(id)?.name ?? name,
      bot,
      look: known.get(id)?.look ?? undefined,
    });
    const onPage = new Set<string>();
    const listed = pages.flatMap(({ space, pages: all }) => {
      const titles = new Map(all.map((page) => [page.id, page.title]));
      return all
        .filter((page) => !isFolder(page) && !page.trashedAt)
        .map((page): RecentRow => {
          const link = linkOf(space, page.id);
          const its = tasks.filter((task) => task.links?.includes(link));
          for (const task of its) onPage.add(task.id);
          const who = its.length
            ? its.map((task) =>
                faceOf(task.assignee.id, task.assignee.name, task.assignee.bot),
              )
            : [known.get(page.editor)].flatMap((one) =>
                one ? [faceOf(one.id, one.name, one.bot)] : [],
              );
          const parent = page.parent && titles.get(page.parent);
          return {
            key: `page:${space}:${page.id}`,
            icon: page.file ? kindIcon("file") : kindIcon(page.kind),
            title: page.title,
            file: !!page.file,
            line: its.length
              ? t("frame.progress", {
                  total: its.length,
                  done: its.filter((task) => task.doneAt).length,
                })
              : [names.get(space), parent].filter(Boolean).join(", "),
            faces: [...new Map(who.map((one) => [one.id, one])).values()],
            at: its.reduce(
              (latest, task) =>
                Date.parse(task.last.at) > Date.parse(latest)
                  ? task.last.at
                  : latest,
              page.changedAt,
            ),
            open: () => openPage(space, page.id),
          };
        });
    });
    const alone = tasks
      .filter((task) => !onPage.has(task.id))
      .map((task): RecentRow => ({
        key: `task:${task.id}`,
        icon: task.doneAt
          ? CircleCheckIcon
          : task.stage === "working"
            ? ContrastIcon
            : CircleIcon,
        title: task.title,
        line: task.origin?.startsWith("chat/")
          ? t("frame.fromChat", { name: task.assignee.name })
          : (names.get(task.org) ?? ""),
        faces: [
          faceOf(task.assignee.id, task.assignee.name, task.assignee.bot),
        ],
        at: task.last.at,
        open: () => openTask(task.org, task.id),
      }));
    return [...listed, ...alone].sort(
      (a, b) => Date.parse(String(b.at)) - Date.parse(String(a.at)),
    );
  }

  return (
    <div className="mx-auto flex w-full max-w-220 flex-col px-10 pt-2 pb-6">
      {failure && !rows && (
        <p role="alert" className="text-xs text-danger">
          {t("cowork.readFailed", { reason: failure })}
        </p>
      )}
      {all && every && every.length > 0 && (
        <ListBar
          words={{
            kind: t("frame.kind"),
            all: t("frame.kindAll"),
            pages: t("frame.kindPages"),
            files: t("frame.kindFiles"),
            order: t("frame.order"),
            changed: t("frame.orderChanged"),
            title: t("frame.orderTitle"),
          }}
          kind={kind}
          onKind={setKind}
          order={order}
          onOrder={setOrder}
        />
      )}
      <RecentList
        words={{
          untitled: t("cowork.untitled"),
          justNow: t("cowork.justNow"),
          reading: t("cowork.reading"),
        }}
        locale={locale}
        rows={rows}
        failed={failure !== undefined}
        again={refresh}
        first={
          <FirstUse
            words={{
              title: t("frame.firstTitle"),
              about: t("frame.firstAbout"),
              document: t("frame.firstDocument"),
              task: t("frame.giveTask"),
            }}
            onDocument={newDocument}
            onTask={giveTask}
          />
        }
      />
    </div>
  );
}

const isFolder = (page: StoredPage) =>
  page.kind === "page" && page.sheet?.folder === true;
