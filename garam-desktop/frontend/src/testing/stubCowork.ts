import { linkTo } from "@garam/design/lib/references";

import {
  type ClosingCore,
  type CoworkCore,
  type CoworkNode,
  type CoworkPages,
  type CoworkSpace,
  DrawerView,
  ExportFormat,
  type Meeting,
  NodeType,
  type PageSharing,
  type Person,
  parentOf,
  ShareRole,
  TodoStatus,
  type RoomMember,
  type RoomMessage,
  type Sheet,
  type StoredPage,
  type StoredVersion,
  TRASH,
  type CoworkMenuState,
} from "../core/coworkCore";

let made = 0;

// A node as a test writes it: a path and a type, the rest filled in.
export const coworkNode = (
  path: string,
  type: NodeType = NodeType.NodePage,
  over: Partial<CoworkNode> = {},
): CoworkNode => ({
  // An id holds no space, as a node's never does.
  id: `n-${path.replace(/\s/g, "_")}`,
  path,
  parent: parentOf(path),
  name: path.slice(path.lastIndexOf("/") + 1),
  type,
  body: "",
  properties: {},
  drawer:
    type === NodeType.NodeDrawer
      ? {
          fields: [],
          defaultType: NodeType.NodePage,
          template: "",
          view: DrawerView.ViewList,
        }
      : undefined,
  schedule:
    type === NodeType.NodeSchedule
      ? { start: "2026-12-15T09:00:00Z", attendees: ["owner"] }
      : undefined,
  todo:
    type === NodeType.NodeTodo
      ? { accountable: "owner", status: TodoStatus.TodoPlanned, runs: [] }
      : undefined,
  author: "owner",
  editor: "owner",
  version: 1,
  createdAt: "2026-12-13T09:00:00Z",
  changedAt: "2026-12-13T09:00:00Z",
  ...over,
});

// Who a test's space has: the owner, who is reading, and a bot.
export const coworkPeople: Person[] = [
  { id: "owner", name: "Ada", bot: false, you: true },
  { id: "loa", name: "Loa", bot: true, you: false },
];

