import {
  AutomationService,
  BotPermissionService,
  ConnectorService,
  DocumentService,
  MessageService,
  ParticipantService,
  ProductService,
  SecretService,
  SettingsService,
  StoreService,
  UpdateService,
} from "../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import type * as automation from "../bindings/github.com/garamsh/garam/garam-desktop/internal/automation";
import type * as connectors from "../bindings/github.com/garamsh/garam/garam-desktop/internal/connectors";
import type * as document from "../bindings/github.com/garamsh/garam/garam-desktop/internal/document";
import type * as message from "../bindings/github.com/garamsh/garam/garam-desktop/internal/message";
import type * as order from "../bindings/github.com/garamsh/garam/garam-desktop/internal/order";
import type * as participant from "../bindings/github.com/garamsh/garam/garam-desktop/internal/participant";
import type * as permission from "../bindings/github.com/garamsh/garam/garam-desktop/internal/permission";
import type * as product from "../bindings/github.com/garamsh/garam/garam-desktop/internal/product";
import type * as secret from "../bindings/github.com/garamsh/garam/garam-desktop/internal/secret";
import { State as ItemState } from "../bindings/github.com/garamsh/garam/garam-desktop/internal/product";

// The types of what the hub takes and answers are generated from the
// core's Go types (make -C garam-desktop gen); these are the page's
// names for them.
export {
  type ConnectorAnswer,
  ConnectorState,
  type SecretAnswer,
  SecretState,
  type Update,
} from "../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
export { Every } from "../bindings/github.com/garamsh/garam/garam-desktop/internal/automation";
export { SignInState } from "../bindings/github.com/garamsh/garam/garam-desktop/internal/connectors";
export {
  Format as DocumentFormat,
  Kind as VersionKind,
  Level as DocumentLevel,
  State as ReviewState,
} from "../bindings/github.com/garamsh/garam/garam-desktop/internal/document";
export {
  EventKind,
  TaskState,
} from "../bindings/github.com/garamsh/garam/garam-desktop/internal/message";
export { Kind } from "../bindings/github.com/garamsh/garam/garam-desktop/internal/participant";
export type Participant = participant.Participant;
export type NewBot = participant.NewBot;
export type Entry = message.Entry;
export type FileInfo = message.FileInfo;
// A file to attach to a chat message; data is the file's bytes as base64,
// which is how the bindings carry bytes.
export type Upload = message.Upload;
// One message as the hub keeps it.
export type Sent = message.Message;
export type Conversation = message.Conversation;
// One conversation of a bot with the owner: its default one, whose id
// is DEFAULT_THREAD, or a topic.
export type Thread = message.Thread;
export const DEFAULT_THREAD = "default";
export type Mail = message.Mail;
// What a bot asks the owner to grant it.
export type GrantRequest = message.Request;
export type Settings = permission.Settings;
// Who may reach one bot, and the PC-wide limits over them.
export type { Sender } from "../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
export type Schedule = automation.Schedule;
export type AutomationDraft = automation.Draft;
export type Automation = automation.Automation;
export type DocumentSummary = document.Summary;
export type HubDocument = document.Document;
export type DocumentDraft = document.Draft;
export type DocumentFolder = document.Folder;
export type FolderRule = document.Rule;
export type FolderRules = Awaited<
  ReturnType<typeof DocumentService.DocumentFolders>
>;
export type DocumentEditor = document.Editor;
export type DocumentVersion = document.Version;
export type Suggestion = document.Suggestion;
export type NewSuggestion = document.NewSuggestion;
export type DraftCopy = document.Copy;
export type DraftCopyView = document.CopyView;
export type NewDraftCopy = document.NewCopy;
export type Connector = connectors.Connector;
export type NewConnector = connectors.NewConnector;
export type SignIn = connectors.SignIn;
export type SignInProgress = connectors.SignInProgress;
export type Tool = connectors.Tool;
export {
  Kind as SecretKind,
  Provider as SecretProvider,
} from "../bindings/github.com/garamsh/garam/garam-desktop/internal/secret";
export type Secret = secret.Secret;
export type NewSecret = secret.NewSecret;
export type SecretChange = secret.Change;
export type Group = participant.Group;
export type NewGroup = participant.NewGroup;
export { ItemState };
export { Woken } from "../bindings/github.com/garamsh/garam/garam-desktop/internal/product";
export type Order = order.Order;
export type OrderDraft = order.Draft;
export { State as OrderState } from "../bindings/github.com/garamsh/garam/garam-desktop/internal/order";
export type Product = product.Product;
export type ProductDraft = product.ProductDraft;
export type Promotion = product.Promotion;
export type Process = product.Process;
export type ProcessDraft = product.ProcessDraft;
export type Item = product.Item;
export type ItemDraft = product.ItemDraft;
export type Move = product.Move;
export type ItemFilter = product.Filter;

