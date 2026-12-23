import { CalendarIcon, SquareCheckBigIcon } from "lucide-react";

import { statusWord, useDue, usePersonName } from "./CoworkItem";
import { type CoworkNode, type Person, TodoStatus } from "./coworkCore";
import { useFormat, useT } from "./i18n";
import type { Word } from "./messages.en";

export interface Agenda {
  schedule: CoworkNode[];
  todos: CoworkNode[];
}

// The home's two cards: the person's schedules by their start, and
// their to-dos by their due date, from the whole space, three of each.
export function AgendaCards({
  agenda,
  people,
  open,
}: {
  agenda: Agenda;
  people: Person[];
  open: (n: CoworkNode) => void;
}) {
  const t = useT();
  const format = useFormat();
  const due = useDue();
  const nameOf = usePersonName(people);
  const card = (
    rows: CoworkNode[],
    Icon: typeof CalendarIcon,
    title: Word,
    none: Word,
    when: (n: CoworkNode) => string,
    aside: (n: CoworkNode) => string,
  ) => {
    // A card whose rows have no time keeps no column for one.
    const timed = rows.some((n) => when(n) !== "");
    return (
      <section className="flex flex-col gap-2 rounded-xl border p-4">
        <h2 className="flex items-center gap-2 text-sm font-semibold">
          <Icon aria-hidden className="size-4" />
          {t(title)}
        </h2>
        {rows.length === 0 ? (
          <p className="text-sm text-muted-foreground">{t(none)}</p>
        ) : (
          <ul className="flex flex-col gap-1">
            {rows.slice(0, 3).map((n) => (
              <li key={n.id}>
                <button
                  type="button"
                  onClick={() => open(n)}
                  className="flex w-full items-baseline gap-3 text-left text-sm hover:underline"
                >
                  {timed && (
                    <span className="w-28 shrink-0 text-muted-foreground">
                      {when(n)}
                    </span>
                  )}
                  <span className="min-w-0 flex-1 truncate font-semibold">
                    {n.name}
                  </span>
                  <span className="shrink-0 text-xs text-muted-foreground">
                    {aside(n)}
                  </span>
                </button>
              </li>
            ))}
          </ul>
        )}
      </section>
    );
  };
  return (
    <div className="grid grid-cols-2 gap-3">
      {card(
        agenda.schedule,
        CalendarIcon,
        "cowork.mySchedule",
        "cowork.noSchedule",
        (n) =>
          n.schedule
            ? format.dateTime(n.schedule.start, {
                weekday: "short",
                hour: "2-digit",
                minute: "2-digit",
              })
            : "",
        (n) => (n.parent ? n.parent.slice(n.parent.lastIndexOf("/") + 1) : ""),
      )}
      {card(
        agenda.todos,
        SquareCheckBigIcon,
        "cowork.myTodos",
        "cowork.noTodos",
        (n) => due(n.todo?.due),
        (n) =>
          n.todo?.status === TodoStatus.TodoWaiting ||
          n.todo?.status === TodoStatus.TodoDoing
            ? t(statusWord(n.todo.status))
            : n.todo?.assignee
              ? nameOf(n.todo.assignee)
              : "",
      )}
    </div>
  );
}
