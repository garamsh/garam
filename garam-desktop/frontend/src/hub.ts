import {
  AutomationService,
  ConnectorService,
  DocumentService,
  MessageService,
  ParticipantService,
  SettingsService,
} from "../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import type * as automation from "../bindings/github.com/garamsh/garam/garam-desktop/internal/automation";
import type * as connectors from "../bindings/github.com/garamsh/garam/garam-desktop/internal/connectors";
import type * as document from "../bindings/github.com/garamsh/garam/garam-desktop/internal/document";
import type * as message from "../bindings/github.com/garamsh/garam/garam-desktop/internal/message";
import type * as participant from "../bindings/github.com/garamsh/garam/garam-desktop/internal/participant";
import type * as permission from "../bindings/github.com/garamsh/garam/garam-desktop/internal/permission";

// The types of what the hub takes and answers are generated from the
// core's Go types (make -C garam-desktop gen); these are the page's
// names for them.
export {
  type ConnectorAnswer,
  ConnectorState,
} from "../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
export { Every } from "../bindings/github.com/garamsh/garam/garam-desktop/internal/automation";
export { SignInState } from "../bindings/github.com/garamsh/garam/garam-desktop/internal/connectors";
export { Format as DocumentFormat } from "../bindings/github.com/garamsh/garam/garam-desktop/internal/document";
export { TaskState } from "../bindings/github.com/garamsh/garam/garam-desktop/internal/message";
export { Kind } from "../bindings/github.com/garamsh/garam/garam-desktop/internal/participant";
export type Participant = participant.Participant;
export type NewBot = participant.NewBot;
export type Entry = message.Entry;
// One message as the hub keeps it.
export type Sent = message.Message;
export type Conversation = message.Conversation;
export type Mail = message.Mail;
// What a bot asks the owner to grant it.
export type GrantRequest = message.Request;
export type Settings = permission.Settings;
export type Schedule = automation.Schedule;
export type AutomationDraft = automation.Draft;
export type Automation = automation.Automation;
export type DocumentSummary = document.Summary;
export type HubDocument = document.Document;
export type DocumentDraft = document.Draft;
export type Connector = connectors.Connector;
export type NewConnector = connectors.NewConnector;
export type SignIn = connectors.SignIn;
export type SignInProgress = connectors.SignInProgress;
export type Tool = connectors.Tool;

// Page-local until #2438's bindings land: the shapes of its contract.
export interface Group {
  id: string;
  name: string;
  lead: string;
  members: string[] | null;
}
export interface NewGroup {
  name: string;
  lead: string;
  members: string[] | null;
}
export type ItemState = "" | "open" | "waiting" | "done";
export type Woken = "" | "woken" | "notified" | "held" | "denied" | "not-woken";
export interface Product {
  id: string;
  name: string;
  manager: string;
}
export interface ProductDraft {
  name: string;
  manager: string;
}
export interface Process {
  id: string;
  product: string;
  name: string;
  owner: string;
  next: string[] | null;
}
export interface ProcessDraft {
  name: string;
  owner: string;
  next: string[] | null;
}
export interface Item {
  id: string;
  product: string;
  process: string;
  parent: string;
  title: string;
  content: string;
  state: ItemState;
  subItems: string[] | null;
  changedAt: string;
}
export interface ItemDraft {
  product: string;
  process: string;
  title: string;
  content: string;
}
export interface Move {
  item: string;
  from: string;
  to: string[] | null;
  by: string;
  at: string;
  woken: Woken;
}
export interface ItemFilter {
  product: string;
  process: string;
  owner: string;
  state: ItemState;
}
const unbound = async (): Promise<never> => {
  throw new Error("not bound yet");
};

// The owner's participant id, as the core fixes it.
export const OWNER = "owner";