// The page family over the same nodes: a node is a page, its parent the
// node at its parent path, its title its name.
function fakePages(space: {
  storage: CoworkSpace["storage"];
  nodes: CoworkNode[];
  menu: CoworkMenuState;
}): CoworkPages {
  const sheets = new Map<string, Sheet>();
  // The pages that are templates, which no list of pages names.
  const templates = new Set<string>();
  const kept = new Map<string, StoredVersion[]>();
  const watchers = new Set<() => void>();
  const trashed = (n: CoworkNode) => n.path.startsWith(`${TRASH}/`);
  const hidden = (n: CoworkNode) =>
    n.path.startsWith(TRASH) || n.path.startsWith(".memory");
  const find = (id: string) => {
    const n = space.nodes.find((one) => one.id === id);
    if (!n) throw new Error("There is no such page.");
    return n;
  };
  const idAt = (path: string) =>
    space.nodes.find((n) => n.path === path && !hidden(n))?.id ?? "";
  const stored = (n: CoworkNode, body = true): StoredPage =>
    ({
      id: n.id,
      parent: idAt(trashed(n) ? (n.trashedFrom ?? "") : n.parent),
      title: n.name,
      ...(body && { body: n.body }),
      kind:
        n.type === NodeType.NodeChatRoom
          ? "chat_room"
          : n.type === NodeType.NodeCanvas
            ? "canvas"
            : n.type === NodeType.NodeFile
              ? "file"
              : "page",
      properties: n.properties ?? {},
      // As the stores answer it, a sheet nobody wrote included.
      sheet: {
        ownProperties: [],
        ...(sheets.get(n.id) ?? {
          properties: [],
          views: [{ id: "table", name: "table", layout: "table" }],
        }),
      },
      order:
        space.nodes.filter((one) => one.parent === n.parent).indexOf(n) + 1,
      editor: n.editor,
      changedAt: n.changedAt,
      version: n.version,
      ...(trashed(n) && { trashedAt: n.changedAt }),
      role: "manage",
      // A file's body in a test stands for its bytes.
      ...(n.type === NodeType.NodeFile && {
        file: { type: "application/pdf", size: n.body?.length ?? 0 },
      }),
    }) as StoredPage;
  const put = (next: CoworkNode) => {
    const before = find(next.id);
    space.nodes = space.nodes.map((n) =>
      n.id === next.id
        ? next
        : n.path.startsWith(`${before.path}/`)
          ? {
              ...n,
              path: next.path + n.path.slice(before.path.length),
              parent: next.path + n.parent.slice(before.path.length),
            }
          : n,
    );
    return stored(next);
  };
  const keep = (n: CoworkNode) =>
    kept.set(n.id, [
      ...(kept.get(n.id) ?? []),
      {
        version: n.version,
        at: new Date(Date.UTC(2026, 11, 15, 9, n.version)).toISOString(),
        editor: n.editor,
        authors: [n.editor],
        title: n.name,
        body: n.body,
        properties: n.properties ?? {},
      } as StoredVersion,
    ]);
  const write = (id: string, over: Partial<CoworkNode>) => {
    const n = find(id);
    if (!kept.has(id)) keep(n);
    const next = { ...n, ...over, version: n.version + 1 };
    const answer = put(next);
    keep(next);
    return answer;
  };
  const under = (parent: CoworkNode | undefined, name: string) =>
    parent ? `${parent.path}/${name}` : name;
  const place = (id: string, after: string) => {
    const n = find(id);
    const rest = space.nodes.filter((one) => one.id !== id);
    const at = after
      ? rest.findIndex((one) => one.id === after) + 1
      : rest.findIndex((one) => one.parent === n.parent);
    rest.splice(at < 0 ? rest.length : at, 0, n);
    space.nodes = rest;
  };
  return {
    list: async (inTrash) => ({
      pages: space.nodes
        .filter((n) => (inTrash ? trashed(n) : !hidden(n)))
        .filter((n) => !templates.has(n.id))
        .map((n) => stored(n, false)),
      folders: true,
    }),
    get: async (id) => stored(find(id)),
    templates: async () => [...templates].map((id) => stored(find(id), false)),
    saveTemplate: async (of) => {
      const from = find(of);
      made += 1;
      const n = coworkNode(`template-${made}`, NodeType.NodePage, {
        id: `made-${made}`,
        name: from.name,
        body: from.body,
      });
      space.nodes.push(n);
      templates.add(n.id);
      return stored(find(n.id));
    },
    startTemplate: async (template, parent, after) => {
      const from = find(template);
      made += 1;
      const at = parent ? find(parent) : undefined;
      const n = coworkNode(under(at, `started-${made}`), NodeType.NodePage, {
        id: `made-${made}`,
        name: from.name,
        body: from.body,
      });
      space.nodes.push(n);
      place(n.id, after);
      return stored(find(n.id));
    },
    createFolder: async (parent, after) => {
      made += 1;
      const at = parent ? find(parent) : undefined;
      const n = coworkNode(under(at, `untitled-${made}`), NodeType.NodePage, {
        id: `made-${made}`,
        name: "",
      });
      space.nodes.push(n);
      place(n.id, after);
      sheets.set(n.id, { folder: true, properties: [], views: [] } as Sheet);
      return stored(find(n.id));
    },
    create: async (parent, after) => {
      made += 1;
      const at = parent ? find(parent) : undefined;
      const n = coworkNode(under(at, `untitled-${made}`), NodeType.NodePage, {
        id: `made-${made}`,
        name: "",
      });
      space.nodes.push(n);
      place(n.id, after);
      return stored(find(n.id));
    },
    change: async (id, edit) => {
      const n = find(id);
      if (edit.version !== n.version)
        throw new Error("the page changed", {
          cause: { code: "cowork.stale", status: 409 },
        });
      return write(id, {
        ...(edit.title !== null && {
          name: edit.title,
          path: under(
            space.nodes.find((one) => one.path === n.parent),
            edit.title || n.id,
          ),
        }),
        ...(edit.body !== null && { body: edit.body }),
      });
    },
    setValues: async (id, values) =>
      write(id, {
        properties: { ...find(id).properties, ...values } as never,
      }),
    setSheet: async (id, sheet) => {
      sheets.set(id, {
        ...sheet,
        properties: (sheet.properties?.map((d, i) => ({
          ...d,
          id: d.id || `prop-${i + 1}`,
        })) ?? null) as Sheet["properties"],
        ownProperties: (
          sheet.ownProperties ?? sheets.get(id)?.ownProperties
        )?.map((d, i) => ({
          ...d,
          id: d.id || `own-${i + 1}`,
        })) as Sheet["ownProperties"],
      });
      return write(id, {});
    },
    menu: async () => ({ ...space.menu }),
    changeMenu: async (change) => {
      space.menu = { ...space.menu, ...change };
    },
    previewMove: async () => ({ changesAccess: false }),
    move: async (id, parent, after) => {
      const n = find(id);
      const at = parent ? find(parent) : undefined;
      put({
        ...n,
        parent: at?.path ?? "",
        path: under(at, n.path.slice(n.path.lastIndexOf("/") + 1)),
      });
      place(id, after);
      return stored(find(id));
    },
    trash: async (id) => {
      const n = find(id);
      space.nodes = space.nodes
        .filter((one) => !one.path.startsWith(`${n.path}/`))
        .map((one) =>
          one.id === id
            ? {
                ...one,
                path: `${TRASH}/${one.name}`,
                parent: TRASH,
                trashedFrom: one.parent,
              }
            : one,
        );
    },
    restore: async (id) => {
      const n = find(id);
      const parent = n.trashedFrom ?? "";
      put({
        ...n,
        path: parent ? `${parent}/${n.name}` : n.name,
        parent,
        trashedFrom: undefined,
      });
    },
    purge: async (id) => {
      space.nodes = space.nodes.filter((one) => one.id !== id);
    },
    versions: async (id) => kept.get(id) ?? [],
    nameVersion: async (id, version, name) => {
      kept.set(
        id,
        (kept.get(id) ?? []).map((v) =>
          v.version === version ? { ...v, name } : v,
        ),
      );
    },
    revert: async (id, version) => {
      const v = kept.get(id)?.find((one) => one.version === version);
      if (!v) throw new Error("There is no such version.");
      return write(id, { name: v.title, body: v.body ?? "" });
    },
    takeBack: async (id) => stored(find(id)),
    search: async (under, query) => {
      const holds = (text: string | null | undefined) =>
        !!text?.toLowerCase().includes(query.toLowerCase());
      const below = (of: string): StoredPage[] =>
        space.nodes
          .filter((n) => !hidden(n) && stored(n).parent === of)
          .flatMap((n) => [stored(n), ...below(n.id)]);
      return below(under).filter((p) => holds(p.title) || holds(p.body));
    },
    queryView: async (id, _, sort) => {
      const inside = space.nodes
        .filter((n) => !hidden(n) && stored(n).parent === id)
        .map((n) => stored(n, false));
      if (sort?.property !== "title") return inside;
      const way = sort.direction === "ascending" ? 1 : -1;
      return inside.sort((a, b) => way * a.title.localeCompare(b.title));
    },
    watch: (_, changed) => {
      watchers.add(changed);
      return () => void watchers.delete(changed);
    },
    notices: async () => ({ locked: "", damaged: "" }),
    unlock: async () => {},
  };
}

