import { ConnectorState, type HubCore, SignInState } from "./hub";

// A hub that holds nobody, for the tests of what is no chat.
export const stubHub: HubCore = {
  participants: async () => [],
  createBot: async () => {
    throw new Error("no hub");
  },
  conversation: async () => [],
  conversationBetween: async () => [],
  conversations: async () => [],
  send: async () => {},
  sendMail: async () => {},
  inbox: async () => [],
  markRead: async () => {},
  heldMessages: async () => [],
  approveMessage: async () => {},
  refuseMessage: async () => {},
  grantRequests: async () => [],
  approveGrantRequest: async () => {},
  refuseGrantRequest: async () => {},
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
  createDocument: async () => {
    throw new Error("no hub");
  },
  changeDocument: async () => {
    throw new Error("no hub");
  },
  removeDocument: async () => {},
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
};
