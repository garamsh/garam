import { Browser, Clipboard, Events } from "@wailsio/runtime";

import type * as daemon from "../../bindings/github.com/garamsh/garam/bot/api/daemon/v1alpha1";
import {
  CloudService,
  DaemonService,
  EngineFetchService,
  EngineService,
  EngineAccountService,
  IsolationSwitchService,
  LoginService,
  MemoryService,
  ParticipantService,
  LinkService,
  PlaceService,
  PlatformService,
  RegisteredBotService,
  ScreenService,
} from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import { linux, type LinuxPort } from "./linux";
import type * as app from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import type * as engine from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/engine";
import type * as place from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/place";
import { accountCore } from "./account";
import { hubCore } from "./hub";
import { remotePart } from "./remote";
import { closingCore, coworkCore } from "./coworkCore";
import { organizationCore } from "./organization";
import { registeredBotCore } from "./registeredBots";
import { workspaceCore } from "../bots/workspaceKind";

// The types of what the place takes and answers are generated from the
// core's and the daemon's Go types (make -C garam-desktop gen); these
// are the page's names for them.
import type { AccountSwitching, Clouds } from "../auth/accounts";
import { countWrites, NOT_WRITES } from "./countWrites";

export {
  SwitchOutcome,
  AdmitOutcome,
  ListingState,
  AccountsState,
  LoginState,
  MemoryState,
  RecordState,
  StartOutcome,
} from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
export {
  DeleteStep,
  Fault,
  StopMode,
} from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/place";
export type CloudAccount = app.CloudAccount;
export type FinishedTask = daemon.FinishedTask;
// An item a worker or subagent of a bot's task works on (interface 12's
// ACT-9, release 0.19.0).
export type WorkItem = daemon.WorkItem;
export type Bot = place.Bot;
export type Listing = app.Listing;
export type DaemonStatus = app.DaemonStatus;
export type DaemonStart = app.DaemonStart;
export type MemoryView = app.MemoryView;
// A target of a Bot that shows a screen, and what the owner does at one
// they hold (interface 12's SCREEN-1, SCREEN-5).
export type ScreenTarget = daemon.ScreenTarget;
export type ScreenInput = daemon.ScreenInput;
// A screen target a bot operates, the owner holds or a watch looks at.
export type ScreenActivity = app.ScreenActivity;
export type DaemonAdmit = app.DaemonAdmit;
export type StopAnswer = app.StopAnswer;
// A Bot of the place read whole, which a change is written from.
export type BotSettings = place.Described;
export type LoginSession = daemon.LoginSession;
// The place's Claude login, which the PC's bots use. It holds no
// credential: the daemon keeps the token, and the app never sees it.
export type Login = place.Login;
// An engine garam fetches for the bots of a Mac, and how far that is.
export type EngineFetch = app.EngineFetch;
// An engine of the core's catalog: its name, whether this PC holds it
// and how it signs in.
export type Engine = engine.Engine;
export {
  Advice,
  SignInKind,
} from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/engine";
export type LoginAnswer = app.LoginAnswer;
export type AccountsAnswer = app.AccountsAnswer;
export type LeftRecords = place.LeftRecords;
export type LeftFolder = place.LeftFolder;
// One login an engine runs on, which holds no credential.
export type EngineAccount = place.EngineAccount;

// The event the core sends when a notification is clicked, which
// cmd/garam-desktop spells too.
const OPEN_BOT = "open-bot";
// AccessTrouble is a registered bot whose organization is not told who
// opened it.
export interface AccessTrouble {
  organization: string;
  name: string;
  failures: number;
  full: boolean;
  error: string;
}

const ACCESS_NOTICE = "botaccess:notice";
const REGISTRATION_ENDED = "registeredbot:ended";
// The event the core sends when a chat's notification is clicked, with
// an OpenedChat.
const OPEN_CHAT = "open-chat";
// The event the core emits when a garam:// address is opened;
// internal/app/link.go spells it too.
const LINK_OPENED = "link:opened";
const PLATFORM_CHANGED = "platform:changed";
const WALK = "history:walk";

