import type {
  Block,
  Kind,
  Page,
  PropDef,
  Span,
  Value,
  ViewSort,
  ViewType,
} from "@garam/design/cowork/port/model";
import { childrenOf } from "@garam/design/cowork/tree/tree";

import type { Sheet, StoredPage } from "../core/coworkCore";
import type { ViewChoice } from "./coworkChoices";

// What the core answers of a space's pages, as the shared screens have a
// page (ADR-0370), and what is told of pages by that alone.

const KINDS: readonly string[] = [
  "text",
  "number",
  "checkbox",
  "date",
  "person",
  "people",
  "status",
  "select",
  "relation",
];

const two = (n: number) => String(n).padStart(2, "0");

// A time as the core writes it, RFC 3339, in this PC's clock.
const toLocal = (at: string) => {
  if (!at.includes("T")) return at;
  const d = new Date(at);
  return `${d.getFullYear()}-${two(d.getMonth() + 1)}-${two(d.getDate())}T${two(d.getHours())}:${two(d.getMinutes())}`;
};
export const toWire = (at: string) =>
  at.includes("T") ? new Date(at).toISOString() : at;

export const isSpan = (v: unknown): v is Span =>
  typeof v === "object" && v !== null && "start" in v;

export const span = (v: Span, time: (at: string) => string): Span => ({
  start: time(v.start),
  ...(v.end && { end: time(v.end) }),
});

export const propDefs = (
  sheet: Sheet | undefined,
  list: "properties" | "ownProperties" = "properties",
): PropDef[] =>
  (sheet?.[list] ?? []).map((d) => ({
    id: d.id,
    name: d.name,
    kind: KINDS.includes(d.kind) ? (d.kind as Kind) : "unknown",
    ...(d.options && {
      options: d.options.map((o) => ({ id: o.id, name: o.name })),
    }),
  }));

// The built-in properties the pages of a collection are listed by
// (ADR-0363): no sheet defines them, and their names are the app's.
export const BUILTINS = [
  { id: "status", kind: "status", name: "cowork.prop.status" },
  { id: "assignee", kind: "person", name: "cowork.prop.assignee" },
  { id: "due", kind: "date", name: "cowork.prop.due", day: true },
] as const;

export const isBuiltin = (id: string) => BUILTINS.some((b) => b.id === id);

// The view a sheet says the page opens with. Every page is answered with
// a sheet, a table first where nobody wrote one, so that one says
// nothing.
const opensWith = (sheet: Sheet | undefined) => {
  const first = sheet?.views?.[0];
  if (!first || (first.id === "table" && !sheet?.properties?.length))
    return undefined;
  return first.layout as string as ViewType;
};

export const valuesOf = (stored: StoredPage): Record<string, Value> =>
  Object.fromEntries(
    Object.entries(stored.properties ?? {}).map(([id, v]) => [
      id,
      isSpan(v) ? span(v, toLocal) : (v as Value),
    ]),
  );

// A page with an assignee is a task (ADR-0377), which the tree and the
// search for a page leave out.
export const isTask = (page: Pick<Page, "values">) => !!page.values.assignee;

// Where a page stands among its siblings after a move before `before`,
// last where null: the sibling it follows.
export function follows(
  pages: Record<string, Page>,
  parent: string | null,
  id: string,
  before: string | null,
): string {
  const row = childrenOf(pages, parent).filter((p) => p.id !== id);
  const at = before ? row.findIndex((p) => p.id === before) : row.length;
  return row[(at < 0 ? row.length : at) - 1]?.id ?? "";
}

// The pages that are neither a task nor under one.
export const withoutTasks = (pages: Page[]) => {
  const under = new Map(pages.map((page) => [page.id, page]));
  const ofTask = (page: Page | undefined): boolean =>
    !!page && (isTask(page) || ofTask(under.get(page.parent ?? "")));
  return pages.filter((page) => !ofTask(page));
};

// The pages that are neither a file under a page nor under one
// (ADR-0388 decision 4). A file at the top stays.
export const withoutFiles = (pages: Page[]) => {
  const under = new Map(pages.map((page) => [page.id, page]));
  const inFile = (page: Page | undefined): boolean =>
    !!page &&
    ((!!page.file && !!page.parent) || inFile(under.get(page.parent ?? "")));
  return pages.filter((page) => !inFile(page));
};

// The facts of a page a list sorts by, as the core names them.
export const SORTS = {
  title: "title",
  changed: ".changed",
  type: ".type",
  size: ".size",
} as const;

export const sortKey = (sort: ViewSort | undefined) =>
  sort && sort.by !== "order"
    ? {
        property: SORTS[sort.by],
        direction: sort.desc ? ("descending" as const) : ("ascending" as const),
      }
    : undefined;

// A page as the screens draw it, of one the core answered, with what
// this PC has of it: its title as worded, its lines and the person's
// choice of how it shows the pages inside.
export function pageOf(
  stored: StoredPage,
  {
    title,
    blocks,
    viewer,
    chosen,
  }: {
    title: string;
    blocks: Block[] | undefined;
    viewer: () => string;
    chosen: ViewChoice;
  },
): Page {
  const { view: kept, ...choice } = chosen;
  const sheet = stored.sheet;
  const opens = opensWith(sheet);
  // A view is on the page where someone put one there. The table and
  // the properties of a sheet alone show nothing until a page is inside.
  const first = sheet?.views?.[0];
  const collection = (!!first && first.id !== "table") || kept === "list";
  return {
    id: stored.id,
    version: stored.version,
    parent: stored.parent || null,
    title,
    blocks: blocks ?? [
      { id: `${stored.id}-blank`, type: "p", text: "", by: viewer() },
    ],
    values: valuesOf(stored),
    valueBy: {},
    sheet: propDefs(sheet),
    ...(sheet?.ownProperties && {
      own: propDefs(sheet, "ownProperties"),
    }),
    view: opens ?? (sheet?.properties?.length ? "table" : "list"),
    collection,
    ...choice,
    // A list kept on this PC gives way to a sheet that holds one.
    ...(kept &&
      !sheet?.views?.some((v) => String(v.layout) === "list") && {
        view: kept,
      }),
    order: stored.order,
    folder: stored.kind === "page" && stored.sheet?.folder === true,
    // The core reads no reserved page but the skills'.
    ...(stored.reserved === "skills" && { reserved: "skills" as const }),
    ...(stored.file && { file: stored.file }),
    ...(stored.commentsState && { commentsState: stored.commentsState }),
    // Absent, the tree goes by the shares read of the page.
    ...(stored.shared && { shared: true }),
    by: stored.editor,
    at: Date.parse(stored.changedAt),
    trashed: !!stored.trashedAt,
  };
}
