import { Button } from "@garam/design/ui/button";
import {
  CheckIcon,
  ChevronRightIcon,
  InfoIcon,
  MonitorIcon,
  TriangleAlertIcon,
} from "lucide-react";
import type { ReactNode } from "react";

import { Dot } from "./Dot";
import { HubAvatar } from "./HubAvatar";
import type { Bot } from "./place";
import {
  age,
  type BotState,
  type Kind,
  needsYou,
  stateOf,
  WORDS,
} from "./state";

interface Row extends BotState {
  name: string;
}

// The states that let the verdict say every bot is fine.
const FINE: Kind[] = ["working", "ready", "paused", "pausing"];

// "checked" is the words after the counts: when the list was last read.
export function Dashboard({
  bots,
  checked,
  now,
  open,
  newBot,
  empty,
}: {
  bots: Bot[];
  checked: string;
  now: number;
  open: (name: string) => void;
  newBot: () => void;
  // What follows the verdict where the PC holds no bot.
  empty: { detail: string; action?: ReactNode };
}) {
  const rows = bots.map((bot) => ({ name: bot.name, ...stateOf(bot) }));
  const waiting = rows.filter((row) => needsYou(row.kind));
  const others = rows.filter((row) => !needsYou(row.kind));
  if (!rows.length) {
    return (
      <>
        <Verdict rows={rows} checked={checked} none={empty.detail} />
        <Button className="self-start" onClick={newBot}>
          New bot
        </Button>
        {empty.action}
      </>
    );
  }
  return (
    <>
      <Verdict rows={rows} checked={checked} />
      <Button className="self-end" onClick={newBot}>
        New bot
      </Button>
      {waiting.length > 0 && (
        <Section title="Needs you">
          <Rows label="Needs you" rows={waiting} now={now} open={open} />
        </Section>
      )}
      <Section title="On this PC">
        {others.length ? (
          <Rows label="On this PC" rows={others} now={now} open={open} />
        ) : (
          <p className="px-1 text-xs text-muted-foreground">
            Every bot here is listed above.
          </p>
        )}
      </Section>
    </>
  );
}

function Verdict({
  rows,
  checked,
  none,
}: {
  rows: Row[];
  checked: string;
  // The sentence where there is no bot.
  none?: string;
}) {
  const waiting = rows.filter((row) => needsYou(row.kind)).length;
  const rest = rows.length - waiting;
  const fine = rows.every((row) => FINE.includes(row.kind));
  let title: string;
  let detail: string;
  if (!rows.length) {
    title = "No bots on this PC yet";
    detail = none ?? "";
  } else if (waiting) {
    title = waiting === 1 ? "1 bot needs you" : `${waiting} bots need you`;
    detail = rows.every((row) => needsYou(row.kind) || FINE.includes(row.kind))
      ? rest === 0
        ? ""
        : rest === 1
          ? "The other one is fine"
          : `The other ${rest} are fine`
      : counts(rows.filter((row) => !needsYou(row.kind)));
  } else {
    title = !fine
      ? "Nothing needs you"
      : rows.length === 1
        ? `${rows[0]!.name} is fine`
        : `All ${rows.length} bots are fine`;
    detail = counts(rows);
  }
  const Icon = !rows.length
    ? MonitorIcon
    : waiting
      ? TriangleAlertIcon
      : fine
        ? CheckIcon
        : InfoIcon;
  const tone = waiting
    ? "bg-danger/10 text-danger"
    : fine && rows.length
      ? "bg-ok/10 text-ok"
      : "bg-muted text-muted-foreground";
  return (
    <div className="flex items-center gap-4 pt-2">
      <span
        aria-hidden
        className={`flex size-11 shrink-0 items-center justify-center rounded-full ${tone}`}
      >
        <Icon className="size-5" />
      </span>
      <div className="min-w-0">
        <h1 className="text-2xl font-bold tracking-tight">{title}</h1>
        <p className="text-sm text-muted-foreground">
          {rows.length ? [detail, checked].filter(Boolean).join(" · ") : detail}
        </p>
      </div>
    </div>
  );
}

// counts reads as "2 working, 1 ready, 1 paused".
function counts(rows: Row[]): string {
  const total = new Map<Kind, number>();
  for (const { kind } of rows) total.set(kind, (total.get(kind) ?? 0) + 1);
  return (Object.keys(WORDS) as Kind[])
    .filter((kind) => total.has(kind))
    .map((kind) => `${total.get(kind)} ${WORDS[kind].toLowerCase()}`)
    .join(", ");
}

function Section({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="flex flex-col gap-2">
      <h2 className="px-1 text-sm font-semibold">{title}</h2>
      {children}
    </section>
  );
}

function Rows({
  label,
  rows,
  now,
  open,
}: {
  label: string;
  rows: Row[];
  now: number;
  open: (name: string) => void;
}) {
  return (
    <ul aria-label={label} className="divide-y rounded-xl border bg-card">
      {rows.map((row) => (
        <li key={row.name}>
          <button
            type="button"
            onClick={() => open(row.name)}
            className="flex w-full items-center gap-3 px-4 py-3 text-left hover:bg-muted/50"
          >
            <HubAvatar id={row.name} size={28} />
            <Dot kind={row.kind} />
            <span className="block min-w-0 flex-1">
              <span className="block truncate text-sm font-semibold">
                {row.name}
              </span>
              <span
                className={`line-clamp-2 text-xs ${needsYou(row.kind) ? "text-danger" : "text-muted-foreground"}`}
              >
                <span className="font-medium">{WORDS[row.kind]}</span>
                {" · "}
                {row.sentence}
              </span>
            </span>
            {row.since && (
              <span className="shrink-0 text-xs text-muted-foreground">
                {age(row.since, now)}
              </span>
            )}
            <ChevronRightIcon
              aria-hidden
              className="size-4 shrink-0 text-muted-foreground"
            />
          </button>
        </li>
      ))}
    </ul>
  );
}
