import {
  CheckIcon,
  GlobeIcon,
  InfoIcon,
  TriangleAlertIcon,
} from "lucide-react";

import type { Bot } from "./place";
import { type BotState, type Kind, needsYou, stateOf, WORDS } from "./state";

interface Row extends BotState {
  name: string;
}

const DOTS: Record<Kind, string> = {
  unresponsive: "bg-danger",
  failed: "bg-danger",
  working: "bg-ok",
  ready: "bg-ok",
  pausing: "bg-ok",
  starting: "bg-warn",
  notReady: "bg-warn",
  paused: "border-2 border-muted-foreground",
  notRunning: "border-2 border-muted-foreground",
  unreported: "border-2 border-muted-foreground",
};

// The states that let the verdict say every bot is fine.
const FINE: Kind[] = ["working", "ready", "paused", "pausing"];

// "checked" is the words after the counts: when the list was last read.
export function Dashboard({
  bots,
  checked,
  now,
}: {
  bots: Bot[];
  checked: string;
  now: number;
}) {
  const rows = bots.map((bot) => ({ name: bot.name, ...stateOf(bot) }));
  const waiting = rows.filter((row) => needsYou(row.kind));
  const others = rows.filter((row) => !needsYou(row.kind));
  return (
    <>
      <Verdict rows={rows} checked={checked} />
      <Section title="Needs you">
        {waiting.length ? (
          <Rows label="Needs you" rows={waiting} now={now} />
        ) : (
          <p className="px-1 text-xs text-muted-foreground">
            Nothing is waiting for you.
          </p>
        )}
      </Section>
      <Section title="On this PC">
        {others.length ? (
          <Rows label="On this PC" rows={others} now={now} />
        ) : (
          <p className="px-1 text-xs text-muted-foreground">
            {rows.length
              ? "Every bot here is listed above."
              : "No bots run on this PC yet."}
          </p>
        )}
      </Section>
      <OtherPlaces />
    </>
  );
}

function Verdict({ rows, checked }: { rows: Row[]; checked: string }) {
  const waiting = rows.filter((row) => needsYou(row.kind)).length;
  const rest = rows.length - waiting;
  const fine = rows.every((row) => FINE.includes(row.kind));
  let title: string;
  let detail: string;
  if (!rows.length) {
    title = "No bots on this PC yet";
    detail = "";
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
        ? "Your bot is fine"
        : `All ${rows.length} bots are fine`;
    detail = counts(rows);
  }
  const Icon = waiting
    ? TriangleAlertIcon
    : fine && rows.length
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
          {[detail, checked].filter(Boolean).join(" · ")}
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

function Section({
  title,
  children,
}: {
  title: string;
  children: React.ReactNode;
}) {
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
}: {
  label: string;
  rows: Row[];
  now: number;
}) {
  return (
    <ul aria-label={label} className="divide-y rounded-xl border bg-card">
      {rows.map((row) => (
        <li key={row.name} className="flex items-center gap-3 px-4 py-3">
          <span
            aria-hidden
            className={`size-2.5 shrink-0 rounded-full ${DOTS[row.kind]}`}
          />
          <div className="min-w-0 flex-1">
            <p className="truncate text-sm font-semibold">{row.name}</p>
            <p
              className={`line-clamp-2 text-xs ${needsYou(row.kind) ? "text-danger" : "text-muted-foreground"}`}
            >
              <span className="font-medium">{WORDS[row.kind]}</span>
              {" · "}
              {row.sentence}
            </p>
          </div>
          {row.since && (
            <span className="shrink-0 text-xs text-muted-foreground">
              {age(row.since, now)}
            </span>
          )}
        </li>
      ))}
    </ul>
  );
}

function age(since: string, now: number): string {
  const minutes = Math.max(0, Math.floor((now - Date.parse(since)) / 60_000));
  if (minutes < 60) return `${minutes} min`;
  const hours = Math.floor(minutes / 60);
  return hours < 24 ? `${hours} h` : `${Math.floor(hours / 24)} d`;
}

// Holds the place of the account's other places until the core's list
// of them is wired to the page.
function OtherPlaces() {
  return (
    <div className="flex items-center gap-3 rounded-xl border bg-card px-4 py-3">
      <GlobeIcon aria-hidden className="size-4 shrink-0" />
      <div>
        <h2 className="text-sm font-semibold">Your other places</h2>
        <p className="text-xs text-muted-foreground">Not shown here yet</p>
      </div>
    </div>
  );
}
