import { fillHands } from "@garam/design/hooks/use-handed";

import type { Calls } from "./place";
import { plain } from "./unreached";

// What an object of the core answers that is no write in hand: its name
// alone, or the same of the object it is or answers.
export type Uncounted<T> = {
  [K in keyof T]?: NonNullable<T[K]> extends (...args: never[]) => infer R
    ? R extends PromiseLike<unknown>
      ? true
      : Uncounted<R>
    : Uncounted<NonNullable<T[K]>>;
};

// How long a screen has to draw what a write came to.
const TAKEN_IN_MS = 50;

const isObject = (value: unknown): value is object =>
  typeof value === "object" && value !== null;
const isPromise = (value: object): value is PromiseLike<unknown> =>
  typeof (value as { then?: unknown }).then === "function";

// `whole` whose every write counts as in hand until it is answered
// (handsFull), wherever in it the write is: only this window learns
// how it ends. A call `uncounted` does not name is taken for a write,
// so that one forgotten there holds a change and loses nothing. Every
// call passes here, so here too an error of a server not reached is put
// in words (plain) before a screen sees it.
export function countWrites<T extends object>(
  whole: T,
  uncounted: Uncounted<T>,
): T {
  // The same object answered again is the same one to the screens.
  const seen = new WeakMap<object, object>();
  const counted = (one: object, names: Record<string, unknown>): object => {
    const before = seen.get(one);
    if (before) return before;
    const all: Record<string, unknown> = {};
    seen.set(one, all);
    for (const [name, value] of Object.entries(one)) {
      const inner = names[name];
      if (typeof value === "function")
        all[name] = (...args: unknown[]) => answer(value(...args), inner);
      else if (isObject(value) && !Array.isArray(value))
        all[name] = counted(value, isObject(inner) ? { ...inner } : {});
      else all[name] = value;
    }
    return all;
  };
  const answer = (given: unknown, inner: unknown) => {
    if (!isObject(given)) return given;
    if (!isPromise(given))
      return counted(given, isObject(inner) ? { ...inner } : {});
    // Attached before the screen's own, so it runs first.
    given.then(undefined, plain);
    if (inner === true) return given;
    const write = {};
    fillHands(write, true);
    // The screen that asked takes the answer in first: what it sent is
    // then no longer there to be given to the next window.
    const end = () => setTimeout(() => fillHands(write, false), TAKEN_IN_MS);
    given.then(end, end);
    return given;
  };
  return counted(whole, { ...uncounted }) as T;
}

// The core's reads, and what goes on for as long as the page is open or
// is the change itself. A read is asked again by the next window.
export const NOT_WRITES: Uncounted<Calls> = {
  // Each press is taken up again by the app where the page is gone.
  linux: {
    status: true,
    setUp: true,
    cancel: true,
    login: true,
    setLogin: true,
    openLoginSettings: true,
    holds: true,
    removeAll: true,
    signInAnew: true,
    oldLogins: true,
    removeOldLogins: true,
  },
  platform: true,
  signedIn: true,
  keyringLocked: true,
  me: true,
  signInWays: true,
  sessions: true,
  notifications: true,
  language: true,
  participants: true,
  conversation: true,
  conversationEvents: true,
  conversationBetween: true,
  works: true,
  chatWorks: true,
  workSteps: true,
  waiting: true,
  conversations: true,
  orgChats: true,
  chatsOfOrg: true,
  readOrgChat: true,
  suggestions: true,
  takeKept: true,
  chatBots: true,
  chatBotAvailability: true,
  earlierChat: true,
  messageFile: true,
  exchanged: true,
  heldMessages: true,
  heldTasks: true,
  heldComments: true,
  grantRequests: true,
  ownerAsks: true,
  botPermissions: true,
  botWaking: true,
  givenWork: true,
  organizationDecisions: true,
  settings: true,
  automations: true,
  automationFolder: true,
  automationUnusable: true,
  canvasImages: true,
  mailOrganizations: true,
  connectors: true,
  connectorTools: true,
  connectorSignInProgress: true,
  secrets: true,
  siteAddresses: true,
  checkSites: true,
  orgKeys: true,
  slackLink: true,
  groups: true,
  // The update itself, which goes on or begins again on its own.
  runningVersion: true,
  checkUpdate: true,
  prepareUpdate: true,
  installUpdate: true,
  wentBackFrom: true,
  daemonWentBackFrom: true,
  prepareChange: true,
  stayOnVersion: true,
  changeVersion: true,
  takeHanded: true,
  checkPermissions: true,
  computers: true,
  orgRegistration: true,
  orgInvitations: true,
  storeProducts: true,
  storeProduct: true,
  storeCover: true,
  orderingNames: true,
  myOrders: true,
  myOrder: true,
  orgProducts: true,
  productBoard: true,
  receivedOrders: true,
  receivedOrder: true,
  teams: true,
  teamMembers: true,
  teamBots: true,
  presence: true,
  abouts: true,
  orgSeats: true,
  orgSeatTerms: true,
  orgSeatRights: true,
  organizations: true,
  organizationRole: true,
  botEmail: true,
  emailReaders: true,
  emailThread: true,
  emailSpam: true,
  unownedEmail: true,
  members: true,
  botUsage: true,
  coworkSpace: {
    pages: {
      list: true,
      get: true,
      versions: true,
      search: true,
      queryView: true,
      notices: true,
    },
    tree: true,
    children: true,
    node: true,
    backlinks: true,
    mySchedule: true,
    myTodos: true,
    people: true,
    taskPeople: true,
    pins: true,
    room: true,
    roomMessages: true,
    sharing: true,
    managers: true,
    shared: true,
    askableBots: true,
    // What is typed into it is waited for by its own name (writeAll).
    live: true,
  },
  files: {
    about: true,
    readAddress: true,
    viewAddress: true,
    room: true,
    listChildren: true,
    getUpload: true,
    readReply: true,
  },
  tasks: {
    errandBots: true,
    errandPassage: true,
    errandStopped: true,
    reply: true,
    cards: true,
  },
  comments: { list: true },
  closingHeard: true,
  closingStay: true,
  close: true,
  registrations: true,
  seats: true,
  // Asked every so often, and it only takes up what garam answers.
  refreshRegistrations: true,
  personalBotTrouble: true,
  botSwitch: true,
  workspaceKinds: true,
  workspaceDefault: true,
  previewWorkspaceDefault: true,
  botIsolation: true,
  botMixed: true,
  listBots: true,
  daemonStatus: true,
  previewIsolationOff: true,
  earlierMode: true,
  accessTrouble: true,
  takeLink: true,
  checkDelete: true,
  leftFolders: true,
  leftFolderSize: true,
  memory: true,
  screenTargets: true,
  screenActivity: true,
  watchScreen: true,
  changePending: true,
  readBot: true,
  engines: true,
  engineFetches: true,
  login: true,
  accountLogin: true,
  listAccounts: true,
  accountSwitching: { auto: true },
  clouds: { list: true },
  leftRecords: true,
};
