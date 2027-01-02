import { type BotLook, parseBotLook } from "@garam/design/lib/bot-look";
import type { FilePort } from "@garam/design/cowork/files/port";
import type { Managers } from "@garam/design/cowork/port/model";

import {
  ClosingService,
  CoworkPageService,
  CoworkRoomService,
  CoworkService,
  CoworkShareService,
  DocumentAskService,
  OrgCoworkLiveService,
  OrgCoworkService,
  ParticipantService,
  WorkTaskService,
} from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import { Events } from "@wailsio/runtime";

import {
  type LiveCalls,
  type LiveCursor,
  type LiveEditor,
  openLive,
} from "../cowork/liveEditor";
import type { PageCursor } from "@garam/design/cowork/port/port";
import { writingCalls, type WritingCalls } from "../cowork/coworkDrafts";
import { type CommentCalls, commentCalls } from "./comments";
import { OWNER } from "./hub";
import { type TaskCalls, taskCalls } from "./tasks";
import { type SkillCalls, skillAdminCore } from "./skillAdmin";
import { type LibraryCalls, skillLibraryCore } from "./skillLibrary";
import { type SharedWithMeCalls, sharedWithMeCalls } from "./sharedWithMe";
import type * as document from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/document";
import type { Sheet } from "../../bindings/github.com/garamsh/garam/lib/cowork";
import { Kind } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/participant";
import { filePort } from "../cowork/coworkFiles";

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
} from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/document";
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
export type ExportFile = document.ExportFile;
export type StoredPage = document.CoworkPage;
export type StoredVersion = document.CoworkPageVersion;
export type { Sheet };

// What the core tells the page of a stream it follows.
const COWORK_LIVE_UPDATE = "cowork-live-update";
const COWORK_LIVE_ENDED = "cowork-live-ended";
const COWORK_LIVE_CURSOR = "cowork-live-cursor";

// The paths of the two drawers garam keeps in every Cowork.
export const TRASH = ".trash";
export const MEMORY = ".memory";
// How deep drawers nest (ADR-0287).
export const MAX_DEPTH = 3;

