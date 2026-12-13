import {
  CoworkService,
  OrgCoworkService,
  ParticipantService,
} from "../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import type * as document from "../bindings/github.com/garamsh/garam/garam-desktop/internal/document";
import { Kind } from "../bindings/github.com/garamsh/garam/garam-desktop/internal/participant";

// The types of what the Cowork takes and answers are generated from the
// core's Go types (make -C garam-desktop gen); these are the page's
// names for them.
export {
  FieldKind,
  NodeType,
  RunOutcome,
  TodoStatus,
  View as DrawerView,
} from "../bindings/github.com/garamsh/garam/garam-desktop/internal/document";
export type CoworkNode = document.Node;
export type NodeDraft = document.NodeDraft;
export type NodeChange = document.NodeChange;
export type NodeMove = document.NodeMove;
export type Drawer = document.Drawer;
export type Field = document.Field;
export type Schedule = document.Schedule;
export type Todo = document.Todo;
export type Person = document.Person;

// The paths of the two drawers garam keeps in every Cowork.
export const TRASH = ".trash";
export const MEMORY = ".memory";
// How deep drawers nest (ADR-0287).
export const MAX_DEPTH = 3;

// One space's Cowork as the page reads and writes it: the person's own,
// kept on this PC, or an organization's, kept on its server.
export interface CoworkSpace {
  storage: "pc" | "server";
  // Every node outside the trash and the bots' memory, without bodies.
  tree: () => Promise<CoworkNode[]>;
  children: (parent: string) => Promise<CoworkNode[]>;
  node: (id: string) => Promise<CoworkNode>;
  create: (draft: NodeDraft) => Promise<CoworkNode>;
  change: (id: string, change: NodeChange) => Promise<CoworkNode>;
  move: (id: string, move: NodeMove) => Promise<CoworkNode>;
  trash: (id: string) => Promise<CoworkNode>;
  restore: (id: string) => Promise<CoworkNode>;
  purge: (id: string) => Promise<void>;
  // The person's schedules from the whole space that are not over, the
  // earliest first, and their to-dos that are not done, the nearest due
  // first (ADR-0294).
  mySchedule: () => Promise<CoworkNode[]>;
  myTodos: () => Promise<CoworkNode[]>;
  // Who attends a schedule and is assigned a to-do: the space's people,
  // then its bots.
  people: () => Promise<Person[]>;
  // The nodes pinned on top of the tree, the first pinned first.
  pins: () => Promise<string[]>;
  pin: (id: string) => Promise<void>;
  unpin: (id: string) => Promise<void>;
}

// The pins are this PC's for every space (ADR-0291).
const pinsOf = (space: string) => ({
  pins: async () => (await CoworkService.CoworkPins(space)) ?? [],
  pin: async (id: string) => await CoworkService.PinCoworkNode(space, id),
  unpin: async (id: string) => await CoworkService.UnpinCoworkNode(space, id),
});

const personal: CoworkSpace = {
  storage: "pc",
  tree: async () => (await CoworkService.CoworkTree()) ?? [],
  children: async (parent) =>
    (await CoworkService.CoworkChildren(parent)) ?? [],
  node: async (id) => await CoworkService.CoworkNode(id),
  create: async (draft) => await CoworkService.CreateCoworkNode(draft),
  change: async (id, change) =>
    await CoworkService.ChangeCoworkNode(id, change),
  move: async (id, move) => await CoworkService.MoveCoworkNode(id, move),
  trash: async (id) => await CoworkService.TrashCoworkNode(id),
  restore: async (id) => await CoworkService.RestoreCoworkNode(id),
  purge: async (id) => await CoworkService.PurgeCoworkNode(id),
  mySchedule: async () => (await CoworkService.CoworkMySchedule()) ?? [],
  myTodos: async () => (await CoworkService.CoworkMyTodos()) ?? [],
  // On this PC the owner is the one person, and every bot is theirs.
  people: async () =>
    ((await ParticipantService.Participants()) ?? []).map((p) => ({
      id: p.id,
      name: p.name,
      bot: p.kind !== Kind.KindPerson,
      you: p.kind === Kind.KindPerson,
    })),
  ...pinsOf(""),
};

const organization = (org: string): CoworkSpace => ({
  storage: "server",
  tree: async () => (await OrgCoworkService.Tree(org)) ?? [],
  children: async (parent) =>
    (await OrgCoworkService.Children(org, parent)) ?? [],
  node: async (id) => await OrgCoworkService.Node(org, id),
  create: async (draft) => await OrgCoworkService.Create(org, draft),
  change: async (id, change) => await OrgCoworkService.Change(org, id, change),
  move: async (id, move) => await OrgCoworkService.Move(org, id, move),
  trash: async (id) => await OrgCoworkService.Trash(org, id),
  restore: async (id) => await OrgCoworkService.Restore(org, id),
  purge: async (id) => await OrgCoworkService.Purge(org, id),
  mySchedule: async () => (await OrgCoworkService.MySchedule(org)) ?? [],
  myTodos: async () => (await OrgCoworkService.MyTodos(org)) ?? [],
  people: async () => (await OrgCoworkService.People(org)) ?? [],
  ...pinsOf(org),
});

// What the page asks of the core about a space's Cowork: the person's
// own space is the empty id.
export const coworkCore = {
  coworkSpace: (space: string): CoworkSpace =>
    space === "" ? personal : organization(space),
};

export type CoworkCore = typeof coworkCore;

// The depth of a path: how many names it has.
export const depthOf = (path: string) =>
  path === "" ? 0 : path.split("/").length;

// The parent's path of a path.
export const parentOf = (path: string) =>
  path.includes("/") ? path.slice(0, path.lastIndexOf("/")) : "";
