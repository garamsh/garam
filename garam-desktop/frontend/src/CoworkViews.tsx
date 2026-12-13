import { cn } from "@garam/design/lib/utils";
import {
  ArchiveIcon,
  CalendarIcon,
  PlusIcon,
  SquareCheckBigIcon,
} from "lucide-react";

import { typeWord } from "./CoworkPicker";
import { TYPE_ICONS } from "./CoworkTree";
import {
  type CoworkNode,
  type Drawer,
  DrawerView,
  type Field,
  FieldKind,
  MAX_DEPTH,
  NodeType,
  depthOf,
} from "./cowork";
import { useFormat, useT } from "./i18n";
import type { Word } from "./messages.en";

export const VIEWS = [
  DrawerView.ViewList,
  DrawerView.ViewTable,
  DrawerView.ViewBoard,
  DrawerView.ViewCalendar,
];

const viewWord = (view: DrawerView) => `cowork.view.${view}` as Word;

// The first field of a kind a drawer has.
const fieldOf = (drawer: Drawer | undefined | null, kind: FieldKind) =>
  (drawer?.fields ?? []).find((f) => f.kind === kind);

// A node's value of a field, as a cell shows it.
function useValue() {
  const format = useFormat();
  return (n: CoworkNode, f: Field) => {
    const v = n.properties?.[f.name];
    if (v === undefined || v === null || v === "") return "";
    switch (f.kind) {
      case FieldKind.FieldCheckbox:
        return v ? "✓" : "";
      case FieldKind.FieldDate:
        return String(v).length > 10
          ? format.dateTime(String(v), {
              dateStyle: "medium",
              timeStyle: "short",
            })
          : format.date(String(v), { dateStyle: "medium" });
      default:
        return String(v);
    }
  };
}

// The view chosen among a drawer's four.
function ViewSwitch({
  view,
  choose,
}: {
  view: DrawerView;
  choose: (view: DrawerView) => void;
}) {
  const t = useT();
  return (
    <div
      role="group"
      aria-label={t("cowork.views")}
      className="flex shrink-0 rounded-lg bg-muted p-1"
    >
      {VIEWS.map((one) => (
        <button
          key={one}
          type="button"
          aria-pressed={one === view}
          onClick={() => choose(one)}
          className="rounded-md px-3 py-1 text-sm text-muted-foreground aria-pressed:bg-background aria-pressed:font-semibold aria-pressed:text-foreground aria-pressed:shadow-sm"
        >
          {t(viewWord(one))}
        </button>
      ))}
    </div>
  );
}

// A drawer's screen, the top's being the space's home: its name, what
// it holds in the view chosen, or the empty drawer's first +. The home
// shows the person's schedule and to-dos above.
export function DrawerScreen({
  title,
  subtitle,
  path,
  drawer,
  nodes,
  children,
  view,
  choose,
  open,
  add,
}: {
  title: string;
  // Under the home's title.
  subtitle?: string;
  // The drawer's path, empty at the top.
  path: string;
  // What the drawer says of what it holds; absent at the top.
  drawer?: Drawer | null;
  // Every node of the space, for the home's schedule and to-dos.
  nodes: CoworkNode[];
  children: CoworkNode[];
  view: DrawerView;
  choose: (view: DrawerView) => void;
  open: (n: CoworkNode) => void;
  add: () => void;
}) {
  const t = useT();
  const home = path === "";
  const defaultType = drawer?.defaultType || NodeType.NodePage;
  return (
    <div className="flex flex-col gap-6">
      <div className="flex items-start justify-between gap-4">
        <div className="flex min-w-0 flex-col gap-1">
          <h1 className="truncate text-3xl font-bold tracking-tight">
            {title}
          </h1>
          {home ? (
            subtitle && (
              <p className="text-sm text-muted-foreground">{subtitle}</p>
            )
          ) : (
            <p className="text-sm text-muted-foreground">
              {t("cowork.items", { count: children.length })} ·{" "}
              {t("cowork.newItemsAre")}{" "}
              <strong className="font-semibold text-foreground">
                {t(typeWord(defaultType))}
              </strong>{" "}
              · {t("cowork.depth", { depth: depthOf(path), max: MAX_DEPTH })}
            </p>
          )}
        </div>
        <ViewSwitch view={view} choose={choose} />
      </div>
      {home && <Agenda nodes={nodes} open={open} />}
      {children.length === 0 ? (
        <div className="flex flex-col items-center gap-2 rounded-xl border border-dashed p-12 text-center">
          <span className="flex size-10 items-center justify-center rounded-lg bg-muted">
            <ArchiveIcon aria-hidden className="size-5 text-muted-foreground" />
          </span>
          <p className="text-sm text-muted-foreground">{t("cowork.empty")}</p>
          <button
            type="button"
            onClick={add}
            className="flex items-center gap-1 text-sm font-semibold text-primary hover:underline"
          >
            <PlusIcon aria-hidden className="size-4" />
            {t("cowork.createFirst")}
          </button>
          <p className="text-xs text-muted-foreground">
            {t("cowork.emptyHint", { type: t(typeWord(defaultType)) })}
          </p>
        </div>
      ) : view === DrawerView.ViewTable ? (
        <Table drawer={drawer} nodes={children} open={open} />
      ) : view === DrawerView.ViewBoard ? (
        <Board drawer={drawer} nodes={children} open={open} />
      ) : view === DrawerView.ViewCalendar ? (
        <Calendar drawer={drawer} nodes={children} open={open} />
      ) : (
        <Cards nodes={children} open={open} />
      )}
    </div>
  );
}

