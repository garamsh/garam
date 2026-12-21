// The prototype's data: pages under parents with no depth limit, as
// garam-server's ADR 0356 has them. A page's sheet defines the
// properties of its children; a value is kept on the child by the
// property's ID. Everything lives in memory and in localStorage.

export type Kind =
  "text" | "number" | "checkbox" | "date" | "person" | "status" | "select";

export const KINDS: Kind[] = [
  "text",
  "status",
  "person",
  "date",
  "select",
  "number",
  "checkbox",
];

export const STATUSES = [
  "planned",
  "doing",
  "waiting",
  "review",
  "done",
] as const;
export type Status = (typeof STATUSES)[number];

export interface Option {
  id: string;
  name: string;
}

export interface PropDef {
  id: string;
  name: string;
  kind: Kind;
  options?: Option[];
}

// A date is a span, as ADR-0363 decision 4 has it: a start and an
// optional end, each a `YYYY-MM-DD` day or a `YYYY-MM-DDTHH:mm` time.
export interface Span {
  start: string;
  end?: string;
}

// A person is a person's ID, a status one of STATUSES and a select an
// option's ID.
export type Value = string | number | boolean | null | Span;

export const isSpan = (v: Value | undefined): v is Span =>
  typeof v === "object" && v !== null && "start" in v;

// The days a span covers, for a calendar.
export const spanDays = (v: Value | undefined): [string, string] | null =>
  isSpan(v) ? [v.start.slice(0, 10), (v.end ?? v.start).slice(0, 10)] : null;

export type BlockType =
  | "p"
  | "h1"
  | "h2"
  | "h3"
  | "bullet"
  | "number"
  | "todo"
  | "quote"
  | "divider"
  | "page"
  | "bot"
  | "canvas"
  | "table"
  | "file";

export interface Block {
  id: string;
  type: BlockType;
  // Inline HTML of the few marks the editor makes: b, i, s, code.
  text: string;
  checked?: boolean;
  // A page block's page.
  ref?: string;
  // A bot block: who was asked, what, and whether it is done.
  bot?: {
    who: string;
    ask: string;
    state: "asking" | "working" | "done";
    // A finished task: how many lines it wrote, and when it ended.
    lines?: number;
    doneAt?: number;
  };
  by: string;
  // A table: its header row first, then a row for each line of the
  // page it was made from.
  rows?: string[][];
  // A canvas: what was drawn on it, one SVG path a stroke.
  strokes?: string[];
  // A file dropped on the page. An image small enough keeps its
  // picture here; the platform keeps a file's bytes as the file node.
  file?: { name: string; size: number; type: string; data?: string };
  // The bot writing this line now: the server's few-minute mark that
  // keeps a second bot off it. A person sees it and is not stopped.
  writing?: string;
}

export type ViewType = "list" | "table" | "board" | "calendar";

// What a person, a bot or a team may do with a page. A chat room takes
// the same rules with its own two roles, take part and manage.
export const ROLES = ["view", "comment", "edit", "manage"] as const;
export type Role = (typeof ROLES)[number];

export interface Grant {
  // A person's, a bot's or a team's ID: one rule for each.
  who: string;
  role: Role;
}

export interface Team {
  id: string;
  name: { ko: string; en: string };
  members: string[];
}

export const TEAMS: Team[] = [
  {
    id: "team-design",
    name: { ko: "디자인팀", en: "Design team" },
    members: ["minji", "loa"],
  },
];

// A page as it stood. One is kept after every five minutes of
// changes or every 50 changed lines, whichever comes first, and one
// whenever someone names it.
export interface Version {
  at: number;
  // Who changed the page since the version before, the last first.
  by: string;
  authors: string[];
  // The work the change was for: a bot's task, or a restore.
  cause?: string;
  // A name someone gave this version.
  tag?: string;
  // Where a bot's task starts and ends: the history shows the versions
  // between as one line.
  task?: "start" | "end";
  title: string;
  blocks: Block[];
  values: Record<string, Value>;
}