// One space's Cowork as the page reads and writes it: the person's own,
// kept on this PC, or an organization's, kept on its server.
export interface CoworkSpace {
  storage: "pc" | "server";
  // The pages by ID, which the shared screens read and write.
  pages: CoworkPages;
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
  // Who a task is given to and a page calls: people, and in an
  // organization the bots on a cluster the reader may chat with.
  taskPeople: () => Promise<Person[]>;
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
  // Where `listedOnly` is said, whether only those listed reach the
  // page, which an organization's page alone is narrowed to.
  setShares: (
    id: string,
    shares: ShareDraft[],
    listedOnly?: boolean,
  ) => Promise<PageSharing>;
  // Who manages an organization's page, null where its platform does
  // not tell; absent for a page of one's own.
  managers?: (id: string) => Promise<Managers | null>;
  // Whether this PC's record says it shares a personal page, which is
  // answered signed out and offline too.
  shared?: (id: string) => Promise<boolean>;
  // The ways out of a personal page's comments that cannot be read, each
  // taken only once the person confirms it.
  forgetShare?: (id: string) => Promise<void>;
  setAsideComments?: (id: string) => Promise<void>;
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

// The page family of one space (ADR-0363), as the core answers it.
// A key a page's children are ordered by, as the core takes it.
export interface SortKey {
  property: string;
  direction: "ascending" | "descending";
}

export interface CoworkPages {
  // Every page outside the trash, or those in it, without bodies, and
  // whether the space is known to keep folders.
  list: (
    trashed: boolean,
  ) => Promise<{ pages: StoredPage[]; folders: boolean }>;
  get: (id: string) => Promise<StoredPage>;
  create: (parent: string, after: string) => Promise<StoredPage>;
  // A null title or body is left as it is.
  change: (
    id: string,
    edit: { title: string | null; body: string | null; version: number },
  ) => Promise<StoredPage>;
  setValues: (
    id: string,
    values: Record<string, unknown>,
  ) => Promise<StoredPage>;
  setSheet: (id: string, sheet: Sheet, version: number) => Promise<StoredPage>;
  // `confirmed` is the stamp of the change of access the person agreed
  // to (previewMove).
  move: (
    id: string,
    parent: string,
    after: string,
    confirmed?: string,
  ) => Promise<StoredPage>;
  // What a move would change of who reaches the page, asked before it.
  previewMove: (
    id: string,
    parent: string,
    after: string,
  ) => Promise<MoveEffect>;
  // How the person's menu of the space stands, and a change of the
  // lists it names.
  menu: () => Promise<CoworkMenuState>;
  changeMenu: (change: Partial<CoworkMenuState>) => Promise<void>;
  trash: (id: string) => Promise<void>;
  restore: (id: string) => Promise<void>;
  // Deletes a page in the trash for good.
  purge: (id: string) => Promise<void>;
  versions: (id: string) => Promise<StoredVersion[]>;
  nameVersion: (id: string, version: number, name: string) => Promise<void>;
  revert: (id: string, version: number, under: boolean) => Promise<StoredPage>;
  takeBack: (id: string, who: string, since: number) => Promise<StoredPage>;
  createFolder: (parent: string, after: string) => Promise<StoredPage>;
  // An organization's templates, without their bodies (ADR-0436).
  templates: () => Promise<StoredPage[]>;
  saveTemplate: (id: string) => Promise<StoredPage>;
  startTemplate: (
    template: string,
    parent: string,
    after: string,
  ) => Promise<StoredPage>;
  // The pages below `under` whose name or body holds `query`.
  search: (under: string, query: string) => Promise<StoredPage[]>;
  queryView: (
    id: string,
    layout: string,
    sort?: SortKey,
  ) => Promise<StoredPage[]>;
  // Tells of what others and bots write to a page until the returned
  // function is called.
  watch: (
    id: string,
    changed: () => void,
    cursors?: (cursors: PageCursor[], body: string) => void,
  ) => (() => void) & {
    // Where the person's caret is, for a space that tells others.
    place?: (at: number | null, body: string) => void;
  };
  // What is wrong with the person's own Cowork; both empty elsewhere.
  // locked is the code of why it takes no writing.
  notices: () => Promise<{ locked: string; damaged: string }>;
  // Asks the keychain for the key of the person's locked Cowork again.
  unlock: () => Promise<void>;
}

export interface CoworkMenuState {
  order: string[];
  collapsed: string[];
  hidden: string[];
  // Absent while the person has made none of their own.
  favorites?: string[];
}

export interface MoveEffect {
  changesAccess: boolean;
  stamp?: string;
  // The space's server cannot say.
  unknown?: boolean;
}

const menuOf = (menu: document.CoworkMenu): CoworkMenuState => ({
  order: menu.order ?? [],
  collapsed: menu.collapsed ?? [],
  hidden: menu.hidden ?? [],
  ...(menu.favorites && { favorites: menu.favorites }),
});

// The page calls every space answers the same way.
const pagesOf = (space: string) => ({
  list: async (trashed: boolean) => {
    const listed = await CoworkPageService.Pages(space, trashed);
    return { pages: listed.pages ?? [], folders: listed.folders };
  },
  get: (id: string) => CoworkPageService.Page(space, id),
  create: async (parent: string, after: string) =>
    await CoworkPageService.Create(space, parent, after),
  createFolder: async (parent: string, after: string) =>
    await CoworkPageService.CreateFolder(space, parent, after),
  templates: async () => (await CoworkPageService.Templates(space)) ?? [],
  saveTemplate: async (id: string) =>
    await CoworkPageService.SaveTemplate(space, id),
  startTemplate: async (template: string, parent: string, after: string) =>
    await CoworkPageService.StartTemplate(space, template, parent, after),
  search: async (under: string, query: string) =>
    (await CoworkPageService.Search(space, under, query)) ?? [],
  change: async (
    id: string,
    edit: { title: string | null; body: string | null; version: number },
  ) => await CoworkPageService.Change(space, id, edit),
  setValues: async (id: string, values: Record<string, unknown>) =>
    await CoworkPageService.SetValues(space, id, values),
  setSheet: async (id: string, sheet: Sheet, version: number) =>
    await CoworkPageService.SetSheet(space, id, sheet, version),
  move: async (id: string, parent: string, after: string, confirmed?: string) =>
    await CoworkPageService.Move(space, id, parent, after, confirmed ?? ""),
  previewMove: async (id: string, parent: string, after: string) =>
    await CoworkPageService.PreviewMove(space, id, parent, after),
  menu: async () => menuOf(await CoworkPageService.Menu(space)),
  changeMenu: async (change: Partial<CoworkMenuState>) => {
    await CoworkPageService.ChangeMenu(space, change);
  },
  trash: async (id: string) => await CoworkPageService.Trash(space, id),
  restore: async (id: string) => await CoworkPageService.Restore(space, id),
  versions: async (id: string) =>
    (await CoworkPageService.Versions(space, id)) ?? [],
  nameVersion: async (id: string, version: number, name: string) =>
    await CoworkPageService.NameVersion(space, id, version, name),
  revert: async (id: string, version: number, under: boolean) =>
    await CoworkPageService.Revert(space, id, version, under),
  takeBack: async (id: string, who: string, since: number) =>
    await CoworkPageService.TakeBack(space, id, who, since),
  queryView: async (id: string, layout: string, sort?: SortKey) =>
    (await CoworkPageService.QueryView(
      space,
      id,
      layout as Parameters<typeof CoworkPageService.QueryView>[2],
      (sort ?? null) as Parameters<typeof CoworkPageService.QueryView>[3],
    )) ?? [],
});

const personalPages: CoworkPages = {
  ...pagesOf(""),
  purge: async (id) => await CoworkPageService.Purge(id),
  watch: (id, changed) =>
    Events.On("cowork-changed", (event) => {
      const node = (event.data as { node?: string } | undefined)?.node;
      if (!id || !node || node === id) changed();
    }),
  notices: async () => await CoworkPageService.Notices(),
  unlock: async () => await CoworkPageService.Unlock(),
};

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

// On this PC the owner is the one person, named as they are signed in
// and as this PC names them where nobody is or that is not read, and
// every bot is theirs. A bot carries the look it was saved with, as the
// chat draws it.
const participants = async () => {
  const [all, signedIn] = await Promise.all([
    ParticipantService.Participants(),
    WorkTaskService.OwnName().catch(() => ""),
  ]);
  return (all ?? []).map((p) => ({
    id: p.id,
    name: (p.id === OWNER && signedIn) || p.name,
    bot: p.kind !== Kind.KindPerson,
    you: p.kind === Kind.KindPerson,
    look: p.look ? answered(parseBotLook(p.look, p.id)) : undefined,
  }));
};

// A saved look in the shape the people of an organization carry theirs,
// where an empty slot is left out.
const answered = ({ color, head, face, tool }: BotLook) => ({
  color,
  head: head ?? undefined,
  face: face ?? undefined,
  tool: tool ?? undefined,
});

const personal: CoworkSpace = {
  storage: "pc",
  pages: personalPages,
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
  people: participants,
  taskPeople: participants,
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
  shared: async (id) => await CoworkShareService.CoworkShared(id),
  forgetShare: async (id) => await CoworkShareService.ForgetCoworkShare(id),
  setAsideComments: commentCalls.setAside,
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
  cursor: async (org, id, connection, at) =>
    await OrgCoworkLiveService.Cursor(org, id, connection, at),
  onCursor: (handler) =>
    Events.On(COWORK_LIVE_CURSOR, (event) => handler(event.data as LiveCursor)),
};

const orgPages = (org: string): CoworkPages => ({
  ...pagesOf(org),
  purge: async (id) => await OrgCoworkService.Purge(org, id),
  // Others' writing reaches an organization's page over its live
  // document; a page the platform does not edit live is read again only
  // as the person returns to it.
  watch: (id, changed, cursors) => {
    let closed = false;
    let editor: LiveEditor | undefined;
    openLive(liveCalls, org, id).then(
      (opened) => {
        if (closed) {
          void opened.leave();
          return;
        }
        editor = opened;
        opened.onRemote(() => changed());
        if (cursors) opened.onCursors(cursors);
      },
      () => undefined,
    );
    const stop = () => {
      closed = true;
      void editor?.leave();
    };
    // The screen says its place again at the next move of the caret
    // where the stream was not open yet.
    stop.place = (at: number | null, body: string) => editor?.place(at, body);
    return stop;
  },
  notices: async () => ({ locked: "", damaged: "" }),
  unlock: async () => {},
});

const organization = (org: string): CoworkSpace => ({
  storage: "server",
  pages: orgPages(org),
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
  taskPeople: async () => (await OrgCoworkService.TaskPeople(org)) ?? [],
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
  setShares: async (id, shares, listedOnly) =>
    await OrgCoworkService.SetShares(org, id, shares, listedOnly ?? null),
  managers: async (id) => {
    const is = await OrgCoworkService.Managers(org, id);
    return is && { who: is.who ?? [], partial: is.partial };
  },
  publish: async (id) => await OrgCoworkService.Publish(org, id),
  unpublish: async (id) => await OrgCoworkService.Unpublish(org, id),
  exportPage: async (id, format) =>
    await OrgCoworkService.Export(org, id, format),
  askableBots,
  askBot: async (bot, id, question) => {
    await DocumentAskService.AskAboutOrgPage(org, bot, id, question);
  },
});

// The event the core sends when the app is asked to close.
const APP_CLOSING = "app-closing";

// What the page asks of the core about closing the app, which waits on
// what Cowork has not kept.
export const closingCore = {
  // Calls ask when the app is asked to close: the core then holds it
  // open until it is told to close, or that the person stays. A quiet
  // ask is a signalled quit, which nothing holds and no person is asked.
  onClosing: (ask: (quiet: boolean) => void, listening?: () => void) => {
    const off = Events.On(APP_CLOSING, (event) => ask(event.data === true));
    void ClosingService.Watch().then(listening);
    return off;
  },
  closingUnwritten: async (seq: number, holds: boolean) =>
    await ClosingService.Unwritten(seq, holds),
  closingHeard: async () => await ClosingService.Heard(),
  closingStay: async () => await ClosingService.Stay(),
  close: async () => await ClosingService.Close(),
};

export type ClosingCore = typeof closingCore;

// What the page asks of the core about a space's Cowork: the person's
// own space is the empty id.
export const coworkCore: CoworkCore = {
  skills: skillAdminCore,
  library: skillLibraryCore,
  coworkSpace: (space: string): CoworkSpace =>
    space === "" ? personal : organization(space),
  files: filePort,
  tasks: taskCalls,
  writings: writingCalls,
  comments: commentCalls,
  sharedWithMe: sharedWithMeCalls,
};

export interface CoworkCore {
  coworkSpace: (space: string) => CoworkSpace;
  // The files of a space; absent, the screens draw and take none.
  files?: (space: string) => FilePort;
  // The tasks of the spaces; absent, the screens draw and offer none.
  tasks?: TaskCalls;
  comments?: CommentCalls;
  // The store of unsaved writing; absent, it is in memory alone.
  writings?: WritingCalls;
  // The organizations' skills; absent, the screens draw none.
  skills?: SkillCalls;
  // The person's own skills and the public list; absent, the screens
  // draw neither.
  library?: LibraryCalls;
  // What others shared with the account; absent, the screens list none.
  sharedWithMe?: SharedWithMeCalls;
}

// The depth of a path: how many names it has.
export const depthOf = (path: string) =>
  path === "" ? 0 : path.split("/").length;

// The parent's path of a path.
export const parentOf = (path: string) =>
  path.includes("/") ? path.slice(0, path.lastIndexOf("/")) : "";
