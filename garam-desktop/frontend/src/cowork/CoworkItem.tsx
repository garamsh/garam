import { useHanded } from "@garam/design/hooks/use-handed";
import { useName } from "@garam/design/cowork/env/env";
import { DateField } from "@garam/design/ui/date-field";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@garam/design/ui/select";
import { Button } from "@garam/design/ui/button";
import { CheckIcon, XIcon } from "lucide-react";
import { useEffect, useState } from "react";

import { TIME_OF_DAY, TimeField } from "../components/TimeField";

import {
  type CoworkNode,
  NodeType,
  type Person,
  RunOutcome,
  type Schedule,
  type Todo,
  TodoStatus,
} from "../core/coworkCore";
import { useFormat, useLanguage, useT } from "../i18n";
import type { Word } from "../messages.en";

// A schedule's and a to-do's own fields (ADR-0294): what the views show
// of them and the node screen's form that changes them.

export const STATUSES = [
  TodoStatus.TodoPlanned,
  TodoStatus.TodoDoing,
  TodoStatus.TodoWaiting,
  TodoStatus.TodoReview,
  TodoStatus.TodoDone,
];

export const statusWord = (status: TodoStatus) =>
  `cowork.status.${status}` as Word;

// Names the one an ID is: "You" for the person reading, the name the
// space gives them, or what the shared screens say of an ID the space
// lists no one by.
export function usePersonName(people: Person[]) {
  const t = useT();
  const other = useName();
  return (id: string) => {
    const one = people.find((p) => p.id === id);
    if (one?.you) return t("cowork.you");
    return one?.name || other(id);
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

// An instant as a schedule's fields hold it, "YYYY-MM-DDTHH:MM" in this
// PC's time.
function localInput(at: string | null | undefined) {
  if (!at) return "";
  const d = new Date(at);
  return `${localDay(at)}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

// What the fields hold, as the instant the API takes.
const instant = (value: string) => new Date(value).toISOString();

// The day and the time of what the fields hold, either of which may not
// be written yet.
const partsOf = (value: string) => {
  const [day = "", time = ""] = value.split("T");
  return { day, time };
};
const joined = (day: string, time: string) =>
  day || time ? `${day}T${time}` : "";
const whole = (value: string) => {
  const { day, time } = partsOf(value);
  return !!day && TIME_OF_DAY.test(time);
};

// A day and a time of day on a 24-hour clock. The system's own field
// for both writes the hour as the system's language has it.
function DayAndTime({
  id,
  name,
  value,
  change,
}: {
  id: string;
  name: string;
  value: string;
  change: (value: string) => void;
}) {
  const t = useT();
  const { spoken } = useLanguage();
  const { day, time } = partsOf(value);
  return (
    <div className="flex gap-2">
      <DateField
        id={id}
        value={day}
        onChange={(next) => change(joined(next, next ? time : ""))}
        language={spoken}
        words={{
          none: t("cowork.noDate"),
          prevMonth: t("cowork.prevMonth"),
          nextMonth: t("cowork.nextMonth"),
          clear: t("cowork.clearDate"),
        }}
        // As tall as the time beside it.
        className="h-9 min-w-0 flex-1"
      />
      <TimeField
        aria-label={t("cowork.timeOf", { name })}
        value={time}
        change={(next) => change(joined(day, next))}
      />
    </div>
  );
}

// A schedule's time, as a cell shows it.
export function useScheduleTime() {
  const format = useFormat();
  return (s: Schedule) => {
    const start = format.dateTime(s.start, {
      weekday: "short",
      month: "short",
      day: "numeric",
      hour: "numeric",
      minute: "2-digit",
    });
    return s.end
      ? `${start} – ${format.time(s.end, { hour: "numeric", minute: "2-digit" })}`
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

// The items whose fields were just saved. A save draws the page anew,
// so what it says is kept here rather than in the fields' state, and
// for a few seconds or until a field changes.
const savedItems = new Set<string>();
const SAVED_SHOWN_MS = 4000;

// Whether the item's fields were just saved, said beside Save, and
// what a save and a change tell it.
function useSaved(id: string) {
  const [saved, setSaved] = useState(() => savedItems.has(id));
  useEffect(() => {
    if (!saved) return;
    const timer = setTimeout(() => {
      savedItems.delete(id);
      setSaved(false);
    }, SAVED_SHOWN_MS);
    return () => clearTimeout(timer);
  }, [id, saved]);
  return {
    saved,
    done: () => {
      savedItems.add(id);
      setSaved(true);
    },
    changed: () => {
      savedItems.delete(id);
      setSaved(false);
    },
  };
}

function Saved() {
  const t = useT();
  return (
    <span
      role="status"
      className="flex items-center gap-1 self-center text-xs text-muted-foreground"
    >
      <CheckIcon aria-hidden className="size-3.5 text-ok" />
      {t("cowork.saved")}
    </span>
  );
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
        id={node.id}
        schedule={node.schedule}
        people={people}
        rooms={rooms}
        save={(schedule) => change({ schedule })}
      />
    );
  if (node.type === NodeType.NodeTodo && node.todo)
    return (
      <TodoFields
        // Fields read before the to-do changed are not saved over it.
        key={`${node.todo.assignee}|${node.todo.status}|${node.todo.due}`}
        id={node.id}
        todo={node.todo}
        people={people}
        save={(todo) => change({ todo })}
      />
    );
  return null;
}

const label = "text-muted-foreground";
// A pick of nobody, which the select cannot hold as an empty value.
const NOBODY = "nobody";
const input =
  "h-8 rounded-md border bg-background px-2 text-sm disabled:opacity-50";

function ScheduleFields({
  id,
  schedule,
  people,
  rooms,
  save,
}: {
  id: string;
  schedule: Schedule;
  people: Person[];
  rooms: CoworkNode[];
  save: (schedule: Schedule) => Promise<unknown>;
}) {
  const t = useT();
  const nameOf = usePersonName(people);
  const [start, setStart] = useHanded(
    `schedule.start ${id}`,
    localInput(schedule.start),
  );
  const [end, setEnd] = useHanded(
    `schedule.end ${id}`,
    localInput(schedule.end),
  );
  const [attendees, setAttendees] = useHanded(
    `schedule.attendees ${id}`,
    schedule.attendees ?? [],
  );
  const [room, setRoom] = useHanded(`schedule.room ${id}`, schedule.room ?? "");
  const [saving, setSaving] = useState(false);
  const saved = useSaved(id);
  // An end may be left out, but not half written, nor before the start.
  const early = whole(start) && whole(end) && end < start;
  const ready = whole(start) && (!end || whole(end)) && !early;
  const others = people.filter((p) => !attendees.includes(p.id));
  return (
    <form
      aria-label={t("cowork.type.schedule")}
      className="grid grid-cols-[10rem_1fr] items-center gap-x-4 gap-y-2 text-sm"
      onChange={saved.changed}
      onSubmit={(e) => {
        e.preventDefault();
        if (!ready) return;
        setSaving(true);
        void save({
          start: instant(start),
          end: end ? instant(end) : null,
          attendees,
          room,
        })
          .then(saved.done, () => undefined)
          .finally(() => setSaving(false));
      }}
    >
      <label htmlFor="cowork-start" className={label}>
        {t("cowork.start")}
      </label>
      <DayAndTime
        id="cowork-start"
        name={t("cowork.start")}
        value={start}
        change={(next) => {
          setStart(next);
          saved.changed();
        }}
      />
      <label htmlFor="cowork-end" className={label}>
        {t("cowork.end")}
      </label>
      <DayAndTime
        id="cowork-end"
        name={t("cowork.end")}
        value={end}
        change={(next) => {
          setEnd(next);
          saved.changed();
        }}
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
      <div className="flex gap-2">
        <Button type="submit" size="sm" disabled={saving || !ready}>
          {t("cowork.save")}
        </Button>
        {early && (
          <span role="alert" className="self-center text-xs text-danger">
            {t("cowork.endEarly")}
          </span>
        )}
        {saved.saved && <Saved />}
      </div>
    </form>
  );
}

function TodoFields({
  id,
  todo,
  people,
  save,
}: {
  id: string;
  todo: Todo;
  people: Person[];
  save: (todo: Todo) => Promise<unknown>;
}) {
  const t = useT();
  const format = useFormat();
  const { spoken } = useLanguage();
  const nameOf = usePersonName(people);
  const [assignee, setAssignee] = useHanded(
    `todo.assignee ${id}`,
    todo.assignee ?? "",
  );
  const [status, setStatus] = useHanded(`todo.status ${id}`, todo.status);
  const [due, setDue] = useHanded(`todo.due ${id}`, todo.due ?? "");
  const [saving, setSaving] = useState(false);
  const saved = useSaved(id);
  // The one it is assigned to answers for it, a person or a bot alike
  // (ADR-0336). A write names no accountable, so the store fills that
  // default, as each store's own rule has it.
  const accountable = assignee || todo.accountable;
  const write = (next: Partial<Todo>) => {
    setSaving(true);
    void save({
      ...todo,
      assignee,
      accountable: "",
      status,
      due,
      runs: null,
      ...next,
    })
      .then(saved.done, () => undefined)
      .finally(() => setSaving(false));
  };
  const runs = todo.runs ?? [];
  return (
    <div className="flex flex-col gap-4">
      <form
        aria-label={t("cowork.type.todo")}
        className="grid grid-cols-[10rem_1fr] items-center gap-x-4 gap-y-2 text-sm"
        onChange={saved.changed}
        onSubmit={(e) => {
          e.preventDefault();
          write({});
        }}
      >
        <label htmlFor="cowork-assignee" className={label}>
          {t("cowork.column.assignee")}
        </label>
        <Select
          value={assignee || NOBODY}
          onValueChange={(one) => {
            setAssignee(one === NOBODY ? "" : one);
            saved.changed();
          }}
        >
          <SelectTrigger id="cowork-assignee" className="w-full">
            <SelectValue />
          </SelectTrigger>
          <SelectContent position="popper">
            <SelectItem value={NOBODY}>{t("cowork.nobody")}</SelectItem>
            {people.map((p) => (
              <SelectItem key={p.id} value={p.id}>
                {nameOf(p.id)}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <span className={label}>{t("cowork.accountable")}</span>
        <span title={t("cowork.accountableHint")}>
          {accountable ? nameOf(accountable) : t("cowork.accountableUnset")}
        </span>
        <label htmlFor="cowork-status" className={label}>
          {t("cowork.column.status")}
        </label>
        <Select
          value={status}
          onValueChange={(one) => {
            setStatus(one as TodoStatus);
            saved.changed();
          }}
        >
          <SelectTrigger id="cowork-status" className="w-full">
            <SelectValue />
          </SelectTrigger>
          <SelectContent position="popper">
            {STATUSES.map((one) => (
              <SelectItem key={one} value={one}>
                {t(statusWord(one))}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <label htmlFor="cowork-due" className={label}>
          {t("cowork.column.due")}
        </label>
        <DateField
          id="cowork-due"
          value={due}
          onChange={(day) => {
            setDue(day);
            saved.changed();
          }}
          language={spoken}
          words={{
            none: t("cowork.noDue"),
            prevMonth: t("cowork.prevMonth"),
            nextMonth: t("cowork.nextMonth"),
            clear: t("cowork.clearDue"),
          }}
          className="w-full"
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
          {saved.saved && <Saved />}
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
