import { Button } from "@garam/design/ui/button";
import { XIcon } from "lucide-react";
import { useState } from "react";

import {
  type CoworkNode,
  NodeType,
  type Person,
  RunOutcome,
  type Schedule,
  type Todo,
  TodoStatus,
} from "./cowork";
import { useFormat, useT } from "./i18n";
import type { Word } from "./messages.en";

// A schedule's and a to-do's own fields (ADR-0294): what the views show
// of them and the node screen's form that changes them.

export const STATUSES = [
  TodoStatus.TodoPlanned,
  TodoStatus.TodoDoing,
  TodoStatus.TodoWaiting,
  TodoStatus.TodoDone,
];

export const statusWord = (status: TodoStatus) =>
  `cowork.status.${status}` as Word;

// Names the one an ID is: "You" for the person reading, the name the
// space gives them, or the ID where it lists no one by it.
export function usePersonName(people: Person[]) {
  const t = useT();
  return (id: string) => {
    const one = people.find((p) => p.id === id);
    if (one?.you) return t("cowork.you");
    return one?.name || id;
  };
}

// The day a node stands on in a calendar: a schedule's start, a
// to-do's due date, as YYYY-MM-DD in this PC's time; empty where it has
// none.
export function dayOfItem(n: CoworkNode) {
  if (n.type === NodeType.NodeSchedule && n.schedule)
    return localDay(n.schedule.start);
  if (n.type === NodeType.NodeTodo && n.todo?.due) return n.todo.due;
  return "";
}

const pad = (n: number) => String(n).padStart(2, "0");

function localDay(at: string) {
  const d = new Date(at);
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
}