// The chat a clicked notification names: the participant whose chat
// with the owner it is, and the message in it told of.
export interface OpenedChat {
  participant: string;
  message: string;
  // Which of the participant's chats to open, absent where the one
  // chosen before is to stay.
  chat?: string;
  // The work of the bot's the panel opens at; no event carries one.
  work?: string;
}

// The OpenedChat an open-chat event carries, or undefined where it
// carries anything else.
export function openedChat(data: unknown): OpenedChat | undefined {
  if (
    typeof data !== "object" ||
    data === null ||
    !("participant" in data) ||
    !("message" in data)
  )
    return undefined;
  const { participant, message } = data;
  if (typeof participant !== "string" || typeof message !== "string")
    return undefined;
  const chat = "chat" in data ? data.chat : undefined;
  return typeof chat === "string"
    ? { participant, message, chat }
    : { participant, message };
}

// What the core tells the page of a watch of a Bot's screen.
const SCREEN_FRAME = "screen:frame";
const SCREEN_ENDED = "screen:ended";

// What the page asks of the core. The page holds no socket and no
// token: the core reaches the daemon.
const calls = {
  ...accountCore,
  ...hubCore,
  ...organizationCore,
  ...coworkCore,
  ...remotePart,
  ...closingCore,
  ...registeredBotCore,
  ...workspaceCore,
  listBots: async () => await PlaceService.Bots(),
  // What the PC's daemon says of itself, or why it says nothing.
  daemonStatus: async () => await PlaceService.Daemon(),
  // Starts the person's own daemon, or answers that an earlier system
  // service's state waits for the person's answer first.
  startService: async () => await DaemonService.Start(),
  // Asks, with an administrator's password, to move that state to the
  // person's daemon, and starts it.
  moveSystemState: async () => await DaemonService.MoveSystemState(),
  // Starts the person's daemon without that state, which stays.
  startLeavingSystemState: async () =>
    await DaemonService.StartLeavingSystemState(),
  admit: async () => await DaemonService.Admit(),
  // What holds turning bot's isolation off, with nothing done.
  previewIsolationOff: async (bot: string) =>
    await IsolationSwitchService.Preview(bot),
  // Turns it off behind the system's password window; stop is the
  // owner's word that a task in hand may be stopped.
  turnIsolationOff: async (bot: string, stop: boolean) =>
    await IsolationSwitchService.Off([bot], stop),
  turnIsolationOn: async (bot: string) =>
    await IsolationSwitchService.On([bot]),
  // Turns the isolation of several bots off behind one password.
  turnIsolationOffAll: async (bots: string[], stop: boolean) =>
    await IsolationSwitchService.Off(bots, stop),
  // Whether an earlier release's developer mode is still set on this PC.
  earlierMode: async () => await IsolationSwitchService.EarlierMode(),
  // Ends that mode with every bot left isolated, which asks nothing.
  endEarlierMode: async (off: string[]) => await IsolationSwitchService.On(off),
  // Removes the own sign-in of a bot whose switch off was given up.
  dropOwnLogin: async (bot: string) =>
    await IsolationSwitchService.DropOwnLogin(bot),
  // Sets the limit of all bots' memory together, in bytes; 0 is the
  // PC's own number again.
  setBotsMemory: async (limit: number) =>
    await PlaceService.SetBotsMemory(limit),
  // Calls open with the Bot a clicked notification names, and answers
  // what ends that.
  onOpenBot: (open: (name: string) => void) =>
    Events.On(OPEN_BOT, (event) => open(event.data as string)),
  // Calls told with the organization a personal bot just opened a
  // registered bot of, and answers what ends that.
  onAccessNotice: (told: (organization: string) => void) =>
    Events.On(ACCESS_NOTICE, (event) => {
      const notice = event.data as { organization?: string } | undefined;
      if (notice?.organization) told(notice.organization);
    }),
  // The registered bots whose organization has not been told who opened
  // them: the sends keep failing, or the queue of waiting entries is
  // full. Empty while every organization is told.
  accessTrouble: async (): Promise<AccessTrouble[]> => {
    const trouble: AccessTrouble[] = [];
    for (const registration of (await RegisteredBotService.List()) ?? []) {
      if (registration.state !== "active" || !registration.bot) continue;
      const queue = await RegisteredBotService.AccessStatus(registration.bot);
      if (queue.failures > 0 || queue.full) {
        trouble.push({
          organization: registration.organization,
          name: registration.name,
          failures: queue.failures,
          full: queue.full,
          error: queue.error,
        });
      }
    }
    return trouble;
  },
  // Calls ended with the organization and name of a registered bot whose
  // registration ended, whose bot stays on this PC, and answers what
  // ends that.
  onRegistrationEnded: (
    ended: (registration: { organization: string; name: string }) => void,
  ) =>
    Events.On(REGISTRATION_ENDED, (event) => {
      const notice = event.data as
        { organization?: string; name?: string } | undefined;
      if (notice?.organization)
        ended({ organization: notice.organization, name: notice.name ?? "" });
    }),
  // Calls open with the chat a clicked notification names, and answers
  // what ends that.
  onOpenChat: (open: (chat: OpenedChat) => void) =>
    Events.On(OPEN_CHAT, (event) => {
      const chat = openedChat(event.data);
      if (chat) open(chat);
    }),
  // Calls opened when a garam:// address is opened while the page is
  // up, and answers what ends that.
  onLinkOpened: (opened: () => void) => Events.On(LINK_OPENED, () => opened()),
  // Calls walk with -1 for Back and 1 for Forward where a side button
  // of the mouse asked and the web view tells the page no press of it,
  // and answers what ends that.
  onWalk: (walk: (by: -1 | 1) => void) =>
    Events.On(WALK, (event) => walk(event.data === 1 ? 1 : -1)),
  // What an address named and the page has not taken, or null. Any web
  // page can have made it: the page only matches it against what it
  // read, and sends no value of it anywhere.
  takeLink: async () => await LinkService.Take(),
  copy: (text: string) => Clipboard.SetText(text),
  stop: async (name: string, mode: place.StopMode) =>
    await PlaceService.Stop(name, mode),
  // Answers that the Bot runs and was not connected to its organization
  // again, where so.
  start: async (name: string) => await PlaceService.Start(name),
  restart: async (name: string) => {
    await PlaceService.Restart(name);
  },
  // Deletes the Bot once its task in hand has ended; start undoes it
  // until then.
  // Its folders go to the trash first, or for good where removal says so.
  deleteBot: async (name: string, removal: place.FolderRemoval) =>
    await PlaceService.DeleteAfterTask(name, removal),
  // What stands against deleting the Bot, asked before anything of it is
  // deleted; it stops and changes nothing.
  checkDelete: async (name: string, permanent: boolean) =>
    await PlaceService.CheckDelete(name, permanent),
  // Opens the folders the Bot keeps its data in, in the system's file
  // manager.
  openBotFolders: async (name: string) =>
    await PlaceService.OpenBotFolders(name),
  // What the PC keeps of bots deleted before.
  leftFolders: async () => await PlaceService.LeftFolders(),
  // What one of those holds, which takes as long as it is large.
  leftFolderSize: async (uid: string) => await PlaceService.LeftFolderSize(uid),
  removeLeftFolders: async (uid: string, permanent: boolean) =>
    await PlaceService.RemoveLeftFolders(uid, permanent),
  // The memory index of the Bot: one line for each memory.
  memory: async (name: string) => await MemoryService.Memory(name),
  // Drops one line of the memory, where it still holds what was read.
  forgetMemory: async (
    name: string,
    file: string,
    number: number,
    was: string,
  ) => await MemoryService.ForgetMemoryLine(name, file, number, was),
  // The targets of the Bot that show a screen.
  screenTargets: async (name: string) =>
    (await ScreenService.ScreenTargets(name)) ?? [],
  // Holds the target for the owner; the Bot is told it is taken over.
  takeOver: async (name: string, target: string) => {
    await ScreenService.TakeOver(name, target);
  },
  // Gives the held target back to the Bot.
  handBack: async (name: string, target: string) => {
    await ScreenService.HandBack(name, target);
  },
  // One click, text or scroll at a held target.
  screenInput: async (name: string, target: string, input: ScreenInput) => {
    await ScreenService.Input(name, target, input);
  },
  // What is being done at any bot's screen on this PC, for the mark the
  // whole app carries.
  screenActivity: async () => (await ScreenService.Activity()) ?? [],
  // The instant stop: takes over every target a bot operates.
  stopScreens: async () => {
    await ScreenService.StopAll();
  },
  // Empties the target's browser profile, which the Bot signs in with.
  clearProfile: async (name: string, target: string) => {
    await ScreenService.ClearProfile(name, target);
  },
  // Watches the target: frame gets each frame as a PNG data URL, ended
  // the end of the stream. Answers what stops the watch.
  watchScreen: async (
    name: string,
    target: string,
    frame: (png: string) => void,
    ended: (detail: string) => void,
  ) => {
    const watch = `${name}/${target}/${Date.now()}-${Math.random()}`;
    const offFrame = Events.On(SCREEN_FRAME, (event) => {
      const data = event.data as { watch: string; png: string };
      if (data.watch === watch) frame(`data:image/png;base64,${data.png}`);
    });
    const offEnded = Events.On(SCREEN_ENDED, (event) => {
      const data = event.data as { watch: string; detail?: string };
      if (data.watch === watch) ended(data.detail ?? "");
    });
    const stop = () => {
      offFrame();
      offEnded();
      void ScreenService.Unwatch(watch);
    };
    try {
      await ScreenService.Watch(name, target, watch);
    } catch (error) {
      stop();
      throw error;
    }
    return stop;
  },
  // Whether a change of the Bot waits for its current task.
  changePending: async (name: string) => await PlaceService.ChangePending(name),
  // Drops the change that waits; the task goes on and the bot stays as
  // it was.
  cancelChange: async (name: string) => {
    await PlaceService.CancelChange(name);
  },
  readBot: async (name: string) => await PlaceService.Settings(name),
  // Changes the Bot to the form. A running Bot restarts, which cancels
  // the task in hand.
  updateBot: async (name: string, form: place.Settings) =>
    await PlaceService.UpdateBot(name, form),
  // Every engine garam supports, each with whether this PC can run it.
  engines: async () => (await EngineService.Engines()) ?? [],
  // The engines garam fetches from their makers, and how far each is;
  // none on a PC whose person installs them (ADR-0502).
  engineFetches: async () => (await EngineFetchService.List()) ?? [],
  // Fetches an engine. Only a press of the person asks for it.
  fetchEngine: async (id: string) => {
    await EngineFetchService.Fetch(id);
  },
  stopFetchingEngine: async (id: string) => {
    await EngineFetchService.Stop(id);
  },
  // Has the bot run on the engine after its task in hand, keeping its
  // instructions and memory, and records it with the hub too.
  setEngine: async (bot: string, engineId: string) => {
    await ParticipantService.SetEngine(bot, engineId);
  },
  // Has the bot run on model, one of its engine's, after its task in
  // hand; empty is the engine's own. Its instructions and memory stay.
  setModel: async (bot: string, model: string) => {
    await ParticipantService.SetModel(bot, model);
  },
  login: async () => await LoginService.Login(),
  startLogin: async () => await LoginService.Start(),
  // Hands the daemon the code the person pasted. The page keeps it
  // nowhere after this call.
  answerLogin: async (id: string, code: string) =>
    await LoginService.Answer(id, code),
  cancelLogin: async () => await LoginService.Cancel(),
  // Signs Claude Code in inside a bot's own workspace (a container or a
  // cluster sandbox), over the harness's one session.
  cancelBotLogin: async (bot: string) => await LoginService.CancelBot(bot),
  startBotLogin: async (bot: string) => await LoginService.StartBot(bot),
  // Signs in the login that is bot's alone, which it runs on without
  // isolation; the code goes through answerAccountLogin.
  startOwnLogin: async (bot: string) => await LoginService.StartOwn(bot),
  // The sign-ins of an engine's accounts: a further account ("new") or
  // an account signed in again (its id), over the harness's one session.
  accountLogin: async (harness: string) =>
    await LoginService.AccountLogin(harness),
  // The method is CONSOLE, CODE, or none for the engine's usual sign-in.
  startAccountLogin: async (harness: string, account: string, method = "") =>
    await LoginService.StartAccountLogin(harness, account, method),
  answerAccountLogin: async (harness: string, id: string, code: string) =>
    await LoginService.AnswerAccountLogin(harness, id, code),
  cancelAccountLogin: async (harness: string) =>
    await LoginService.CancelAccountLogin(harness),
  // The accounts an engine of the place runs on, in the place's order.
  listAccounts: async (harness: string) =>
    await EngineAccountService.List(harness),
  orderAccounts: async (harness: string, order: string[]) =>
    await EngineAccountService.Order(harness, order),
  renameAccount: async (harness: string, id: string, label: string) =>
    await EngineAccountService.Rename(harness, id, label),
  removeAccount: async (harness: string, id: string) =>
    await EngineAccountService.Remove(harness, id),
  // Where bots go on with another account: which one is in use, and
  // whether a reached limit moves on by itself.
  accountSwitching: {
    use: async (harness: string, account: string) =>
      await EngineAccountService.Use(harness, account),
    auto: async () => (await EngineAccountService.Auto()) ?? undefined,
    setAuto: async (harness: string, on: boolean) =>
      await EngineAccountService.SetAuto(harness, on),
    settle: async (on: boolean) => await EngineAccountService.SettleAuto(on),
    // Has a bot kept to accounts of its own run on the one in use, after
    // its task in hand.
    follow: async (bot: string) => await EngineAccountService.Follow(bot),
  },
  // The clouds Claude Code's settings on this PC name, with no credential,
  // and the bots on Claude Code put on one of them or on the logins again.
  clouds: {
    list: async () => (await CloudService.List()) ?? [],
    use: async () => (await CloudService.Use()) ?? [],
    leave: async () => (await CloudService.Leave()) ?? [],
    signIn: async () => (await CloudService.SignIn()) ?? [],
  },
  // The folders that records of a harness's earlier runs stayed in;
  // none where the place says none.
  leftRecords: async (harness: string) =>
    await EngineAccountService.LeftRecords(harness),
  // Opens those folders in the system's file manager.
  openLeftRecords: async (harness: string) =>
    await EngineAccountService.OpenLeftRecords(harness),
  // Opens a link in the system's browser, never in the app's window.
  openLink: (url: string): void | Promise<unknown> => Browser.OpenURL(url),
  // What this computer runs.
  linux,
  platform: async () => await PlatformService.Platform(),
  onPlatformChanged: (changed: () => void) =>
    Events.On(PLATFORM_CHANGED, () => changed()),
};

export type Calls = typeof calls;
export const core = countWrites(calls, NOT_WRITES);

export type Core = Omit<
  typeof calls,
  "accountSwitching" | "clouds" | "linux" | "platform" | "onPlatformChanged"
> & {
  // Absent where this computer keeps no separate space for bots.
  linux?: LinuxPort;
  // Absent where the app moves no bot between accounts.
  accountSwitching?: AccountSwitching;
  clouds?: Clouds;
};
