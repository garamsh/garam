import {
  AccountService,
  AutomationListService,
  AutomationService,
  BotPermissionService,
  ChangeService,
  ConnectorService,
  WorkerConnectionService,
  DocumentService,
  GivenWorkService,
  MaterialService,
  MessageService,
  OrgKeyService,
  SlackLinkService,
  ParticipantService,
  SecretService,
  WorkerService,
  SettingsService,
  StopSwitchService,
  UpdateService,
  WakingService,
} from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import { Events } from "@wailsio/runtime";
import { orgChatsOf } from "./orgChats";
import type * as account from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/account";
import type * as app from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import type * as ask from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/ask";
import type * as automation from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/automation";
import type * as connectors from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/connectors";
import type * as document from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/document";
import type * as givenwork from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/givenwork";
import type * as material from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/material";
import type * as message from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/message";
import type * as participant from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/participant";
import type * as permission from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/permission";
import type * as secret from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/secret";

// app.DaemonChanged, as Go spells it.
const DAEMON_CHANGED = "daemon-changed";
// app.WorkersChanged: the workers are to be read again.
const WORKERS_CHANGED = "workers-changed";
// app.DataCopying, as Go spells it.
const DATA_COPYING = "data-copying";

// The types of what the hub takes and answers are generated from the
// core's Go types (make -C garam-desktop gen); these are the page's
// names for them.
export {
  type ConnectorAnswer,
  ConnectorState,
  PackageReason,
  type PreparedUpdate,
  type SecretAnswer,
  SecretState,
  type Update,
} from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
export { Every } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/automation";
export { RequestBarrier } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
export { SignInState } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/connectors";
export {
  Choice as AskChoice,
  EventKind,
  Standing,
  TaskState,
} from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/message";
export { Kind } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/participant";
export { Status as AvailabilityStatus } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/account";
export type Participant = participant.Participant;
export type NewBot = participant.NewBot;
export type Entry = message.Entry;
export type {
  WorkerView as HubWorker,
  WorkerDetail as HubWorkerDetail,
} from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
export type Event = message.Event;
export type HubWork = message.Work;
export type HubStep = message.Step;
export type FileInfo = message.FileInfo;
// A file to attach to a chat message; data is the file's bytes as base64,
// which is how the bindings carry bytes.
export type Upload = message.Upload;
export type ChatPage = app.ChatPage;
// One message as the hub keeps it.
export type Sent = message.Message;
export type Conversation = message.Conversation;
export type ChatChange = message.ChatChange;
export type Mail = message.Mail;
// What a bot asks the owner to grant it.
export type GrantRequest = message.Request;
// A choice a bot asks the owner.
export type OwnerAsk = message.Ask;
// A card a bot asks the owner with, of this PC or of a cluster.
export type HubCard = ask.Card;
export type OrgCard = account.OrgCard;
export type Settings = permission.Settings;
// Who may reach one bot, and the PC-wide limits over them.
export type { Sender } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
export type Schedule = automation.Schedule;
export type AutomationDraft = automation.Draft;
export type Automation = automation.Resource;
export type AutomationRow = app.AutomationRow;
export type AutomationTool = app.AutomationTool;
export type BotWait = message.Wait;
export type GivenWork = givenwork.Setting;
export type Chosen = givenwork.Chosen;
export { Kind as ChosenKind } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/givenwork";
export type AutomationSpec = automation.Spec;
export type AutomationAllow = automation.Allow;
// The organization one mail belongs to, as the bots that handled it
// recorded it.
export type OrganizationTag = material.Tag;
export type Connector = connectors.Connector;
export type NewConnector = connectors.NewConnector;
export type SignIn = connectors.SignIn;
export type SignInProgress = connectors.SignInProgress;
export type Tool = connectors.Tool;
export {
  Kind as SecretKind,
  Provider as SecretProvider,
} from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/secret";
export type Secret = secret.Secret;
export type NewSecret = secret.NewSecret;
export type SecretChange = secret.Change;
// A name the bots' secrets or services go to, with its addresses inside
// a network, whose lists are empty where it has none.
export type SiteAddress = Omit<
  app.SiteAddress,
  "confirmed" | "found" | "barred"
> & { confirmed: string[]; found: string[]; barred: string[] };
export type ModelUsage = secret.ModelUsage;
export type SecretUse = secret.Use;
// A bot an organization placed on a cluster that the person may chat
// with, and where it runs (ADR-0303). Its grn is what a chat names.
export type ChatBot = account.ChatBot;
// Whether such a bot can take a message, as garam judges it (ADR-0197).
export type Availability = account.Availability;
export type Group = participant.Group;
export type NewGroup = participant.NewGroup;