export interface Page {
  id: string;
  parent: string | null;
  title: string;
  blocks: Block[];
  values: Record<string, Value>;
  // Who set each value last.
  valueBy: Record<string, string>;
  // The properties of this page's children.
  sheet: PropDef[];
  view: ViewType;
  // Shows the children as a collection even before there are any.
  collection: boolean;
  group?: string;
  dateProp?: string;
  // A board's columns in the order they were dragged into.
  columns?: string[];
  order: number;
  by: string;
  at: number;
  trashed?: boolean;
  // Who may do what here. Absent, the page takes its parent's grants.
  share?: Grant[];
  // Set where this page narrows what the organization's members get:
  // only the grants here reach it.
  restricted?: boolean;
  // Anyone with the link may read it.
  publicLink?: boolean;
  // The role the organization's members have on this page and the
  // pages under it, where it differs from the organization's default.
  orgRole?: Role;
  // The bot whose home page this is: who it is, what it does, what it
  // remembers.
  home?: string;
  // The page that holds the bots' homes: opened from Bots, and kept out
  // of the tree so bots do not crowd the people's pages.
  botHomes?: boolean;
}

export interface Person {
  id: string;
  name: { ko: string; en: string };
  bot: boolean;
}

export const ME = "me";

export const PEOPLE: Person[] = [
  { id: ME, name: { ko: "나", en: "Me" }, bot: false },
  { id: "minji", name: { ko: "민지", en: "Minji" }, bot: false },
  { id: "loa", name: { ko: "로아", en: "Loa" }, bot: true },
  { id: "scout", name: { ko: "스카우트", en: "Scout" }, bot: true },
];

export const BOTS = PEOPLE.filter((p) => p.bot);

// The space's owner, whom a reader asks for more. The sample's owner
// is the one signed in ("me"); a reader shown with ?role=view or seen
// as another member needs a name to ask, so the owner keeps one.
export const OWNER = { ko: "한서윤", en: "Seoyun Han" };

export interface Template {
  id: string;
  name: { ko: string; en: string } | string;
  // The page it makes, and the children it starts with.
  page: Pick<
    Page,
    "blocks" | "sheet" | "view" | "collection" | "group" | "dateProp"
  >;
  children: { title: string; values: Record<string, Value> }[];
  builtIn?: boolean;
}

// A line said in a page's conversation, by a person or a bot. Each
// page has one conversation beside it; Chat lists them.
export interface Message {
  id: string;
  who: string;
  text: string;
  at: number;
}

// A chat room made in Chat: it has no page, and its own members, set
// by the same Share as a page's.
export interface Room {
  id: string;
  title: string;
  members: string[];
  at: number;
}

// Something that came to the person: a request, a bot's report. It
// can point at a page already, or become one.
export interface InboxItem {
  id: string;
  from: string;
  text: string;
  at: number;
  page?: string;
}

export interface State {
  pages: Record<string, Page>;
  // The sheet of the pages at the top, which have no parent.
  rootSheet: PropDef[];
  templates: Template[];
  // Each page's earlier states, newest last.
  versions: Record<string, Version[]>;
  // The role a new member of the organization has where no page says
  // otherwise: one setting for the whole organization.
  orgDefault: Role;
  // Who else has a page open now, by page; the sample fakes it, since
  // the prototype has no second person.
  presence?: Record<string, string[]>;
  // Each page's conversation, by page, and each room's, by room.
  chats: Record<string, Message[]>;
  rooms: Record<string, Room>;
  inbox: InboxItem[];
}

let counter = 0;
export const newId = (prefix: string) =>
  `${prefix}-${Date.now().toString(36)}-${(counter++).toString(36)}`;

export const block = (
  type: BlockType,
  text = "",
  by = ME,
  extra: Partial<Block> = {},
): Block => ({ id: newId("b"), type, text, by, ...extra });

