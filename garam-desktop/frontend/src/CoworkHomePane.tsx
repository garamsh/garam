import { CoworkHome, type HomeRow } from "@garam/design/cowork/home/home";
import type { Page } from "@garam/design/cowork/port/model";

import { statusWord, useDue, usePersonName } from "./CoworkItem";
import { kindIcon } from "./CoworkPicker";
import { type CoworkNode, type Person, TodoStatus } from "./coworkCore";
import { useFormat, useLanguage, useT } from "./i18n";

// The most pages the home lists, as the web's does (ADR-0415).
const LATEST = 20;

// The desktop's data for the shared home of a space: its pages that
// changed last, and the person's schedules and to-dos.
export function HomePane({
  title,
  pages,
  read,
  kindOf,
  people,
  ours,
  schedule,
  todos,
  open,
  newPage,
}: {
  title: string;
  // The space's pages, without tasks and the files under pages.
  pages: Page[];
  read: boolean;
  kindOf: (id: string) => string | undefined;
  people: Person[];
  // An organization's space, whose rows say who changed them.
  ours: boolean;
  schedule: CoworkNode[];
  todos: CoworkNode[];
  open: (id: string) => void;
  newPage: () => void;
}) {
  const t = useT();
  const { spoken } = useLanguage();
  const format = useFormat();
  const due = useDue();
  const nameOf = usePersonName(people);
  const titles = new Map(pages.map((page) => [page.id, page.title]));
  const rows: HomeRow[] = pages
    .filter((page) => !page.drawer && !page.trashed)
    .sort((a, b) => b.at - a.at)
    .slice(0, LATEST)
    .map((page) => ({
      id: page.id,
      icon: kindIcon(kindOf(page.id)),
      title: page.title,
      parent: page.parent ? titles.get(page.parent) : undefined,
      who: ours
        ? (people.find((one) => one.id === page.by)?.name ?? "")
        : undefined,
      at: page.at,
    }));
  return (
    <CoworkHome
      title={title}
      locale={spoken}
      now={new Date()}
      words={{
        newPage: t("cowork.newPage"),
        empty: t("cowork.empty"),
        untitled: t("cowork.untitled"),
        justNow: t("cowork.justNow"),
        mySchedule: t("cowork.mySchedule"),
        myTodos: t("cowork.myTodos"),
        reading: t("cowork.reading"),
      }}
      rows={read ? rows : undefined}
      schedule={schedule.map((node) => ({
        id: node.id,
        title: node.name,
        when: node.schedule
          ? format.dateTime(node.schedule.start, {
              weekday: "short",
              hour: "2-digit",
              minute: "2-digit",
            })
          : "",
        aside: node.parent
          ? node.parent.slice(node.parent.lastIndexOf("/") + 1)
          : "",
      }))}
      todos={todos.map((node) => ({
        id: node.id,
        title: node.name,
        when: due(node.todo?.due),
        aside:
          node.todo?.status === TodoStatus.TodoWaiting ||
          node.todo?.status === TodoStatus.TodoDoing
            ? t(statusWord(node.todo.status))
            : node.todo?.assignee
              ? nameOf(node.todo.assignee)
              : "",
      }))}
      open={(id, className, children) => (
        <button type="button" className={className} onClick={() => open(id)}>
          {children}
        </button>
      )}
      newPage={newPage}
    />
  );
}
