import { CheckIcon } from "lucide-react";
import { type ReactNode, useEffect, useState } from "react";

import { DayAndTime, isWhole, partsOf } from "../../components/day-and-time";
import { filledTime } from "../../components/time-field";
import { cn } from "../../lib/class-names";
import { DateField } from "../../ui/date-field";
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "../../ui/dropdown-menu";
import { Face, PersonChip, useEnv, useName, usePerson, useT } from "../env/env";
import {
  type Page,
  type PropDef,
  type Span,
  STATUSES,
  type Value,
} from "../port/model";
import type { Named } from "../port/port";
import { isSpan, peopleOf } from "./kinds";
import { optionTone, STATUS_DOT, ValueText } from "./value-text";

const cell =
  "flex min-h-7 touch:min-h-11 w-full min-w-0 cursor-pointer items-center rounded px-1.5 text-left text-sm hover:bg-muted/70";

// A value changed where it is shown: a click opens the one editor its
// kind needs, and the change is kept at once.
export function PropValue({
  def,
  page,
  set,
  addOption,
  handTo,
  empty,
  quiet,
}: {
  def: PropDef;
  page: Page;
  // Keeps a value, or clears it with null.
  set: (value: Value) => void;
  // Makes an option of a select by its name and answers its ID.
  addOption: (name: string) => string | Promise<string>;
  // A card handed to a bot is work it starts on: told where the person
  // picked a bot.
  handTo?: (bot: string) => void;
  // A bot's face is left off: the table shows one at the row's end.
  quiet?: boolean;
  // What an empty value shows: a faint word on a page, nothing in a
  // table cell.
  empty?: string;
}) {
  const { t, viewer, people } = useEnv();
  const name = useName();
  const person = usePerson();
  const value = page.values[def.id] ?? null;
  const by = page.valueBy[def.id];
  const [editing, setEditing] = useState(false);
  const [draft, setDraft] = useState("");

  const shown = (
    <>
      <ValueText def={def} value={value} />
      {(value === null || value === "") && (
        <span className="text-muted-foreground">{empty ?? ""}</span>
      )}
      {!quiet && by && by !== viewer && person(by)?.bot && value !== null && (
        <span
          title={t("botChanged", { bot: name(by), prop: def.name })}
          className="ml-auto pl-2 opacity-60"
        >
          <Face id={by} size={14} />
        </span>
      )}
    </>
  );

  // Nothing here knows how to write it, so nothing here may clear it.
  if (def.kind === "unknown")
    return <span className="px-1.5 text-sm">{shown}</span>;

  if (def.kind === "checkbox")
    return (
      <button type="button" className={cell} onClick={() => set(!value)}>
        <span
          className={cn(
            "flex size-4 items-center justify-center rounded border",
            value && "border-primary bg-primary text-primary-foreground",
          )}
        >
          {value ? <CheckIcon className="size-3" /> : null}
        </span>
      </button>
    );

  if (def.kind === "date")
    return (
      <DateValue
        value={isSpan(value) ? value : null}
        set={set}
        label={def.name}
        shown={shown}
        cell={cell}
      />
    );

  if (def.kind === "text" || def.kind === "number") {
    if (editing)
      return (
        <input
          autoFocus
          type={def.kind === "number" ? "number" : "text"}
          defaultValue={value === null ? "" : String(value)}
          aria-label={def.name}
          className="h-7 w-full min-w-0 rounded bg-muted/60 px-1.5 text-sm outline-none"
          onChange={(e) => setDraft(e.target.value)}
          onBlur={() => {
            if (draft !== String(value ?? ""))
              set(
                draft === ""
                  ? null
                  : def.kind === "number"
                    ? Number(draft)
                    : draft,
              );
            setEditing(false);
          }}
          onKeyDown={(e) => {
            if (e.nativeEvent.isComposing || e.keyCode === 229) return;
            if (e.key === "Enter") e.currentTarget.blur();
            if (e.key === "Escape") {
              setDraft("");
              setEditing(false);
            }
          }}
        />
      );
    return (
      <button
        type="button"
        className={cell}
        onClick={() => {
          setDraft(value === null ? "" : String(value));
          setEditing(true);
        }}
      >
        {shown}
      </button>
    );
  }

  return (
    <DropdownMenu>
      <DropdownMenuTrigger className={cell}>{shown}</DropdownMenuTrigger>
      <DropdownMenuContent align="start" className="w-auto min-w-44">
        {def.kind === "status" &&
          STATUSES.map((s) => (
            <DropdownMenuItem key={s} onSelect={() => set(s)}>
              <span className={cn("size-2 rounded-full", STATUS_DOT[s])} />
              {t(`status.${s}`)}
            </DropdownMenuItem>
          ))}
        {def.kind === "person" &&
          people.map((p) => (
            <DropdownMenuItem
              key={p.id}
              onSelect={() => {
                set(p.id);
                // A card handed to a bot is work it starts on.
                if (p.bot && value !== p.id) handTo?.(p.id);
              }}
            >
              <PersonChip id={p.id} />
            </DropdownMenuItem>
          ))}
        {def.kind === "people" && (
          <PeopleOptions value={peopleOf(value)} set={set} />
        )}
        {def.kind === "relation" && <PageOptions def={def} set={set} />}
        {def.kind === "select" && (
          <SelectOptions def={def} set={set} addOption={addOption} />
        )}
        {value !== null && (
          <>
            <DropdownMenuSeparator />
            <DropdownMenuItem
              onSelect={() => set(null)}
              className="text-muted-foreground"
            >
              {t("noValue")}
            </DropdownMenuItem>
          </>
        )}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

// Everyone a page may name, each ticked in or out while the menu stays
// open; someone named who is no longer among them can still go.
function PeopleOptions({
  value,
  set,
}: {
  value: string[];
  set: (v: Value) => void;
}) {
  const { people } = useEnv();
  const gone = value.filter((id) => !people.some((p) => p.id === id));
  return [...people.map((p) => p.id), ...gone].map((id) => {
    const on = value.includes(id);
    return (
      <DropdownMenuCheckboxItem
        key={id}
        checked={on}
        onSelect={(e) => e.preventDefault()}
        onCheckedChange={() => {
          const next = on ? value.filter((x) => x !== id) : [...value, id];
          set(next.length ? next : null);
        }}
      >
        <PersonChip id={id} />
      </DropdownMenuCheckboxItem>
    );
  });
}

// The pages a relation may name, found by the app as a title is typed.
function PageOptions({ def, set }: { def: PropDef; set: (v: Value) => void }) {
  const { t, find } = useEnv();
  const [typed, setTyped] = useState("");
  const [found, setFound] = useState<Named[]>([]);
  useEffect(() => {
    let current = true;
    find?.findPages?.(typed).then(
      (pages) => {
        if (current) setFound(pages);
      },
      () => {
        if (current) setFound([]);
      },
    );
    return () => {
      current = false;
    };
  }, [find, typed]);
  if (!find?.findPages) return null;
  return (
    <>
      <input
        autoFocus
        value={typed}
        placeholder={t("linkTo")}
        aria-label={def.name}
        onChange={(e) => setTyped(e.target.value)}
        onKeyDown={(e) => {
          if (e.key !== "ArrowDown" && e.key !== "Escape") e.stopPropagation();
        }}
        className="mb-1 h-8 w-full rounded-md bg-muted/60 px-2 text-sm outline-none"
      />
      {found.map((p) => (
        <DropdownMenuItem key={p.id} onSelect={() => set(p.id)}>
          <span className="min-w-0 flex-1 truncate">
            {p.name || t("untitled")}
          </span>
          {p.where && (
            <span className="truncate text-xs text-muted-foreground">
              {p.where}
            </span>
          )}
        </DropdownMenuItem>
      ))}
    </>
  );
}

// A select's options, and a field that makes a new one by typing its
// name: there is no separate place to set options up.
function SelectOptions({
  def,
  set,
  addOption,
}: {
  def: PropDef;
  set: (v: Value) => void;
  addOption: (name: string) => string | Promise<string>;
}) {
  const { t } = useT();
  const [typed, setTyped] = useState("");
  const shown = (def.options ?? []).filter((o) =>
    o.name.toLowerCase().includes(typed.toLowerCase()),
  );
  const exact = (def.options ?? []).some((o) => o.name === typed.trim());
  const make = () => {
    if (!typed.trim() || exact) return;
    void Promise.resolve(addOption(typed.trim())).then(set);
  };
  return (
    <>
      <input
        autoFocus
        value={typed}
        placeholder={def.name}
        aria-label={def.name}
        onChange={(e) => setTyped(e.target.value)}
        onKeyDown={(e) => {
          e.stopPropagation();
          if (
            e.key === "Enter" &&
            !e.nativeEvent.isComposing &&
            e.keyCode !== 229
          )
            make();
        }}
        className="mb-1 h-8 w-full rounded-md bg-muted/60 px-2 text-sm outline-none"
      />
      {shown.map((o) => (
        <DropdownMenuItem key={o.id} onSelect={() => set(o.id)}>
          <span className={cn("rounded px-1.5 py-px", optionTone(def, o.id))}>
            {o.name}
          </span>
        </DropdownMenuItem>
      ))}
      {typed.trim() && !exact && (
        <DropdownMenuItem onSelect={make}>
          {t("newOption", { name: typed.trim() })}
        </DropdownMenuItem>
      )}
    </>
  );
}

// A date's span: a start, an end only where one is added, and a time
// only where one is wanted.
function DateValue({
  value,
  set,
  label,
  shown,
  cell,
}: {
  value: Span | null;
  set: (v: Value) => void;
  label: string;
  shown: ReactNode;
  cell: string;
}) {
  const { t, lang } = useT();
  const [open, setOpen] = useState(false);
  const timed = (value?.start.length ?? 10) > 10;
  const span = value ?? { start: "" };
  const write = (next: Span) => set(next.start ? next : null);
  // What is half written stays here: a whole day and time, or none, is
  // what is kept.
  const [half, setHalf] = useState<{ start?: string; end?: string }>({});
  const keep = (which: "start" | "end", next: string) => {
    const done = !timed || next === "" || isWhole(next);
    setHalf((now) => ({ ...now, [which]: done ? undefined : next }));
    if (!done) return;
    write({ ...span, [which]: which === "end" ? next || undefined : next });
  };
  // Closing leaves a field as leaving it does, with what was not typed
  // of the time as zero.
  const fill = () => {
    const filled = { ...span };
    let changed = false;
    for (const which of ["start", "end"] as const) {
      const { day, time } = partsOf(half[which] ?? "");
      const next = `${day}T${filledTime(time)}`;
      if (!isWhole(next)) continue;
      filled[which] = next;
      changed = true;
    }
    if (changed) write(filled);
    setHalf({});
  };
  const field = (which: "start" | "end", name: string) => {
    const words = {
      none: t("noDate"),
      prevMonth: t("prevMonth"),
      nextMonth: t("nextMonth"),
      clear: t("clearDate"),
      time: t("timeOf", { name }),
    };
    const held = half[which] ?? span[which] ?? "";
    return (
      <div
        role="group"
        aria-label={name}
        // The menu takes no key typed in a field for its own.
        onKeyDown={(e) => e.stopPropagation()}
      >
        {timed ? (
          <DayAndTime
            value={held.slice(0, 16)}
            change={(next) => keep(which, next)}
            language={lang}
            words={words}
          />
        ) : (
          <DateField
            value={held}
            onChange={(next) => keep(which, next)}
            language={lang}
            words={words}
            className="h-9 w-full touch:h-11"
          />
        )}
      </div>
    );
  };
  return (
    <DropdownMenu
      open={open}
      onOpenChange={(next) => {
        if (!next) fill();
        setOpen(next);
      }}
    >
      <DropdownMenuTrigger className={cell}>{shown}</DropdownMenuTrigger>
      <DropdownMenuContent
        align="start"
        className="flex w-auto min-w-60 flex-col gap-1.5 p-2"
      >
        {field("start", label)}
        {span.end !== undefined ? (
          field("end", t("dateEnd"))
        ) : (
          <button
            type="button"
            disabled={!span.start}
            onClick={() => write({ ...span, end: span.start })}
            className="h-7 rounded px-1.5 text-left text-sm text-muted-foreground hover:bg-muted disabled:opacity-50 touch:h-11"
          >
            + {t("dateEnd")}
          </button>
        )}
        <button
          type="button"
          disabled={!span.start}
          onClick={() => {
            setHalf({});
            write(
              timed
                ? {
                    start: span.start.slice(0, 10),
                    end: span.end?.slice(0, 10),
                  }
                : {
                    start: `${span.start}T09:00`,
                    end: span.end ? `${span.end}T10:00` : undefined,
                  },
            );
          }}
          className="h-7 rounded px-1.5 text-left text-sm text-muted-foreground hover:bg-muted disabled:opacity-50 touch:h-11"
        >
          {timed ? t("dateNoTime") : `+ ${t("dateTime")}`}
        </button>
        {value && (
          <button
            type="button"
            onClick={() => {
              set(null);
              setHalf({});
              setOpen(false);
            }}
            className="h-7 rounded px-1.5 text-left text-sm text-muted-foreground hover:bg-muted touch:h-11"
          >
            {t("noValue")}
          </button>
        )}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
