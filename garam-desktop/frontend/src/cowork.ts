import {
  CoworkRoomService,
  CoworkService,
  CoworkShareService,
  DocumentAskService,
  OrgCoworkLiveService,
  OrgCoworkService,
  ParticipantService,
} from "../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import { Events } from "@wailsio/runtime";

import { type LiveCalls, type LiveEditor, openLive } from "./liveEditor";
import type * as document from "../bindings/github.com/garamsh/garam/garam-desktop/internal/document";
import { Kind } from "../bindings/github.com/garamsh/garam/garam-desktop/internal/participant";

// The types of what the Cowork takes and answers are generated from the
// core's Go types (make -C garam-desktop gen); these are the page's
// names for them.
export {
  FieldKind,
  NodeType,
  ExportFormat,
  RunOutcome,
  ShareRole,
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
export type Room = document.Room;
export type RoomMember = document.RoomMember;
export type RoomMessage = document.RoomMessage;
export type RoomMessagePage = document.RoomMessagePage;
export type Meeting = document.Meeting;
export type MeetingDraft = document.MeetingDraft;
export type ActionItem = document.ActionItem;
export type PageSharing = document.PageSharing;
export type PageShare = document.Share;
export type ShareDraft = document.ShareDraft;
export type ShareRecipient = document.Recipient;
export type PageComment = document.Comment;
export type ExportFile = document.ExportFile;

// What the core tells the page of a stream it follows.
const COWORK_LIVE_UPDATE = "cowork-live-update";
const COWORK_LIVE_ENDED = "cowork-live-ended";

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
  // The nodes whose body links a node (ADR-0298).
  backlinks: (id: string) => Promise<CoworkNode[]>;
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
  // A chat room (ADR-0293): who is in it and its meetings, what is
  // said in it, a page at a time, and the meetings held in it.
  room: (id: string) => Promise<Room>;
  setRoomMembers: (id: string, members: string[]) => Promise<Room>;
  roomMessages: (id: string, before: string) => Promise<RoomMessagePage>;
  postRoomMessage: (id: string, body: string) => Promise<RoomMessage>;
  startMeeting: (id: string, draft: MeetingDraft) => Promise<Meeting>;
  endMeeting: (room: string, meeting: string) => Promise<Meeting>;
  addActionItem: (
    room: string,
    meeting: string,
    item: ActionItem,
  ) => Promise<CoworkNode>;
  // A page's sharing (ADR-0299): who it is shared with and what they
  // say about it. A personal page shared keeps a copy on the platform;
  // only an organization's page is published at a public link, so a
  // personal space has no publish.
  sharing: (id: string) => Promise<PageSharing>;
  setShares: (id: string, shares: ShareDraft[]) => Promise<PageSharing>;
  comment: (id: string, body: string) => Promise<PageSharing>;
  publish?: (id: string) => Promise<PageSharing>;
  unpublish?: (id: string) => Promise<PageSharing>;
  exportPage: (
    id: string,
    format: document.ExportFormat,
  ) => Promise<ExportFile>;
  // A page asked of a bot of this PC goes to it as a Markdown file of
  // the owner's chat with it; an organization's server first decides
  // whether the bot may be handed its page (ADR-0319).
  askableBots?: () => Promise<AskableBot[]>;
  // A page or a canvas edited live with the other people and the bots
  // who edit it (ADR-0338): the body is not written whole from here.
  // A space with no such edit writes the body with change.
  live?: (id: string) => Promise<LiveEditor>;
  askBot?: (bot: string, id: string, question: string) => Promise<void>;
}

// A bot of this PC a page is asked about.
export interface AskableBot {
  id: string;
  name: string;
}