// An instant as a datetime-local input holds it, in this PC's time.
function localInput(at: string | null | undefined) {
  if (!at) return "";
  const d = new Date(at);
  return `${localDay(at)}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

// What a datetime-local input holds, as the instant the API takes.
const instant = (value: string) => new Date(value).toISOString();

// A schedule's time, as a cell shows it.
export function useScheduleTime() {
  const format = useFormat();
  return (s: Schedule) => {
    const start = format.dateTime(s.start, {
      weekday: "short",
      month: "short",
      day: "numeric",
      hour: "2-digit",
      minute: "2-digit",
    });
    return s.end
      ? `${start} – ${format.time(s.end, { hour: "2-digit", minute: "2-digit" })}`
      : start;
  };
}

// A due date, as a cell shows it.
export function useDue() {
  const format = useFormat();
  return (due: string | undefined) =>
    due
      ? format.date(`${due}T00:00:00`, {
          weekday: "short",
          month: "short",
          day: "numeric",
        })
      : "";
}

// The fields of a schedule or a to-do, changed whole on Save; a to-do
// is also marked done in one press. Anything else has none.
export function ItemFields({
  node,
  people,
  rooms,
  change,
}: {
  node: CoworkNode;
  people: Person[];
  // The space's chat rooms, which a schedule can be held in.
  rooms: CoworkNode[];
  change: (item: { schedule?: Schedule; todo?: Todo }) => Promise<unknown>;
}) {
  if (node.type === NodeType.NodeSchedule && node.schedule)
    return (
      <ScheduleFields
        schedule={node.schedule}
        people={people}
        rooms={rooms}
        save={(schedule) => change({ schedule })}
      />
    );
  if (node.type === NodeType.NodeTodo && node.todo)
    return (
      <TodoFields
        todo={node.todo}
        people={people}
        save={(todo) => change({ todo })}
      />
    );
  return null;
}

const label = "text-muted-foreground";
const input =
  "h-8 rounded-md border bg-background px-2 text-sm disabled:opacity-50";

function ScheduleFields({
  schedule,
  people,
  rooms,
  save,
}: {
  schedule: Schedule;
  people: Person[];
  rooms: CoworkNode[];
  save: (schedule: Schedule) => Promise<unknown>;
}) {
  const t = useT();
  const nameOf = usePersonName(people);
  const [start, setStart] = useState(localInput(schedule.start));
  const [end, setEnd] = useState(localInput(schedule.end));
  const [attendees, setAttendees] = useState(schedule.attendees ?? []);
  const [room, setRoom] = useState(schedule.room ?? "");
  const [saving, setSaving] = useState(false);
  const others = people.filter((p) => !attendees.includes(p.id));
  return (
    <form
      aria-label={t("cowork.type.schedule")}
      className="grid grid-cols-[10rem_1fr] items-center gap-x-4 gap-y-2 text-sm"
      onSubmit={(e) => {
        e.preventDefault();
        if (!start) return;
        setSaving(true);
        void save({
          start: instant(start),
          end: end ? instant(end) : null,
          attendees,
          room,
        })
          .catch(() => undefined)
          .finally(() => setSaving(false));
      }}
    >
      <label htmlFor="cowork-start" className={label}>
        {t("cowork.start")}
      </label>
      <input
        id="cowork-start"
        type="datetime-local"
        required
        value={start}
        onChange={(e) => setStart(e.target.value)}
        className={input}
      />
      <label htmlFor="cowork-end" className={label}>
        {t("cowork.end")}
      </label>
      <input
        id="cowork-end"
        type="datetime-local"
        value={end}
        min={start}
        onChange={(e) => setEnd(e.target.value)}
        className={input}
      />
      <span className={label}>{t("cowork.column.attendees")}</span>
      <div className="flex flex-wrap items-center gap-1">
        {attendees.map((id) => (
          <span
            key={id}
            className="flex items-center gap-1 rounded-full bg-muted px-2 py-0.5"
          >
            {nameOf(id)}
            <button
              type="button"
              aria-label={t("cowork.removeAttendee", { name: nameOf(id) })}
              onClick={() =>
                setAttendees((was) => was.filter((one) => one !== id))
              }
            >
              <XIcon aria-hidden className="size-3" />
            </button>
          </span>
        ))}
        {others.length > 0 && (
          <select
            aria-label={t("cowork.addAttendee")}
            value=""
            onChange={(e) =>
              e.target.value && setAttendees((was) => [...was, e.target.value])
            }
            className={input}
          >
            <option value="">{t("cowork.addAttendee")}</option>
            {others.map((p) => (
              <option key={p.id} value={p.id}>
                {nameOf(p.id)}
              </option>
            ))}
          </select>
        )}
      </div>
      <label htmlFor="cowork-room" className={label}>
        {t("cowork.column.room")}
      </label>
      <select
        id="cowork-room"
        value={room}
        onChange={(e) => setRoom(e.target.value)}
        className={input}
      >
        <option value="">{t("cowork.noRoom")}</option>
        {rooms.map((r) => (
          <option key={r.id} value={r.id}>
            {r.path}
          </option>
        ))}
      </select>
      <span />
      <div>
        <Button type="submit" size="sm" disabled={saving}>
          {t("cowork.save")}
        </Button>
      </div>
    </form>
  );
}

function TodoFields({
  todo,
  people,
  save,
}: {
  todo: Todo;
  people: Person[];
  save: (todo: Todo) => Promise<unknown>;
}) {
  const t = useT();
  const format = useFormat();
  const nameOf = usePersonName(people);
  const [assignee, setAssignee] = useState(todo.assignee ?? "");
  const [status, setStatus] = useState(todo.status);
  const [due, setDue] = useState(todo.due ?? "");
  const [saving, setSaving] = useState(false);
  const bot = people.find((p) => p.id === assignee)?.bot ?? false;
  // Only a person is accountable: a to-do given to a bot keeps the one
  // who answered for it, and one given to a person makes them so.
  const accountable = assignee && !bot ? assignee : todo.accountable;
  const write = (next: Partial<Todo>) => {
    setSaving(true);
    void save({
      ...todo,
      assignee,
      accountable,
      status,
      due,
      runs: null,
      ...next,
    })
      .catch(() => undefined)
      .finally(() => setSaving(false));
  };
  const runs = todo.runs ?? [];
  return (
    <div className="flex flex-col gap-4">
      <form
        aria-label={t("cowork.type.todo")}
        className="grid grid-cols-[10rem_1fr] items-center gap-x-4 gap-y-2 text-sm"
        onSubmit={(e) => {
          e.preventDefault();
          write({});
        }}
      >
        <label htmlFor="cowork-assignee" className={label}>
          {t("cowork.column.assignee")}
        </label>
        <select
          id="cowork-assignee"
          value={assignee}
          onChange={(e) => setAssignee(e.target.value)}
          className={input}
        >
          <option value="">{t("cowork.nobody")}</option>
          {people.map((p) => (
            <option key={p.id} value={p.id}>
              {nameOf(p.id)}
            </option>
          ))}
        </select>
        <span className={label}>{t("cowork.accountable")}</span>
        <span title={t("cowork.accountableHint")}>
          {accountable ? nameOf(accountable) : ""}
        </span>
        <label htmlFor="cowork-status" className={label}>
          {t("cowork.column.status")}
        </label>
        <select
          id="cowork-status"
          value={status}
          onChange={(e) => setStatus(e.target.value as TodoStatus)}
          className={input}
        >
          {STATUSES.map((one) => (
            <option key={one} value={one}>
              {t(statusWord(one))}
            </option>
          ))}
        </select>
        <label htmlFor="cowork-due" className={label}>
          {t("cowork.column.due")}
        </label>
        <input
          id="cowork-due"
          type="date"
          value={due}
          onChange={(e) => setDue(e.target.value)}
          className={input}
        />
        <span />
        <div className="flex gap-2">
          <Button type="submit" size="sm" disabled={saving}>
            {t("cowork.save")}
          </Button>
          {todo.status !== TodoStatus.TodoDone && (
            <Button
              type="button"
              size="sm"
              variant="outline"
              disabled={saving}
              onClick={() => write({ status: TodoStatus.TodoDone })}
            >
              {t("cowork.complete")}
            </Button>
          )}
        </div>
      </form>
      <section className="flex flex-col gap-1 text-sm">
        <h2 className="font-semibold">{t("cowork.runs")}</h2>
        {runs.length === 0 ? (
          <p className="text-muted-foreground">{t("cowork.noRuns")}</p>
        ) : (
          <ol aria-label={t("cowork.runs")} className="flex flex-col gap-1">
            {[...runs].reverse().map((run) => (
              <li key={`${run.bot}-${run.at}`} className="flex gap-3">
                <span className="w-40 shrink-0 text-muted-foreground">
                  {format.dateTime(run.at, {
                    dateStyle: "medium",
                    timeStyle: "short",
                  })}
                </span>
                <span className="font-semibold">{nameOf(run.bot)}</span>
                <span
                  className={
                    run.outcome === RunOutcome.RunFailed ? "text-danger" : ""
                  }
                >
                  {t(`cowork.run.${run.outcome}` as Word)}
                </span>
                {run.note && (
                  <span className="min-w-0 flex-1 truncate">{run.note}</span>
                )}
              </li>
            ))}
          </ol>
        )}
      </section>
    </div>
  );
}