// What the page asks of the hub, through the bindings generated from
// the core's bound services. A list the core answers as null is empty.
export const hubCore = {
  participants: async () => (await ParticipantService.Participants()) ?? [],
  createBot: async (bot: NewBot) => await ParticipantService.CreateBot(bot),
  conversation: async (bot: string) =>
    (await MessageService.Conversation(bot)) ?? [],
  // The chat between two participants, which the owner only reads.
  conversationBetween: async (a: string, b: string) =>
    (await MessageService.ConversationBetween(a, b)) ?? [],
  // Every chat the participant takes part in, the latest first.
  conversations: async (participant: string) =>
    (await MessageService.Conversations(participant)) ?? [],
  send: async (bot: string, body: string) => {
    await MessageService.SendMessage(bot, body);
  },
  // repliedTo is the mail this one answers, empty for none.
  sendMail: async (recipient: string, body: string, repliedTo: string) => {
    await MessageService.SendMail(recipient, body, repliedTo);
  },
  // The participant's mail, oldest first.
  inbox: async (participant: string) =>
    (await MessageService.Inbox(participant)) ?? [],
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
  grantRequests: async () => (await MessageService.GrantRequests()) ?? [],
  approveGrantRequest: async (id: string) => {
    await MessageService.ApproveGrantRequest(id);
  },
  refuseGrantRequest: async (id: string) => {
    await MessageService.RefuseGrantRequest(id);
  },
  settings: async () => await SettingsService.Settings(),
  setSettings: async (settings: Settings) => {
    await SettingsService.SetSettings(settings);
  },
  // Every automation, in the order they were created.
  automations: async () => (await AutomationService.Automations()) ?? [],
  createAutomation: async (draft: AutomationDraft) =>
    await AutomationService.CreateAutomation(draft),
  changeAutomation: async (id: string, draft: AutomationDraft) =>
    await AutomationService.ChangeAutomation(id, draft),
  removeAutomation: async (id: string) => {
    await AutomationService.RemoveAutomation(id);
  },
  // The documents without their content, the one changed last first.
  documents: async () => (await DocumentService.Documents()) ?? [],
  document: async (id: string) => await DocumentService.Document(id),
  // A document's content as the HTML the core kept for the sandboxed
  // frame.
  documentHtml: async (id: string) => await DocumentService.DocumentHTML(id),
  createDocument: async (draft: DocumentDraft) =>
    await DocumentService.CreateDocument(draft),
  changeDocument: async (id: string, draft: DocumentDraft) =>
    await DocumentService.ChangeDocument(id, draft),
  removeDocument: async (id: string) => {
    await DocumentService.RemoveDocument(id);
  },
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
  // Starts signing in to a service, such as "github", for its connector.
  startConnectorSignIn: async (provider: string) =>
    await ConnectorService.StartSignIn(provider),
  connectorSignInProgress: async (id: string) =>
    await ConnectorService.SignInProgress(id),
  cancelConnectorSignIn: async (id: string) => {
    await ConnectorService.CancelSignIn(id);
  },
  // The groups, ordered by id.
  groups: unbound as () => Promise<Group[]>,
  createGroup: unbound as (group: NewGroup) => Promise<Group>,
  products: unbound as () => Promise<Product[]>,
  // A product with its processes.
  product: unbound as (
    id: string,
  ) => Promise<{ product: Product; processes: Process[] }>,
  createProduct: unbound as (draft: ProductDraft) => Promise<Product>,
  changeProduct: unbound as (
    id: string,
    draft: ProductDraft,
  ) => Promise<Product>,
  // Removes the product with its processes and items.
  removeProduct: unbound as (id: string) => Promise<void>,
  addProcess: unbound as (
    product: string,
    draft: ProcessDraft,
  ) => Promise<Process>,
  changeProcess: unbound as (
    id: string,
    draft: ProcessDraft,
  ) => Promise<Process>,
  removeProcess: unbound as (id: string) => Promise<void>,
  // The items the filter's non-empty fields match; owner matches a
  // group's lead too.
  items: unbound as (filter: Partial<ItemFilter>) => Promise<Item[]>,
  // An item with its moves, the oldest first.
  item: unbound as (id: string) => Promise<{ item: Item; moves: Move[] }>,
  createItem: unbound as (draft: ItemDraft) => Promise<Item>,
  changeItem: unbound as (id: string, draft: ItemDraft) => Promise<Item>,
  // Hands the item to one next process, or to several as sub-items.
  handOn: unbound as (item: string, next: string[]) => Promise<Item>,
  finishItem: unbound as (id: string) => Promise<Item>,
};

export type HubCore = typeof hubCore;