// The bots of this PC, whichever space the page is of.
const askableBots = async () =>
  ((await ParticipantService.Participants()) ?? [])
    .filter((p) => p.kind === Kind.KindBot)
    .map((p) => ({ id: p.id, name: p.name }));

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
  backlinks: async (id) => (await CoworkService.CoworkBacklinks(id)) ?? [],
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
  room: async (id) => await CoworkRoomService.CoworkRoom(id),
  setRoomMembers: async (id, members) =>
    await CoworkRoomService.SetCoworkRoomMembers(id, members),
  roomMessages: async (id, before) =>
    await CoworkRoomService.CoworkRoomMessages(id, before),
  postRoomMessage: async (id, body) =>
    await CoworkRoomService.PostCoworkRoomMessage(id, body),
  startMeeting: async (id, draft) =>
    await CoworkRoomService.StartCoworkMeeting(id, draft),
  endMeeting: async (room, meeting) =>
    await CoworkRoomService.EndCoworkMeeting(room, meeting),
  addActionItem: async (room, meeting, item) =>
    await CoworkRoomService.AddCoworkActionItem(room, meeting, item),
  sharing: async (id) => await CoworkShareService.CoworkSharing(id),
  setShares: async (id, shares) =>
    await CoworkShareService.SetCoworkShares(id, shares),
  comment: async (id, body) =>
    await CoworkShareService.CommentCoworkPage(id, body),
  exportPage: async (id, format) =>
    await CoworkShareService.ExportCoworkPage(id, format),
  askableBots,
  askBot: async (bot, id, question) => {
    await DocumentAskService.AskAboutPage(bot, id, question);
  },
};

// The core's live editing of an organization's nodes, and its events.
const liveCalls: LiveCalls = {
  join: async (org, id) => await OrgCoworkLiveService.Join(org, id),
  push: async (org, id, update) =>
    await OrgCoworkLiveService.Push(org, id, update),
  catchUp: async (org, id, vector) =>
    await OrgCoworkLiveService.CatchUp(org, id, vector),
  follow: async (org, id, follow) => {
    await OrgCoworkLiveService.Follow(org, id, follow);
  },
  unfollow: async (follow) => {
    await OrgCoworkLiveService.Unfollow(follow);
  },
  onUpdate: (handler) =>
    Events.On(COWORK_LIVE_UPDATE, (event) => handler(event.data)),
  onEnded: (handler) =>
    Events.On(COWORK_LIVE_ENDED, (event) =>
      handler((event.data as { follow: string }).follow),
    ),
};

const organization = (org: string): CoworkSpace => ({
  storage: "server",
  live: (id) => openLive(liveCalls, org, id),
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
  backlinks: async (id) => (await OrgCoworkService.Backlinks(org, id)) ?? [],
  mySchedule: async () => (await OrgCoworkService.MySchedule(org)) ?? [],
  myTodos: async () => (await OrgCoworkService.MyTodos(org)) ?? [],
  people: async () => (await OrgCoworkService.People(org)) ?? [],
  ...pinsOf(org),
  room: async (id) => await OrgCoworkService.Room(org, id),
  setRoomMembers: async (id, members) =>
    await OrgCoworkService.SetRoomMembers(org, id, members),
  roomMessages: async (id, before) =>
    await OrgCoworkService.RoomMessages(org, id, before),
  postRoomMessage: async (id, body) =>
    await OrgCoworkService.PostRoomMessage(org, id, body),
  startMeeting: async (id, draft) =>
    await OrgCoworkService.StartMeeting(org, id, draft),
  endMeeting: async (room, meeting) =>
    await OrgCoworkService.EndMeeting(org, room, meeting),
  addActionItem: async (room, meeting, item) =>
    await OrgCoworkService.AddActionItem(org, room, meeting, item),
  sharing: async (id) => await OrgCoworkService.Sharing(org, id),
  setShares: async (id, shares) =>
    await OrgCoworkService.SetShares(org, id, shares),
  comment: async (id, body) => await OrgCoworkService.Comment(org, id, body),
  publish: async (id) => await OrgCoworkService.Publish(org, id),
  unpublish: async (id) => await OrgCoworkService.Unpublish(org, id),
  exportPage: async (id, format) =>
    await OrgCoworkService.Export(org, id, format),
  askableBots,
  askBot: async (bot, id, question) => {
    await DocumentAskService.AskAboutOrgPage(org, bot, id, question);
  },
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