// The home's two cards: the space's schedules and to-dos, by their
// first date where they have one.
function Agenda({
  nodes,
  open,
}: {
  nodes: CoworkNode[];
  open: (n: CoworkNode) => void;
}) {
  const t = useT();
  const format = useFormat();
  const dated = (type: NodeType) =>
    nodes
      .filter((n) => n.type === type)
      .map((n) => ({
        n,
        at: Object.values(n.properties ?? {}).find(
          (v): v is string =>
            typeof v === "string" && /^\d{4}-\d{2}-\d{2}/.test(v),
        ),
      }))
      .sort(
        (a, b) =>
          (a.at ?? "9999").localeCompare(b.at ?? "9999") ||
          a.n.name.localeCompare(b.n.name),
      )
      .slice(0, 3);
  const card = (
    type: NodeType,
    Icon: typeof CalendarIcon,
    title: Word,
    none: Word,
  ) => {
    const rows = dated(type);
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
            {rows.map(({ n, at }) => (
              <li key={n.id}>
                <button
                  type="button"
                  onClick={() => open(n)}
                  className="flex w-full items-baseline gap-3 text-left text-sm hover:underline"
                >
                  <span className="w-24 shrink-0 text-muted-foreground">
                    {at
                      ? format.date(at, {
                          weekday: "short",
                          month: "short",
                          day: "numeric",
                        })
                      : ""}
                  </span>
                  <span className="min-w-0 flex-1 truncate font-semibold">
                    {n.name}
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
        NodeType.NodeSchedule,
        CalendarIcon,
        "cowork.mySchedule",
        "cowork.noSchedule",
      )}
      {card(
        NodeType.NodeTodo,
        SquareCheckBigIcon,
        "cowork.myTodos",
        "cowork.noTodos",
      )}
    </div>
  );
}

function NodeName({ n }: { n: CoworkNode }) {
  const Icon = TYPE_ICONS[n.type];
  return (
    <span className="flex min-w-0 items-center gap-2">
      <Icon aria-hidden className="size-4 shrink-0" />
      <span className="truncate">{n.name}</span>
    </span>
  );
}

const byName = (a: CoworkNode, b: CoworkNode) => a.name.localeCompare(b.name);

function Cards({
  nodes,
  open,
}: {
  nodes: CoworkNode[];
  open: (n: CoworkNode) => void;
}) {
  return (
    <ul className="grid grid-cols-3 gap-3">
      {[...nodes].sort(byName).map((n) => {
        const Icon = TYPE_ICONS[n.type];
        return (
          <li key={n.id}>
            <button
              type="button"
              onClick={() => open(n)}
              className="flex h-28 w-full flex-col items-start justify-between rounded-xl border p-4 text-left hover:bg-muted/40"
            >
              <span
                className={cn(
                  "flex size-9 items-center justify-center rounded-lg bg-muted",
                )}
              >
                <Icon aria-hidden className="size-4.5" />
              </span>
              <span className="w-full truncate font-semibold">{n.name}</span>
            </button>
          </li>
        );
      })}
    </ul>
  );
}

function Table({
  drawer,
  nodes,
  open,
}: {
  drawer?: Drawer | null;
  nodes: CoworkNode[];
  open: (n: CoworkNode) => void;
}) {
  const t = useT();
  const format = useFormat();
  const value = useValue();
  const fields = drawer?.fields ?? [];
  return (
    <div className="overflow-x-auto rounded-xl border">
      <table className="w-full text-left text-sm">
        <thead className="bg-muted/40 text-xs text-muted-foreground">
          <tr>
            <th className="px-4 py-2 font-medium">{t("cowork.column.name")}</th>
            {fields.map((f) => (
              <th key={f.name} className="px-4 py-2 font-medium">
                {f.name}
              </th>
            ))}
            <th className="px-4 py-2 font-medium">
              {t("cowork.column.changed")}
            </th>
          </tr>
        </thead>
        <tbody>
          {[...nodes].sort(byName).map((n) => (
            <tr key={n.id} className="border-t">
              <td className="px-4 py-2 font-semibold">
                <button
                  type="button"
                  onClick={() => open(n)}
                  className="text-left hover:underline"
                >
                  <NodeName n={n} />
                </button>
              </td>
              {fields.map((f) => (
                <td key={f.name} className="px-4 py-2">
                  {value(n, f)}
                </td>
              ))}
              <td className="px-4 py-2 text-muted-foreground">
                {format.dateTime(n.changedAt, {
                  dateStyle: "medium",
                  timeStyle: "short",
                })}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

// A column for each option of the drawer's first select field, and one
// for what holds none; a drawer without one is laid out by type.
function Board({
  drawer,
  nodes,
  open,
}: {
  drawer?: Drawer | null;
  nodes: CoworkNode[];
  open: (n: CoworkNode) => void;
}) {
  const t = useT();
  const select = fieldOf(drawer, FieldKind.FieldSelect);
  const columns: { key: string; label: string; nodes: CoworkNode[] }[] = select
    ? [
        ...(select.options ?? []).map((option) => ({
          key: option,
          label: option,
          nodes: nodes.filter((n) => n.properties?.[select.name] === option),
        })),
        {
          key: "",
          label: t("cowork.noValue"),
          nodes: nodes.filter(
            (n) =>
              !(select.options ?? []).includes(n.properties?.[select.name]),
          ),
        },
      ]
    : [...new Set(nodes.map((n) => n.type))].map((type) => ({
        key: type,
        label: t(typeWord(type)),
        nodes: nodes.filter((n) => n.type === type),
      }));
  return (
    <div className="flex gap-3 overflow-x-auto">
      {columns
        .filter((c) => c.key !== "" || c.nodes.length > 0)
        .map((c) => (
          <section
            key={c.key}
            aria-label={c.label}
            className="flex w-56 shrink-0 flex-col gap-2 rounded-xl bg-muted/40 p-3"
          >
            <h2 className="text-xs font-semibold text-muted-foreground">
              {c.label} · {c.nodes.length}
            </h2>
            {[...c.nodes].sort(byName).map((n) => (
              <button
                key={n.id}
                type="button"
                onClick={() => open(n)}
                className="rounded-lg border bg-background p-3 text-left text-sm font-semibold hover:bg-muted/40"
              >
                <NodeName n={n} />
              </button>
            ))}
          </section>
        ))}
    </div>
  );
}

// The drawer's nodes by the day of its first date field, the earliest
// first, then the ones with no date.
function Calendar({
  drawer,
  nodes,
  open,
}: {
  drawer?: Drawer | null;
  nodes: CoworkNode[];
  open: (n: CoworkNode) => void;
}) {
  const t = useT();
  const format = useFormat();
  const date = fieldOf(drawer, FieldKind.FieldDate);
  const dayOf = (n: CoworkNode) => {
    const v = date ? n.properties?.[date.name] : undefined;
    return typeof v === "string" ? v.slice(0, 10) : "";
  };
  const days = [...new Set(nodes.map(dayOf))].sort((a, b) =>
    a === "" ? 1 : b === "" ? -1 : a.localeCompare(b),
  );
  return (
    <ol aria-label={t("cowork.view.calendar")} className="flex flex-col gap-4">
      {days.map((day) => (
        <li key={day || "none"} className="flex gap-4">
          <h2 className="w-36 shrink-0 text-sm font-semibold text-muted-foreground">
            {day
              ? format.date(`${day}T00:00:00`, { dateStyle: "full" })
              : t("cowork.noDate")}
          </h2>
          <ul className="flex min-w-0 flex-1 flex-col gap-1">
            {nodes
              .filter((n) => dayOf(n) === day)
              .sort(byName)
              .map((n) => (
                <li key={n.id}>
                  <button
                    type="button"
                    onClick={() => open(n)}
                    className="w-full rounded-lg border p-2 text-left text-sm hover:bg-muted/40"
                  >
                    <NodeName n={n} />
                  </button>
                </li>
              ))}
          </ul>
        </li>
      ))}
    </ol>
  );
}
