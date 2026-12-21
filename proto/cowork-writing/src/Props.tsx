import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@garam/design/ui/dropdown-menu";
import { cn } from "@garam/design/lib/utils";
import { CheckIcon } from "lucide-react";
import { useState } from "react";

import { useApp } from "./app-context";
import { useT } from "./i18n";
import {
  isSpan,
  type Kind,
  KINDS,
  kindFromName,
  ME,
  type Page,
  PEOPLE,
  type PropDef,
  type Span,
  STATUSES,
  type Value,
} from "./model";
import { Face, PersonChip, person, useName } from "./People";
import { useStore } from "./store";

export const STATUS_DOT: Record<string, string> = {
  planned: "bg-muted-foreground/40",
  doing: "bg-sky-500",
  waiting: "bg-amber-500",
  review: "bg-violet-500",
  done: "bg-emerald-500",
};

const OPTION_TONES = [
  "bg-sky-500/12 text-sky-700 dark:text-sky-300",
  "bg-violet-500/12 text-violet-700 dark:text-violet-300",
  "bg-emerald-500/12 text-emerald-700 dark:text-emerald-300",
  "bg-amber-500/14 text-amber-800 dark:text-amber-300",
  "bg-rose-500/12 text-rose-700 dark:text-rose-300",
];

export const optionTone = (def: PropDef, id: string) =>
  OPTION_TONES[
    Math.max(0, def.options?.findIndex((o) => o.id === id) ?? 0) %
      OPTION_TONES.length
  ];

export function useDayFormat() {
  const { lang } = useT();
  const one = (iso: string) => {
    const [y, m, d] = iso.slice(0, 10).split("-").map(Number);
    const time = iso.length > 10 ? iso.slice(11, 16) : "";
    const day = new Intl.DateTimeFormat(lang === "ko" ? "ko-KR" : "en-US", {
      month: "short",
      day: "numeric",
      weekday: "short",
    }).format(new Date(y, m - 1, d));
    return time ? `${day} ${time}` : day;
  };
  return (span: Span) => {
    if (!span.end || span.end === span.start) return one(span.start);
    const sameDay = span.start.slice(0, 10) === span.end.slice(0, 10);
    return sameDay && span.end.length > 10
      ? `${one(span.start)}–${span.end.slice(11, 16)}`
      : `${one(span.start)} → ${one(span.end)}`;
  };
}

// A value as it reads, without its editor.
export function ValueText({ def, value }: { def: PropDef; value: Value }) {
  const { t } = useT();
  const dayText = useDayFormat();
  if (value === null || value === undefined || value === "") return null;
  switch (def.kind) {
    case "status":
      return (
        <span className="inline-flex items-center gap-1.5">
          <span
            className={cn("size-2 rounded-full", STATUS_DOT[String(value)])}
          />
          {t(`status.${value}` as "status.done")}
        </span>
      );
    case "person":
      return <PersonChip id={String(value)} />;
    case "date":
      return isSpan(value) ? <span>{dayText(value)}</span> : null;
    case "checkbox":
      return value ? <CheckIcon className="size-4" /> : null;
    case "select": {
      const option = def.options?.find((o) => o.id === value);
      return option ? (
        <span
          className={cn(
            "rounded px-1.5 py-px text-[0.8125rem]",
            optionTone(def, option.id),
          )}
        >
          {option.name}
        </span>
      ) : null;
    }
    default:
      return <span>{String(value)}</span>;
  }
}

const cell =
  "flex min-h-7 touch:min-h-11 w-full min-w-0 cursor-pointer items-center rounded px-1.5 text-left text-sm hover:bg-muted/70";

