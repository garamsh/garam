import {
  ConnectorState,
  DocumentLevel,
  type HubCore,
  SignInState,
} from "./hub";

// A hub that holds nobody, for the tests of what is no chat.
export const stubHub: HubCore = {
  participants: async () => [],
  createBot: async () => {
    throw new Error("no hub");
  },
  setLook: async () => {},
  conversation: async () => [],
  conversationEvents: async () => [],
  conversations: async () => [],
  waiting: async () => [],
  conversationBetween: async () => [],
  send: async () => {},
  sendWithFiles: async () => {},
  messageFile: async () => ({ name: "", type: "", data: "" }),
  sendMail: async () => {},
  exchanged: async () => [],
  markRead: async () => {},
  heldMessages: async () => [],
  approveMessage: async () => {},
  refuseMessage: async () => {},
  grantRequests: async () => [],
  approveGrantRequest: async () => {},
  refuseGrantRequest: async () => {},
  botPermissions: async () => ({
    senders: [],
    others: [],
    limits: { botToBot: true, mailsPerHour: 30, wakeDepth: 8, wakes: 32 },
  }),
  organizationDecisions: async () => ({ labels: {}, organizations: [] }),
  allowSender: async () => {},
  takeBackSender: async () => {},
  settings: async () => ({
    botToBot: true,
    mailsPerHour: 30,
    wakeDepth: 8,
    wakes: 32,
  }),
  setSettings: async () => {},
  automations: async () => [],
  createAutomation: async () => {
    throw new Error("no hub");
  },
  changeAutomation: async () => {
    throw new Error("no hub");
  },
  removeAutomation: async () => {},
  documents: async () => [],
  document: async () => {
    throw new Error("no hub");
  },
  documentHtml: async () => "",
  canvasImages: async () => [],
  putCanvasImage: async () => {},
  createDocument: async () => {
    throw new Error("no hub");
  },
  changeDocument: async () => {
    throw new Error("no hub");
  },
  removeDocument: async () => {},
  documentFolders: async () => ({ folders: [], top: [] }),
  createDocumentFolder: async () => {
    throw new Error("no hub");
  },
  changeDocumentFolder: async () => {
    throw new Error("no hub");
  },
  removeDocumentFolder: async () => {},
  moveDocument: async () => {
    throw new Error("no hub");
  },
  setDocumentRule: async () => {},
  documentAccess: async () => DocumentLevel.LevelEdit,
  documentEditors: async () => [],
  documentsEditing: async () => [],
  documentOrganizations: async () => [],
  mailOrganizations: async () => [],
  documentHistory: async () => [],
  undoDocumentVersion: async () => {
    throw new Error("no hub");
  },
  documentSuggestions: async () => [],
  documentSuggestionSet: async () => ({
    snapshot: undefined,
    suggestions: [],
  }),
  suggestDocumentChange: async () => {
    throw new Error("no hub");
  },
  decideDocumentSuggestion: async () => {
    throw new Error("no hub");
  },
  documentCopies: async () => [],
  documentCopy: async () => {
    throw new Error("no hub");
  },
  writeDocumentCopy: async () => {
    throw new Error("no hub");
  },
  decideDocumentCopy: async () => {
    throw new Error("no hub");
  },
  connectors: async () => [],
  addConnector: async () => {
    throw new Error("no hub");
  },
  connectorTools: async () => ({
    state: ConnectorState.ConnectorDone,
    tools: [],
    detail: "",
  }),
  removeConnector: async () => ({
    state: ConnectorState.ConnectorDone,
    detail: "",
  }),
  giveConnector: async () => {},
  takeBackConnector: async () => {},
  startConnectorSignIn: async () => {
    throw new Error("no hub");
  },
  connectorSignInProgress: async () => ({
    state: SignInState.SignInWaiting,
    detail: "",
  }),
  cancelConnectorSignIn: async () => {},
  secrets: async () => [],
  checkUpdate: async () => ({
    current: "0.1.0",
    latest: "0.1.0",
    available: false,
    downloadUrl: "https://garam.sh/download",
  }),
  addSecret: async () => {
    throw new Error("no hub");
  },
  changeSecret: async () => {
    throw new Error("no hub");
  },
  removeSecret: async () => {
    throw new Error("no hub");
  },
  groups: async () => [],
  createGroup: async () => {
    throw new Error("no hub");
  },
};