// A Cowork kept in memory, as a test's core answers it: what the page
// writes changes what it reads next. Every schedule and to-do is the
// person's, as on this PC.
export function fakeCowork(
  nodes: CoworkNode[],
  storage: CoworkSpace["storage"] = "pc",
  pinned: string[] = [],
  // Who may join a room; the first is who the page writes as.
  people: RoomMember[] = [{ id: "owner", name: "Sauce", bot: false }],
): CoworkSpace & {
  nodes: CoworkNode[];
  pinned: string[];
  menu: CoworkMenuState;
  rooms: Map<
    string,
    { members: string[]; messages: RoomMessage[]; meetings: Meeting[] }
  >;
  sharings: Map<string, PageSharing>;
  // What was asked of a bot about a page, in order; a refusal set here
  // answers every ask, which then records nothing.
  asked: { bot: string; id: string; question: string }[];
  refuseAsk?: Error;
} {
  const roomOf = (id: string) => {
    let r = space.rooms.get(id);
    if (!r) {
      r = { members: [], messages: [], meetings: [] };
      space.rooms.set(id, r);
    }
    return r;
  };
  const named = (id: string) =>
    people.find((p) => p.id === id) ?? { id, name: "", bot: false };
  const view = (id: string) => {
    const r = roomOf(id);
    const meetings = [...r.meetings].reverse();
    return {
      members: r.members.map(named),
      live: meetings.find((m) => !m.endedAt),
      meetings,
      joinable: people,
    };
  };
  const me = people[0].id;
  const sharingOf = (id: string) => {
    let s = space.sharings.get(id);
    if (!s) {
      s = {
        shares: [],
        recipients: [
          { id: "grn:acme/iam/user/bob", name: "Bob", bot: false, org: "acme" },
        ],
        shared: false,
        bytes: 0,
        limit: 100 << 20,
      };
      space.sharings.set(id, s);
    }
    return s;
  };
  const live = () =>
    space.nodes.filter(
      (n) => !n.path.startsWith(".trash") && !n.path.startsWith(".memory"),
    );
  const space = {
    storage,
    nodes: [...nodes],
    pinned: [...pinned],
    menu: { order: [], collapsed: [], hidden: [] },
    asked: [] as { bot: string; id: string; question: string }[],
    refuseAsk: undefined as Error | undefined,
    askableBots: async () => [{ id: "loa", name: "Loa" }],
    askBot: async (bot: string, id: string, question: string) => {
      if (space.refuseAsk) throw space.refuseAsk;
      space.asked.push({ bot, id, question });
    },
    mySchedule: async () =>
      live()
        .filter((n) => n.schedule)
        .sort((a, b) =>
          (a.schedule?.start ?? "").localeCompare(b.schedule?.start ?? ""),
        ),
    myTodos: async () =>
      live()
        .filter((n) => n.todo && n.todo.status !== TodoStatus.TodoDone)
        .sort((a, b) =>
          (a.todo?.due || "9999").localeCompare(b.todo?.due || "9999"),
        ),
    people: async () => coworkPeople,
    taskPeople: async () => coworkPeople,
    rooms: new Map<
      string,
      { members: string[]; messages: RoomMessage[]; meetings: Meeting[] }
    >(),
    sharings: new Map<string, PageSharing>(),
    sharing: async (id: string) => ({ ...sharingOf(id) }),
    ...(storage === "pc" && {
      shared: async (id: string) => !!sharingOf(id).shared,
    }),
    setShares: async (
      id: string,
      shares: Parameters<CoworkSpace["setShares"]>[1],
    ) => {
      const s = sharingOf(id);
      s.shares = shares.map((d, i) => ({
        id: `share-${i + 1}`,
        recipient: d.recipient,
        name:
          s.recipients?.find((r) => r.id === d.recipient)?.name ?? d.recipient,
        bot: false,
        role: d.role || ShareRole.RoleComment,
        ...(d.pageOnly && { pageOnly: true }),
        by: me,
        at: "2026-12-14T09:00:00Z",
      }));
      s.shared = storage === "pc" && shares.length > 0;
      return { ...s };
    },
    ...(storage === "server"
      ? {
          publish: async (id: string) => {
            const s = sharingOf(id);
            s.publicLink = `https://garam.example/p/token-${id}`;
            return { ...s };
          },
          unpublish: async (id: string) => {
            const s = sharingOf(id);
            s.publicLink = undefined;
            return { ...s };
          },
        }
      : {}),
    exportPage: async (id: string, format: ExportFormat) => {
      const n = await space.node(id);
      return format === ExportFormat.ExportHTML
        ? {
            name: `${n.name}.html`,
            mediaType: "text/html; charset=utf-8",
            content: `<!doctype html><title>${n.name}</title><h1>${n.name}</h1>`,
          }
        : {
            name: `${n.name}.md`,
            mediaType: "text/markdown; charset=utf-8",
            content: `# ${n.name}\n\n${n.body}`,
          };
    },
    tree: async () =>
      space.nodes.filter(
        (n) => !n.path.startsWith(".trash") && !n.path.startsWith(".memory"),
      ),
    children: async (parent: string) =>
      space.nodes.filter((n) => n.parent === parent),
    node: async (id: string) => {
      const n = space.nodes.find((one) => one.id === id);
      if (!n) throw new Error("There is no such item.");
      return n;
    },
    create: async (draft: Parameters<CoworkSpace["create"]>[0]) => {
      const parent = space.nodes.find((n) => n.path === draft.parent);
      const path = draft.parent ? `${draft.parent}/${draft.name}` : draft.name;
      if (space.nodes.some((n) => n.path === path))
        throw new Error("This folder already holds an item with that name.");
      made += 1;
      const n = coworkNode(
        path,
        draft.type || parent?.drawer?.defaultType || NodeType.NodePage,
        { id: `made-${made}`, properties: draft.properties ?? {} },
      );
      space.nodes.push(n);
      return n;
    },
    change: async (
      id: string,
      change: Parameters<CoworkSpace["change"]>[1],
    ) => {
      const n = await space.node(id);
      const next = {
        ...n,
        ...(change.drawer ? { drawer: change.drawer } : {}),
        ...(change.body !== null ? { body: change.body } : {}),
        ...(change.schedule ? { schedule: change.schedule } : {}),
        ...(change.todo
          ? {
              todo: {
                ...change.todo,
                accountable:
                  change.todo.accountable || change.todo.assignee || me,
                runs: n.todo?.runs ?? [],
              },
            }
          : {}),
        version: n.version + 1,
      };
      space.nodes = space.nodes.map((one) => (one.id === id ? next : one));
      return next;
    },
    move: async (id: string, move: Parameters<CoworkSpace["move"]>[1]) => {
      const n = await space.node(id);
      const name = move.name || n.name;
      const path = move.parent ? `${move.parent}/${name}` : name;
      const next = { ...n, path, parent: move.parent, name };
      space.nodes = space.nodes.map((one) => (one.id === id ? next : one));
      return next;
    },
    trash: async (id: string) => {
      const n = await space.node(id);
      const next = {
        ...n,
        path: `${TRASH}/${n.name}`,
        parent: TRASH,
        trashedFrom: n.parent,
      };
      space.nodes = space.nodes
        .filter((one) => !one.path.startsWith(`${n.path}/`))
        .map((one) => (one.id === id ? next : one));
      return next;
    },
    restore: async (id: string) => {
      const n = await space.node(id);
      const parent = n.trashedFrom ?? "";
      const next = {
        ...n,
        path: parent ? `${parent}/${n.name}` : n.name,
        parent,
        trashedFrom: undefined,
      };
      space.nodes = space.nodes.map((one) => (one.id === id ? next : one));
      return next;
    },
    purge: async (id: string) => {
      space.nodes = space.nodes.filter((one) => one.id !== id);
    },
    backlinks: async (id: string) =>
      space.nodes
        .filter(
          (n) =>
            n.id !== id &&
            !n.path.startsWith(".trash") &&
            n.body?.includes(`(node:${id})`),
        )
        .map((n) => ({ ...n, body: "" }))
        .sort((a, b) => a.path.localeCompare(b.path)),
    pins: async () => [...space.pinned],
    pin: async (id: string) => {
      if (!space.pinned.includes(id)) space.pinned.push(id);
    },
    unpin: async (id: string) => {
      space.pinned = space.pinned.filter((one) => one !== id);
    },
    room: async (id: string) => view(id),
    setRoomMembers: async (id: string, members: string[]) => {
      roomOf(id).members = [...members];
      return view(id);
    },
    roomMessages: async (id: string) => ({
      messages: [...roomOf(id).messages],
    }),
    postRoomMessage: async (id: string, body: string) => {
      const r = roomOf(id);
      if (!r.members.includes(me)) r.members.push(me);
      const m = {
        id: `m-${r.messages.length + 1}`,
        sender: me,
        body,
        sentAt: "2026-12-15T10:06:00Z",
      };
      r.messages.push(m);
      return m;
    },
    startMeeting: async (
      id: string,
      draft: Parameters<CoworkSpace["startMeeting"]>[1],
    ) => {
      const room = await space.node(id);
      const page = await space.create({
        parent: draft.parent ?? room.parent,
        name: draft.name,
        type: NodeType.NodePage,
        body: draft.body ?? null,
        properties: {},
        drawer: null,
        schedule: null,
        todo: null,
      });
      page.body = draft.body ?? "";
      const m: Meeting = {
        id: `meeting-${page.id}`,
        room: id,
        page: page.id,
        pagePath: page.path,
        name: page.name,
        noteTaker: draft.noteTaker,
        startedBy: me,
        startedAt: "2026-12-15T10:00:00Z",
      };
      roomOf(id).meetings.push(m);
      return m;
    },
    endMeeting: async (room: string, meeting: string) => {
      const m = roomOf(room).meetings.find((one) => one.id === meeting);
      if (!m) throw new Error("There is no such meeting in this room.");
      m.endedAt = "2026-12-15T10:30:00Z";
      return m;
    },
    addActionItem: async (
      room: string,
      meeting: string,
      item: Parameters<CoworkSpace["addActionItem"]>[2],
    ) => {
      const m = roomOf(room).meetings.find((one) => one.id === meeting);
      if (!m) throw new Error("There is no such meeting in this room.");
      const page = await space.node(m.page);
      const todo = await space.create({
        parent: item.parent ?? page.parent,
        name: item.name,
        type: NodeType.NodeTodo,
        body: null,
        properties: {},
        drawer: null,
        schedule: null,
        todo: null,
      });
      await space.change(page.id, {
        body: `${page.body}- [ ] ${linkTo(todo.name, todo.id)}\n`,
        version: page.version,
        properties: null,
        drawer: null,
        schedule: null,
        todo: null,
      });
      return todo;
    },
  };
  return Object.assign(space, { pages: fakePages(space) });
}

// A core with an empty Cowork in every space.
export const stubCowork: CoworkCore & ClosingCore = {
  onClosing: () => () => {},
  closingUnwritten: async () => {},
  closingHeard: async () => {},
  closingStay: async () => {},
  close: async () => {},
  coworkSpace: () => fakeCowork([]),
};