// The owner's participant id, as the core fixes it.
export const OWNER = "owner";

// What the page asks of the hub, through the bindings generated from
// the core's bound services. A list the core answers as null is empty.
const fromBase64 = (s: string) =>
  Uint8Array.from(atob(s), (c) => c.charCodeAt(0));

export const hubCore = {
  participants: async () => (await ParticipantService.Participants()) ?? [],
  createBot: async (bot: NewBot) => await ParticipantService.CreateBot(bot),
  // Changes how a bot is drawn: look is the page's own text.
  setLook: async (bot: string, look: string) => {
    await ParticipantService.SetLook(bot, look);
  },
  conversation: async (bot: string, thread?: string) =>
    (thread && thread !== DEFAULT_THREAD
      ? await MessageService.ConversationIn(bot, thread)
      : await MessageService.Conversation(bot)) ?? [],
  // What happened in the conversation besides messages: the tools the bot
  // used and the answers other bots sent it, in order.
  conversationEvents: async (bot: string, thread?: string) =>
    (await MessageService.ConversationEvents(
      bot,
      thread && thread !== DEFAULT_THREAD ? thread : "",
    )) ?? [],
  // The bot's open conversations, the default one first.
  threads: async (bot: string) => (await MessageService.Threads(bot)) ?? [],
  createThread: async (bot: string, title: string) =>
    await MessageService.CreateThread(bot, title),
  renameThread: async (thread: string, title: string) => {
    await MessageService.RenameThread(thread, title);
  },
  // A closed topic takes no message and is no longer listed.
  closeThread: async (thread: string) => {
    await MessageService.CloseThread(thread);
  },
  // The chat between two participants, which the owner only reads.
  conversationBetween: async (a: string, b: string) =>
    (await MessageService.ConversationBetween(a, b)) ?? [],
  // Every chat the participant takes part in, the latest first.
  conversations: async (participant: string) =>
    (await MessageService.Conversations(participant)) ?? [],
  send: async (bot: string, body: string, thread?: string) => {
    if (thread && thread !== DEFAULT_THREAD) {
      await MessageService.SendMessageIn(bot, thread, body);
    } else {
      await MessageService.SendMessage(bot, body);
    }
  },
  // Sends the chat with files attached, in the default conversation or a
  // topic's; the core keeps each file's bytes and lists its name, type and
  // size on the entry.
  sendWithFiles: async (
    bot: string,
    body: string,
    files: Upload[],
    thread?: string,
  ) => {
    await MessageService.SendMessageWithFiles(
      bot,
      thread || DEFAULT_THREAD,
      body,
      files,
    );
  },
  // The file at index of a message, in the order it was attached.
  messageFile: async (message: string, index: number) =>
    await MessageService.MessageFile(message, index),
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
  // The images of a canvas document, and one put in it (ADR-0238).
  canvasImages: async (id: string) =>
    (await DocumentService.CanvasImages(id)) ?? [],
  putCanvasImage: async (id: string, image: document.Image) => {
    await DocumentService.PutCanvasImage(id, image);
  },
  createDocument: async (draft: DocumentDraft) =>
    await DocumentService.CreateDocument(draft),
  changeDocument: async (id: string, draft: DocumentDraft) =>
    await DocumentService.ChangeDocument(id, draft),
  removeDocument: async (id: string) => {
    await DocumentService.RemoveDocument(id);
  },
  // The folders, each with its rules, and the rules at the top.
  documentFolders: async () => await DocumentService.DocumentFolders(),
  createDocumentFolder: async (name: string, parent: string) =>
    await DocumentService.CreateDocumentFolder({ name, parent }),
  changeDocumentFolder: async (id: string, name: string, parent: string) =>
    await DocumentService.ChangeDocumentFolder(id, { name, parent }),
  removeDocumentFolder: async (id: string) => {
    await DocumentService.RemoveDocumentFolder(id);
  },
  moveDocument: async (id: string, folder: string) =>
    await DocumentService.MoveDocument(id, folder),
  // Sets what a participant may do in a folder, "" for the top; no
  // level takes the rule away.
  setDocumentRule: async (rule: FolderRule) => {
    await DocumentService.SetDocumentRule(rule);
  },
  // What the owner may do in a document: edit directly, or suggest.
  documentAccess: async (id: string) =>
    await DocumentService.DocumentAccess(id),
  // Who has the document open or changed it a moment ago.
  documentEditors: async (id: string) =>
    (await DocumentService.DocumentEditors(id)) ?? [],
  // Every version, the latest first.
  documentHistory: async (id: string) =>
    (await DocumentService.DocumentHistory(id)) ?? [],
  undoDocumentVersion: async (id: string, number: number) =>
    await DocumentService.UndoDocumentVersion(id, number),
  documentSuggestions: async (id: string) =>
    (await DocumentService.DocumentSuggestions(id))?.suggestions ?? [],
  // The open suggestions with the encoded Yjs snapshot of the text their
  // places refer to; the snapshot is none where the hub sent none. Read
  // this where the suggestions are drawn in the text, and
  // documentSuggestions where the list alone is shown.
  documentSuggestionSet: async (id: string) => {
    const set = await DocumentService.DocumentSuggestions(id);
    return {
      snapshot: set?.snapshot ? fromBase64(set.snapshot) : undefined,
      suggestions: set?.suggestions ?? [],
    };
  },
  suggestDocumentChange: async (suggestion: NewSuggestion) =>
    await DocumentService.SuggestDocumentChange(suggestion),
  decideDocumentSuggestion: async (id: string, accept: boolean) =>
    await DocumentService.DecideDocumentSuggestion(id, accept),
  documentCopies: async (id: string) =>
    (await DocumentService.DocumentCopies(id)) ?? [],
  documentCopy: async (id: string) => await DocumentService.DocumentCopy(id),
  writeDocumentCopy: async (copy: NewDraftCopy) =>
    await DocumentService.WriteDocumentCopy(copy),
  decideDocumentCopy: async (id: string, apply: boolean) =>
    await DocumentService.DecideDocumentCopy(id, apply),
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
  // The secrets, without their values.
  secrets: async () => (await SecretService.Secrets()) ?? [],
  addSecret: async (secret: NewSecret) => await SecretService.Add(secret),
  changeSecret: async (id: string, change: SecretChange) =>
    await SecretService.Change(id, change),
  removeSecret: async (id: string) => await SecretService.Remove(id),
  // The groups, ordered by id.
  groups: async () => (await ParticipantService.Groups()) ?? [],
  createGroup: async (group: NewGroup) =>
    await ParticipantService.CreateGroup(group),
  products: async () => (await ProductService.Products()) ?? [],
  // A product with its processes, in the order they were added.
  product: async (id: string) => {
    const { processes, ...product } = await ProductService.Product(id);
    return { product, processes: processes ?? [] };
  },
  createProduct: async (draft: ProductDraft) =>
    await ProductService.CreateProduct(draft),
  changeProduct: async (id: string, draft: ProductDraft) =>
    await ProductService.ChangeProduct(id, draft),
  // What the Store shows of a product, and whether it shows it.
  setPromotion: async (id: string, promotion: Promotion) =>
    await ProductService.SetPromotion(id, promotion),
  publish: async (id: string) => await ProductService.Publish(id),
  unpublish: async (id: string) => await ProductService.Unpublish(id),
  // The orders the current organization's products received, one order
  // with its steps and result, and an order the owner places.
  orders: async () => (await StoreService.Orders()) ?? [],
  order: async (id: string) => await StoreService.Order(id),
  placeOrder: async (product: string, draft: OrderDraft) =>
    await StoreService.PlaceOrder(product, draft),
  // Removes the product with its processes and items.
  removeProduct: async (id: string) => {
    await ProductService.RemoveProduct(id);
  },
  addProcess: async (product: string, draft: ProcessDraft) =>
    await ProductService.AddProcess(product, draft),
  changeProcess: async (id: string, draft: ProcessDraft) =>
    await ProductService.ChangeProcess(id, draft),
  removeProcess: async (id: string) => {
    await ProductService.RemoveProcess(id);
  },
  // The items the filter's non-empty fields match; owner matches a
  // group's lead too.
  items: async (filter: Partial<ItemFilter>) =>
    (await ProductService.Items({
      product: "",
      process: "",
      owner: "",
      state: ItemState.$zero,
      ...filter,
    })) ?? [],
  // An item with its moves, the first first.
  item: async (id: string) => {
    const { moves, ...item } = await ProductService.Item(id);
    return { item, moves: moves ?? [] };
  },
  createItem: async (draft: ItemDraft) =>
    await ProductService.CreateItem(draft),
  changeItem: async (id: string, draft: ItemDraft) =>
    await ProductService.ChangeItem(id, draft),
  // Hands the item to one next process, or to several as sub-items.
  handOn: async (item: string, next: string[]) =>
    await ProductService.HandOn(item, next),
  finishItem: async (id: string) => await ProductService.FinishItem(id),
  // Asks garam.sh whether a release newer than this app exists.
  checkUpdate: async () => await UpdateService.CheckUpdate(),
};

export type HubCore = typeof hubCore;
export type BotPermissions = Awaited<ReturnType<HubCore["botPermissions"]>>;
export type OrganizationDecisions = Awaited<
  ReturnType<HubCore["organizationDecisions"]>
>;