// The owner's participant id, as the core fixes it.
export const OWNER = "owner";

const siteAddress = (one: app.SiteAddress): SiteAddress => ({
  ...one,
  confirmed: one.confirmed ?? [],
  found: one.found ?? [],
  barred: one.barred ?? [],
});

// What the page asks of the hub, through the bindings generated from
// the core's bound services. A list the core answers as null is empty.

export const hubCore = {
  participants: async () => (await ParticipantService.Participants()) ?? [],
  createBot: async (bot: NewBot) => await ParticipantService.CreateBot(bot),
  // Changes how a bot is drawn: look is the page's own text.
  setLook: async (bot: string, look: string) => {
    await ParticipantService.SetLook(bot, look);
  },
  conversation: async (bot: string) =>
    (await MessageService.Conversation(bot)) ?? [],
  // What happened in the conversation besides messages: the tools the bot
  // used and the answers other bots sent it, in order.
  conversationEvents: async (bot: string) =>
    (await MessageService.ConversationEvents(bot)) ?? [],
  // The chat between two participants, which the owner only reads.
  conversationBetween: async (a: string, b: string) =>
    (await MessageService.ConversationBetween(a, b)) ?? [],
  // What every bot of this PC works on: the works that wait, run or
  // ended within the last hour.
  works: async () => (await MessageService.Works()) ?? [],
  // Every work of the owner's chat with the bot.
  chatWorks: async (bot: string) => (await MessageService.ChatWorks(bot)) ?? [],
  // The steps of the work of a message, for an open conversation alone.
  workSteps: async (id: string) => (await MessageService.WorkSteps(id)) ?? [],
  // Stops the work of a message, and no other of its bot's.
  stopWork: async (id: string) => {
    await MessageService.StopWork(id);
  },
  // The messages whose tasks wait in the hub for the bot, oldest first.
  waiting: async (bot: string) => (await MessageService.Waiting(bot)) ?? [],
  // Every chat the participant takes part in, the latest first.
  conversations: async (participant: string) =>
    (await MessageService.Conversations(participant)) ?? [],
  // Names or archives the owner's chat with a bot.
  setChat: async (bot: string, change: ChatChange) => {
    await MessageService.SetChat(bot, change);
  },
  // Deletes the owner's chat with a bot: the words, their files and the
  // engine's records, but for what the answer says is kept.
  deleteChat: async (bot: string) => await MessageService.DeleteChat(bot),
  // What deletions finished with nobody waiting left of the bot's chats,
  // answered once.
  takeKept: async (bot: string) => await MessageService.TakeKept(bot),
  // The owner's chats in every organization of orgs, or of org alone
  // as "Try again" on it asks, and how reading each went (ADR-0398).
  orgChats: async (orgs: string[]) =>
    orgChatsOf(await MessageService.OrgChats(orgs)),
  chatsOfOrg: async (org: string) =>
    orgChatsOf(await MessageService.ChatsOfOrg(org)),
  // Marks read a chat with a cluster's bot up to a message of it.
  readOrgChat: async (bot: string, upTo: string) => {
    await MessageService.ReadOrgChat(bot, upTo);
  },
  // Whether the bot of this PC is asked for what the owner might say
  // next, and the choice of it (ADR-0424).
  suggestions: async (bot: string) => await MessageService.Suggestions(bot),
  setSuggestions: async (bot: string, on: boolean) => {
    await MessageService.SetSuggestions(bot, on);
  },
  // Marks read what the bot chatted to the owner.
  markChatRead: async (bot: string) => {
    await MessageService.MarkChatRead(bot);
  },
  // bot is a bot of this PC, or the grn of a bot placed on a cluster of
  // an organization, which the platform keeps the chat with.
  // repliedTo is the message of the chat it quotes, empty for none.
  send: async (bot: string, body: string, repliedTo = "") => {
    await MessageService.SendMessage(bot, body, repliedTo);
  },
  // Sends the owner's message id to bot once more, as a reply to it
  // that keeps what the message was sent as.
  sendAgain: async (bot: string, id: string) => {
    await MessageService.SendAgain(bot, id);
  },
  // Has bot, named as send names it, look at its tasks now, by the
  // screen's fixed instruction, which is none of the owner's own words.
  checkTasks: async (bot: string, instruction: string) => {
    await MessageService.CheckTasks(bot, instruction);
  },
  // The bots org placed on its clusters that the person may chat with,
  // each with where it runs. This PC's bots are participants instead.
  chatBots: async (org: string) => (await MessageService.ChatBots(org)) ?? [],
  // Whether a bot placed on a cluster can take a message, garam's
  // judgement read at once. The route names the bot by its declaration
  // and the organization of the place it runs on.
  chatBotAvailability: async (bot: ChatBot) =>
    await AccountService.Availability(
      {
        id: lastSegment(bot.grn),
        name: bot.name,
        namespace: bot.namespace,
        place: {
          grn: bot.instance,
          name: bot.instanceName,
          org: bot.org,
          installation: "",
          instance: lastSegment(bot.instance),
        },
      },
      null,
    ),
  // Whether this app begins further chats of a bot.
  newChats: async () => await MessageService.NewChats(),
  // Begins another chat with the bot by its first message, and answers
  // the new chat's ID.
  beginChat: async (bot: string, body: string, files: Upload[]) =>
    (await MessageService.BeginChat(bot, body, files)).chat ?? "",
  // sendWithFiles into a further chat of the bot's.
  sendInChat: async (
    bot: string,
    chat: string,
    body: string,
    files: Upload[],
    repliedTo = "",
  ) => {
    await MessageService.SendInChat(bot, chat, body, repliedTo, files);
  },
  // Sends the chat with files attached; the core keeps each file's bytes
  // and lists its name, type and size on the entry.
  sendWithFiles: async (
    bot: string,
    body: string,
    files: Upload[],
    repliedTo = "",
  ) => {
    await MessageService.SendMessageWithFiles(bot, body, repliedTo, files);
  },
  // A page of a cluster bot's chat older than the latest, by the token
  // the page after it gave; with none, the latest, for that token.
  earlierChat: async (bot: string, token: string) =>
    await MessageService.EarlierChat(bot, token),
  // The file at index of a message, in the order it was attached.
  messageFile: async (message: string, index: number) =>
    await MessageService.MessageFile(message, index),
  // repliedTo is the mail this one answers, empty for none.
  sendMail: async (recipient: string, body: string, repliedTo: string) => {
    await MessageService.SendMail(recipient, body, repliedTo);
  },
  // The mail the participant sent or received, oldest first: its
  // threads with each participant on the other end. What it sent reads
  // as read.
  exchanged: async (participant: string) =>
    (await MessageService.Exchanged(participant)) ?? [],
  // Marks one of the owner's mails read.
  markRead: async (mail: string) => {
    await MessageService.MarkRead(mail);
  },
  heldMessages: async () => (await MessageService.HeldMessages()) ?? [],
  // forGood also grants the sender what the message needed.
  approveMessage: async (id: string, forGood: boolean) => {
    await MessageService.ApproveMessage(id, forGood);
  },
  refuseMessage: async (id: string) => {
    await MessageService.RefuseMessage(id);
  },
  // What bots give or ask others in tasks that waits for the owner.
  heldTasks: async () => (await MessageService.HeldTasks()) ?? [],
  // Both are the binding's own promise, so that one unanswered can be
  // cancelled.
  approveTask: (id: string, forGood: boolean): Promise<void> =>
    MessageService.ApproveTask(id, forGood),
  refuseTask: (id: string): Promise<void> => MessageService.RefuseTask(id),
  // The comments of bots that wait for the owner, decided as tasks are.
  heldComments: async () => (await MessageService.HeldComments()) ?? [],
  approveComment: (id: string, forGood: boolean): Promise<void> =>
    MessageService.ApproveComment(id, forGood),
  refuseComment: (id: string): Promise<void> =>
    MessageService.RefuseComment(id),
  grantRequests: async () => (await MessageService.GrantRequests()) ?? [],
  approveGrantRequest: async (id: string) => {
    await MessageService.ApproveGrantRequest(id);
  },
  refuseGrantRequest: async (id: string) => {
    await MessageService.RefuseGrantRequest(id);
  },
  // The cards of the chat with a bot, those of this PC that wait, and
  // those of cluster bots that wait.
  cards: async (bot: string) => (await MessageService.Cards(bot)) ?? [],
  openCards: async () => (await MessageService.OpenCards()) ?? [],
  orgCards: async () => (await MessageService.OrgCards()) ?? [],
  // said is the line of the owner's chat that names what was pressed.
  answerCard: async (
    id: string,
    revision: string,
    action: string,
    pick: string,
    picks: string[],
    words: string,
    said: string,
  ) => {
    await MessageService.AnswerCard(
      id,
      revision,
      action,
      pick,
      picks,
      words,
      said,
    );
  },
  skillCardText: async (id: string, pick: string) =>
    await MessageService.SkillCardText(id, pick),
  // The platform words a cluster bot's line itself.
  answerOrgCard: async (
    bot: string,
    id: string,
    revision: string,
    action: string,
    pick: string,
    picks: string[],
    words: string,
  ) => {
    await MessageService.AnswerOrgCard(
      bot,
      id,
      revision,
      action,
      pick,
      picks,
      words,
    );
  },
  ownerAsks: async () => (await MessageService.OwnerAsks()) ?? [],
  // Takes one of the ask's choices; a retry gives the bot its task
  // again.
  answerOwnerAsk: async (id: string, choice: message.Choice) => {
    await MessageService.AnswerOwnerAsk(id, choice);
  },
  botPermissions: async (bot: string) => {
    const read = await BotPermissionService.Permissions(bot);
    return {
      ...read,
      senders: read.senders ?? [],
      others: read.others ?? [],
    };
  },
  // What the organizations the bot is shown to decide of its tools,
  // sites and secrets, over the PC's own rules (bot ADR 0080).
  organizationDecisions: async (bot: string, hosts: string[]) => {
    const read = await BotPermissionService.Organizations(bot, hosts);
    return {
      labels: read.labels ?? {},
      organizations: (read.organizations ?? []).map((one) => ({
        ...one,
        decisions: one.decisions ?? [],
      })),
    };
  },
  allowSender: async (bot: string, sender: string) => {
    await BotPermissionService.Allow(bot, sender);
  },
  takeBackSender: async (bot: string, sender: string) => {
    await BotPermissionService.TakeBack(bot, sender);
  },
  // Whether the owner's other bots wake the bot, or why none can.
  botWaking: async (bot: string) => await WakingService.Waking(bot),
  setBotWaking: async (bot: string, on: boolean) => {
    await WakingService.SetWaking(bot, on);
  },
  // Whose work starts the registered bot by itself, off until its owner
  // turns it on (ADR-0481 decision 11).
  givenWork: async (bot: string) => await GivenWorkService.Setting(bot),
  setGivenWork: async (bot: string, to: GivenWork) => {
    await GivenWorkService.Set(bot, to);
  },
  settings: async () => await SettingsService.Settings(),
  setSettings: async (settings: Settings) => {
    await SettingsService.SetSettings(settings);
  },
  // The owner's switch over what starts by itself (ADR-0450).
  stopSwitch: async () => await StopSwitchService.StopSwitch(),
  setStopSwitch: async (on: boolean) => {
    await StopSwitchService.SetStopSwitch(on);
  },
  // Every automation, in the order they were created.
  automations: async () => (await AutomationService.Automations()) ?? [],
  // The folder each automation is a markdown file in (ADR-0320).
  automationFolder: async () => await AutomationService.AutomationFolder(),
  createAutomation: async (draft: AutomationDraft) =>
    await AutomationService.CreateAutomation(draft),
  changeAutomation: async (id: string, draft: AutomationDraft) =>
    await AutomationService.ChangeAutomation(id, draft),
  removeAutomation: async (id: string) => {
    await AutomationService.RemoveAutomation(id);
  },
  // The webhook of an automation a request from outside starts
  // (ADR-0428): its address, made where it has none, with the secret of
  // a new one alone; a new secret; and why none can start an automation
  // of a bot, empty where one can.
  hookAutomation: async (id: string) =>
    await AutomationService.HookAutomation(id),
  replaceAutomationSecret: async (id: string) =>
    await AutomationService.ReplaceAutomationSecret(id),
  automationUnusable: async (bot: string) =>
    await AutomationService.AutomationUnusable(bot),
  // The one list of what starts the bots by themselves, and what the
  // form of an automation picks from (ADR-0474).
  automationRows: async () =>
    (await AutomationListService.AutomationRows()) ?? [],
  cancelBotWait: async (bot: string, id: string) => {
    await AutomationListService.CancelBotWait(bot, id);
  },
  automationTools: async (bot: string) =>
    (await AutomationListService.AutomationTools(bot)) ?? [],
  gitHubRepositories: async (bot: string) =>
    (await AutomationListService.GitHubRepositories(bot)) ?? [],
  gitHubPullRequests: async (bot: string, repository: string) =>
    (await AutomationListService.GitHubPullRequests(bot, repository)) ?? [],
  // The images of a canvas, kept by the hub under the ID of the canvas
  // node a canvas document became (ADR-0238, ADR-0300), and one put in
  // it.
  canvasImages: async (id: string) =>
    (await DocumentService.CanvasImages(id)) ?? [],
  putCanvasImage: async (id: string, image: document.Image) => {
    await DocumentService.PutCanvasImage(id, image);
  },
  // The organization of each mail a bot handled.
  mailOrganizations: async () =>
    (await MaterialService.MailOrganizations()) ?? [],
  connectors: async () => (await ConnectorService.Connectors()) ?? [],
  addConnector: async (connector: NewConnector) =>
    await ConnectorService.Add(connector),
  // The tools of a connector's server, which say whether it answers.
  connectorTools: async (id: string) => await ConnectorService.Tools(id),
  removeConnector: async (id: string) => await ConnectorService.Remove(id),
  giveConnector: async (id: string, bot: string) => {
    await ConnectorService.Give(id, bot);
  },
  takeBackConnector: async (id: string, bot: string) => {
    await ConnectorService.TakeBack(id, bot);
  },
  // Whether a bot's workers are given a connector the bot has too.
  setConnectorForWorkers: async (id: string, bot: string, on: boolean) => {
    await ConnectorService.SetForWorkers(id, bot, on);
  },
  // The connections of its organization a bot's workers can be given,
  // none for anyone but the bot's owner.
  workerConnections: async (bot: string) =>
    (await WorkerConnectionService.Allowed(bot)) ?? [],
  connectionsKeptFromWorkers: async (bot: string) =>
    (await ConnectorService.ConnectionsKeptFromWorkers(bot)) ?? [],
  setConnectionForWorkers: async (
    connection: string,
    bot: string,
    on: boolean,
  ) => {
    await ConnectorService.SetConnectionForWorkers(connection, bot, on);
  },
  // Starts signing in to a service, such as "github", for its connector.
  startConnectorSignIn: async (provider: string) =>
    await ConnectorService.StartSignIn(provider),
  connectorSignInProgress: async (id: string) =>
    await ConnectorService.SignInProgress(id),
  cancelConnectorSignIn: async (id: string) => {
    await ConnectorService.CancelSignIn(id);
  },
  // The secrets, without their values.
  secrets: async () => (await SecretService.Secrets()) ?? [],
  // Whether this app lets bots start workers, and those of a chat, the
  // oldest first.
  workersOn: async () => await WorkerService.WorkersOn(),
  workers: async (bot: string, chat: string) =>
    (await WorkerService.Workers(bot, chat)) ?? [],
  // The bot's workers whose files are still kept, of every chat.
  keptWorkers: async (bot: string) =>
    (await WorkerService.KeptWorkers(bot)) ?? [],
  worker: async (id: string) => await WorkerService.Worker(id),
  // Ends the turns of a worker, or of every worker of a chat. Their
  // files stay, and the lead is not stopped.
  stopWorker: async (id: string) => {
    await WorkerService.StopWorker(id);
  },
  stopWorkers: async (bot: string, chat: string) => {
    await WorkerService.StopWorkers(bot, chat);
  },
  // Sends the owner's words about a worker to its lead's chat.
  sendAboutWorker: async (id: string, body: string, repliedTo = "") => {
    await WorkerService.SendAboutWorker(id, body, repliedTo);
  },
  // Removes the files kept of a worker.
  // What a dismissed worker's folder holds that is nowhere else.
  workerLeft: async (id: string) => await WorkerService.WorkerLeft(id),
  openWorkerFolder: async (id: string) => {
    await WorkerService.OpenWorkerFolder(id);
  },
  // checked is that of what the person saw; anything changed since is
  // not deleted.
  deleteWorkerFiles: async (id: string, checked: string) => {
    await WorkerService.DeleteWorkerFiles(id, checked);
  },
  // The steps of a worker's turns, in their order.
  workerSteps: async (id: string) =>
    (await WorkerService.WorkerSteps(id)) ?? [],
  onWorkersChanged: (changed: () => void) =>
    Events.On(WORKERS_CHANGED, () => changed()),
  // The names the bots' secrets and services go to that have an address
  // inside a network (ADR-0449), and those of sites whose address waits
  // for the owner, looked up now.
  siteAddresses: async () =>
    ((await SecretService.SiteAddresses()) ?? []).map(siteAddress),
  checkSites: async (sites: string[]) =>
    ((await SecretService.CheckSites(sites)) ?? []).map(siteAddress),
  // Has the name go to the addresses the owner read, and no other inside
  // a network.
  confirmSite: async (host: string, addresses: string[]) => {
    await SecretService.ConfirmSite(host, addresses);
  },
  // Keeps that the owner read what was taken as confirmed.
  siteTold: async (host: string) => {
    await SecretService.SiteTold(host);
  },
  addSecret: async (secret: NewSecret) => await SecretService.Add(secret),
  changeSecret: async (id: string, change: SecretChange) =>
    await SecretService.Change(id, change),
  removeSecret: async (id: string) => await SecretService.Remove(id),
  // Gives a bot a secret. The bot uses it through the hub and this PC's
  // egress gateway alone: no route hands it the value (ADR-0324).
  giveSecret: async (id: string, bot: string) => {
    await SecretService.Give(id, bot);
  },
  takeBackSecret: async (id: string, bot: string) => {
    await SecretService.TakeBack(id, bot);
  },
  // Whether the bot's workers may be given a secret it has.
  setSecretForWorkers: async (id: string, bot: string, on: boolean) => {
    await SecretService.SetForWorkers(id, bot, on);
  },
  // Each organization's API keys by name, read-only: an organization
  // registers its keys on its own cluster, and garam knows only their
  // names (ADR-0324).
  orgKeys: async () => (await OrgKeyService.List()) ?? [],
  // The person's own Slack account in org's workspace, and the end of
  // its link. A link begins in the browser alone (ADR-0485).
  slackLink: async (org: string) => await SlackLinkService.Read(org),
  endSlackLink: async (org: string) => await SlackLinkService.End(org),
  // The groups, ordered by id.
  groups: async () => (await ParticipantService.Groups()) ?? [],
  createGroup: async (group: NewGroup) =>
    await ParticipantService.CreateGroup(group),
  // Asks garam.sh whether a release newer than this app exists.
  runningVersion: async () => await UpdateService.Running(),
  checkUpdate: async () => await UpdateService.CheckUpdate(),
  // Downloads and checks that release, for as long as it takes.
  prepareUpdate: async () => await UpdateService.PrepareUpdate(),
  // Installs the package of a release that asks for the password.
  installUpdate: async (version: string) =>
    await UpdateService.InstallUpdate(version),
  // Answers the version that did not start here and that the one before
  // runs in place of, or "".
  wentBackFrom: async () => await UpdateService.WentBackFrom(),
  // Has the next start of the app run that one once more.
  tryUpdateAgain: async (version: string) =>
    await UpdateService.TryAgain(version),
  // The same two of the daemon, which tries it at once.
  daemonWentBackFrom: async () => await UpdateService.DaemonWentBackFrom(),
  tryDaemonAgain: async (version: string) =>
    await UpdateService.TryDaemonAgain(version),
  // Calls changed once the daemon was started anew.
  onDaemonChanged: (changed: () => void) =>
    Events.On(DAEMON_CHANGED, () => changed()),
  // Calls copying with whether a change of version still waits on the
  // copy of the data.
  onDataCopying: (copying: (on: boolean) => void) =>
    Events.On(DATA_COPYING, (event) => copying(event.data === true)),
  // The change of the app to a version that was brought, in the order
  // they are called: the first turns it on and finishes the bots' calls,
  // and the last starts it on what the page shows. `stayOnVersion` ends
  // the change after the first.
  prepareChange: async (version: string) =>
    await ChangeService.Prepare(version),
  stayOnVersion: async () => await ChangeService.Stay(),
  changeVersion: async (version: string, page: string) =>
    await ChangeService.Change(version, page),
  // What the page before gave this one, once.
  takeHanded: async () => await ChangeService.TakeHanded(),
};

export type HubCore = typeof hubCore;
export type BotPermissions = Awaited<ReturnType<HubCore["botPermissions"]>>;
export type OrgKeys = Awaited<ReturnType<HubCore["orgKeys"]>>[number];
export type OrganizationDecisions = Awaited<
  ReturnType<HubCore["organizationDecisions"]>
>;

// The last segment of a GRN: a bot's declaration, an instance's id.
function lastSegment(grn: string): string {
  return grn.slice(grn.lastIndexOf("/") + 1);
}