// A value changed where it is shown: a click opens the one editor its
// kind needs, and the change is kept at once.
export function PropValue({
  owner,
  def,
  page,
  empty,
  quiet,
}: {
  owner: string | null;
  def: PropDef;
  page: Page;
  // A bot's face is left off: the table shows one at the row's end.
  quiet?: boolean;
  // What an empty value shows: a faint word on a page, nothing in a
  // table cell.
  empty?: string;
}) {
  const { t } = useT();
  const { act } = useStore();
  const app = useApp();
  const name = useName();
  const value = page.values[def.id] ?? null;
  const by = page.valueBy[def.id];
  const set = (v: Value) => act.setValue(page.id, def.id, v);
  const [editing, setEditing] = useState(false);
  const [draft, setDraft] = useState("");

  const shown = (
    <>
      <ValueText def={def} value={value} />
      {(value === null || value === "") && (
        <span className="text-muted-foreground">{empty ?? ""}</span>
      )}
      {!quiet && by && by !== ME && person(by)?.bot && value !== null && (
        <span
          title={t("botChanged", { bot: name(by), prop: def.name })}
          className="ml-auto pl-2 opacity-60"
        >
          <Face id={by} size={14} />
        </span>
      )}
    </>
  );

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
          PEOPLE.map((p) => (
            <DropdownMenuItem
              key={p.id}
              onSelect={() => {
                set(p.id);
                // A card handed to a bot is work it starts on.
                if (p.bot && value !== p.id)
                  app.askBot(page.id, p.id, page.title);
              }}
            >
              <PersonChip id={p.id} />
            </DropdownMenuItem>
          ))}
        {def.kind === "select" && (
          <SelectOptions owner={owner} def={def} set={set} />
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

// A select's options, and a field that makes a new one by typing its
// name: there is no separate place to set options up.
function SelectOptions({
  owner,
  def,
  set,
}: {
  owner: string | null;
  def: PropDef;
  set: (v: Value) => void;
}) {
  const { t } = useT();
  const { act } = useStore();
  const [typed, setTyped] = useState("");
  const shown = (def.options ?? []).filter((o) =>
    o.name.toLowerCase().includes(typed.toLowerCase()),
  );
  const exact = (def.options ?? []).some((o) => o.name === typed.trim());
  const make = () => {
    if (!typed.trim() || exact) return;
    set(act.addOption(owner, def.id, typed.trim()));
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

// A property's name; a click opens what can be done to the property
// itself: rename it, change its kind, remove it.
export function PropName({
  owner,
  def,
  className,
}: {
  owner: string | null;
  def: PropDef;
  className?: string;
}) {
  const { t } = useT();
  const { act } = useStore();
  const [renaming, setRenaming] = useState(false);
  if (renaming)
    return (
      <input
        autoFocus
        defaultValue={def.name}
        aria-label={t("rename")}
        className="h-7 w-full rounded bg-muted/60 px-1.5 text-sm outline-none"
        onBlur={(e) => {
          if (e.target.value.trim())
            act.renameProp(owner, def.id, e.target.value.trim());
          setRenaming(false);
        }}
        onKeyDown={(e) => {
          if (e.nativeEvent.isComposing || e.keyCode === 229) return;
          if (e.key === "Enter") e.currentTarget.blur();
          if (e.key === "Escape") setRenaming(false);
        }}
      />
    );
  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        className={cn(
          "flex h-7 min-w-0 items-center truncate rounded px-1.5 text-left text-sm text-muted-foreground hover:bg-muted/70 touch:h-11 touch:min-w-11",
          className,
        )}
      >
        {def.name}
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start" className="w-auto min-w-44">
        <DropdownMenuItem onSelect={() => setRenaming(true)}>
          {t("rename")}
        </DropdownMenuItem>
        <p className="px-2 py-1 text-xs text-muted-foreground">
          {t(`kind.${def.kind}`)}
        </p>
        <DropdownMenuSeparator />
        <DropdownMenuItem
          variant="destructive"
          onSelect={() => act.removeProp(owner, def.id)}
        >
          {t("removeProp")}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

// A property added by its name. Its kind is guessed from the name and
// shown beside it, to change before it is made: a property's kind is
// kept for good once made (ADR-0363 decision 4).
export function AddProp({
  owner,
  className,
  onAdded,
}: {
  owner: string | null;
  className?: string;
  onAdded?: (id: string) => void;
}) {
  const { t } = useT();
  const { act } = useStore();
  const [naming, setNaming] = useState(false);
  const [name, setName] = useState("");
  const [picked, setPicked] = useState<Kind | null>(null);
  const kind = picked ?? kindFromName(name);
  const finish = (keep: boolean) => {
    // Made first: an optional call skips its argument where there is
    // no one to tell.
    if (keep && name.trim()) {
      const made = act.addProp(owner, name.trim(), kind);
      onAdded?.(made.id);
    }
    setNaming(false);
    setName("");
    setPicked(null);
  };
  if (naming)
    return (
      <span className={cn("flex items-center gap-1", className)}>
        <input
          autoFocus
          value={name}
          placeholder={t("propertyName")}
          aria-label={t("propertyName")}
          className="h-7 w-36 rounded bg-muted/60 px-1.5 text-sm outline-none"
          onChange={(e) => setName(e.target.value)}
          onKeyDown={(e) => {
            if (e.nativeEvent.isComposing || e.keyCode === 229) return;
            if (e.key === "Enter") finish(true);
            if (e.key === "Escape") finish(false);
          }}
          onBlur={(e) => {
            if (!e.relatedTarget?.closest("[data-kind-pick]")) finish(true);
          }}
        />
        <DropdownMenu>
          <DropdownMenuTrigger
            data-kind-pick
            className="h-7 rounded px-1.5 text-xs text-muted-foreground hover:bg-muted"
          >
            {t(`kind.${kind}`)}
          </DropdownMenuTrigger>
          <DropdownMenuContent
            align="start"
            className="w-auto min-w-32"
            data-kind-pick
          >
            {KINDS.map((k) => (
              <DropdownMenuItem key={k} onSelect={() => setPicked(k)}>
                {t(`kind.${k}`)}
                {k === kind && <CheckIcon className="ml-auto size-4" />}
              </DropdownMenuItem>
            ))}
          </DropdownMenuContent>
        </DropdownMenu>
      </span>
    );
  return (
    <button
      type="button"
      onClick={() => setNaming(true)}
      className={cn(
        "flex h-7 items-center gap-1 rounded px-1.5 text-sm text-muted-foreground hover:bg-muted/70 hover:text-foreground touch:h-11",
        className,
      )}
    >
      + {t("addProperty")}
    </button>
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
  shown: React.ReactNode;
  cell: string;
}) {
  const { t } = useT();
  const [open, setOpen] = useState(false);
  const timed = (value?.start.length ?? 10) > 10;
  const type = timed ? "datetime-local" : "date";
  const span = value ?? { start: "" };
  const write = (next: Span) => set(next.start ? next : null);
  return (
    <DropdownMenu open={open} onOpenChange={setOpen}>
      <DropdownMenuTrigger className={cell}>{shown}</DropdownMenuTrigger>
      <DropdownMenuContent
        align="start"
        className="flex w-auto min-w-60 flex-col gap-1.5 p-2"
      >
        <input
          type={type}
          aria-label={label}
          value={span.start}
          onKeyDown={(e) => e.stopPropagation()}
          onChange={(e) => write({ ...span, start: e.target.value })}
          className="h-8 rounded-md bg-muted/60 px-2 text-sm outline-none"
        />
        {span.end !== undefined ? (
          <input
            type={type}
            aria-label={t("dateEnd")}
            value={span.end}
            min={span.start}
            onKeyDown={(e) => e.stopPropagation()}
            onChange={(e) =>
              write({ ...span, end: e.target.value || undefined })
            }
            className="h-8 rounded-md bg-muted/60 px-2 text-sm outline-none"
          />
        ) : (
          <button
            type="button"
            disabled={!span.start}
            onClick={() => write({ ...span, end: span.start })}
            className="h-7 rounded px-1.5 text-left text-sm text-muted-foreground hover:bg-muted disabled:opacity-50"
          >
            + {t("dateEnd")}
          </button>
        )}
        <button
          type="button"
          disabled={!span.start}
          onClick={() =>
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
            )
          }
          className="h-7 rounded px-1.5 text-left text-sm text-muted-foreground hover:bg-muted disabled:opacity-50"
        >
          {timed ? t("dateNoTime") : `+ ${t("dateTime")}`}
        </button>
        {value && (
          <button
            type="button"
            onClick={() => {
              set(null);
              setOpen(false);
            }}
            className="h-7 rounded px-1.5 text-left text-sm text-muted-foreground hover:bg-muted"
          >
            {t("noValue")}
          </button>
        )}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