export const emptyPage = (
  parent: string | null,
  order: number,
  by = ME,
): Page => ({
  id: newId("p"),
  parent,
  title: "",
  blocks: [block("p", "", by)],
  values: {},
  valueBy: {},
  sheet: [],
  view: "list",
  collection: false,
  order,
  by,
  at: Date.now(),
});

export const childrenOf = (state: State, id: string | null) =>
  Object.values(state.pages)
    .filter((p) => p.parent === id && !p.trashed)
    .sort((a, b) => a.order - b.order);

export const sheetFor = (state: State, page: Page) =>
  page.parent ? (state.pages[page.parent]?.sheet ?? []) : state.rootSheet;

export const ancestors = (state: State, page: Page): Page[] => {
  const line: Page[] = [];
  let at = page.parent ? state.pages[page.parent] : undefined;
  while (at) {
    line.unshift(at);
    at = at.parent ? state.pages[at.parent] : undefined;
  }
  return line;
};

// Whether a page is below another, so a drag never drops a page into
// its own subtree.
export const isWithin = (state: State, id: string, root: string) => {
  let at: Page | undefined = state.pages[id];
  while (at) {
    if (at.id === root) return true;
    at = at.parent ? state.pages[at.parent] : undefined;
  }
  return false;
};

// The kind a property's name suggests, so adding one asks for a name
// alone; the kind can be changed afterwards.
export function kindFromName(name: string): Kind {
  const n = name.toLowerCase();
  const has = (...words: string[]) => words.some((w) => n.includes(w));
  if (has("상태", "진행", "status", "state")) return "status";
  if (
    has("담당", "사람", "참석", "작성자", "assignee", "owner", "person", "who")
  )
    return "person";
  if (has("날짜", "마감", "기한", "일정", "언제", "date", "due", "when", "day"))
    return "date";
  if (has("완료", "체크", "확인", "done", "check")) return "checkbox";
  if (
    has(
      "수",
      "금액",
      "점수",
      "개수",
      "number",
      "count",
      "price",
      "points",
      "cost",
    )
  )
    return "number";
  if (has("분류", "종류", "태그", "구분", "tag", "type", "category", "kind"))
    return "select";
  return "text";
}

export const day = (offset: number): Span => {
  const d = new Date();
  d.setDate(d.getDate() + offset);
  return { start: isoDay(d) };
};

export const isoDay = (d: Date) =>
  `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(
    d.getDate(),
  ).padStart(2, "0")}`;

// The text of inline HTML, for search and for a title.
export const plain = (html: string) => {
  const el = document.createElement("div");
  el.innerHTML = html;
  return el.textContent ?? "";
};

// The grants a page goes by: its own, or the nearest above it that has
// any, with the page that set them.
export function grantsOf(
  state: State,
  page: Page,
): { grants: Grant[]; from: Page | null } {
  let at: Page | undefined = page;
  while (at) {
    if (at.share || at.restricted || at.orgRole)
      return { grants: at.share ?? [], from: at };
    at = at.parent ? state.pages[at.parent] : undefined;
  }
  return { grants: [], from: null };
}

const RANK: Record<Role, number> = { view: 0, comment: 1, edit: 2, manage: 3 };

// What someone may do with a page. The owner manages everything; any
// other member, person or bot alike, takes the strongest grant naming
// them or a team they are in, and the organization's default where no
// page above says anything.
export function roleOf(state: State, page: Page, who: string): Role | null {
  if (who === ME) return "manage";
  const { grants, from } = grantsOf(state, page);
  if (!from) return state.orgDefault;
  let best: Role | null = from.restricted
    ? null
    : (from.orgRole ?? state.orgDefault);
  for (const g of grants) {
    const team = TEAMS.find((t) => t.id === g.who);
    if (g.who === who || team?.members.includes(who))
      if (!best || RANK[g.role] > RANK[best]) best = g.role;
  }
  return best;
}

export const canEdit = (role: Role | null) =>
  role === "edit" || role === "manage";
