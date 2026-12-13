import {
  type CoworkCore,
  type CoworkNode,
  type CoworkSpace,
  DrawerView,
  NodeType,
  parentOf,
  TRASH,
} from "./cowork";

let made = 0;

// A node as a test writes it: a path and a type, the rest filled in.
export const coworkNode = (
  path: string,
  type: NodeType = NodeType.NodePage,
  over: Partial<CoworkNode> = {},
): CoworkNode => ({
  id: `n-${path}`,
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
  author: "owner",
  editor: "owner",
  version: 1,
  createdAt: "2026-12-13T09:00:00Z",
  changedAt: "2026-12-13T09:00:00Z",
  ...over,
});

// A Cowork kept in memory, as a test's core answers it: what the page
// writes changes what it reads next.
export function fakeCowork(
  nodes: CoworkNode[],
  storage: CoworkSpace["storage"] = "pc",
  pinned: string[] = [],
): CoworkSpace & { nodes: CoworkNode[]; pinned: string[] } {
  const space = {
    storage,
    nodes: [...nodes],
    pinned: [...pinned],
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
        throw new Error("This drawer already holds an item with that name.");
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
    pins: async () => [...space.pinned],
    pin: async (id: string) => {
      if (!space.pinned.includes(id)) space.pinned.push(id);
    },
    unpin: async (id: string) => {
      space.pinned = space.pinned.filter((one) => one !== id);
    },
  };
  return space;
}

// A core with an empty Cowork in every space.
export const stubCowork: CoworkCore = {
  coworkSpace: () => fakeCowork([]),
};
