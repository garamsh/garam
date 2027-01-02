import {
  ConnectorState,
  type HubCore,
  RequestBarrier,
  SignInState,
} from "../core/hub";

// A hub that holds nobody, for the tests of what is no chat.
export const stubHub: HubCore = {
  participants: async () => [],
  createBot: async () => {
    throw new Error("no hub");
  },
  setLook: async () => {},
  works: async () => [],
  chatWorks: async () => [],
  workSteps: async () => [],
  stopWork: async () => {},
  conversation: async () => [],
  chatBots: async () => [],
  orgChats: async () => ({ chats: [], orgs: [] }),
  chatsOfOrg: async () => ({ chats: [], orgs: [] }),
  readOrgChat: async () => {},
  chatBotAvailability: async () => {
    throw new Error("no hub");
  },
  conversationEvents: async () => [],
  cards: async () => [],
  openCards: async () => [],
  orgCards: async () => [],
  answerCard: async () => {},
  answerOrgCard: async () => {},
  skillCardText: async () => "",
  conversations: async () => [],
  setChat: async () => {},
  deleteChat: async () => ({
    keptBy: "",
    missing: "",
    retries: false,
    botRemoved: false,
  }),
  takeKept: async () => ({
    keptBy: "",
    missing: "",
    retries: false,
    botRemoved: false,
  }),
  waiting: async () => [],
  conversationBetween: async () => [],
  send: async () => {},
  sendInChat: async () => {},
  newChats: async () => false,
  beginChat: async () => "",
  sendAgain: async () => {},
  checkTasks: async () => {},
  sendWithFiles: async () => {},
  messageFile: async () => ({ name: "", type: "", data: "" }),
  earlierChat: async () => ({ messages: [], next: "" }),
  sendMail: async () => {},
  exchanged: async () => [],
  markRead: async () => {},
  suggestions: async () => true,
  setSuggestions: async () => {},
  markChatRead: async () => {},
  heldMessages: async () => [],
  heldTasks: async () => [],
  approveTask: async () => {},
  refuseTask: async () => {},
  heldComments: async () => [],
  approveComment: async () => {},
  refuseComment: async () => {},
  approveMessage: async () => {},
  refuseMessage: async () => {},
  grantRequests: async () => [],
  approveGrantRequest: async () => {},
  refuseGrantRequest: async () => {},
  ownerAsks: async () => [],
  answerOwnerAsk: async () => {},
  botPermissions: async () => ({
    senders: [],
    others: [],
    limits: { mailsPerHour: 30, wakeDepth: 8, wakes: 32 },
  }),
  botWaking: async () => ({ barrier: "", on: true }),
  setBotWaking: async () => {},
  givenWork: async () => ({
    on: false,
    everybody: false,
    chosen: null,
    isolated: true,
  }),
  setGivenWork: async () => {},
  organizationDecisions: async () => ({ labels: {}, organizations: [] }),
  allowSender: async () => {},
  takeBackSender: async () => {},
  settings: async () => ({
    mailsPerHour: 30,
    wakeDepth: 8,
    wakes: 32,
  }),
  setSettings: async () => {},
  stopSwitch: async () => ({ on: false }),
  setStopSwitch: async () => {},
  automations: async () => [],
  automationFolder: async () => "",
  createAutomation: async () => {
    throw new Error("no hub");
  },
  changeAutomation: async () => {
    throw new Error("no hub");
  },
  removeAutomation: async () => {},
  hookAutomation: async () => {
    throw new Error("no hub");
  },
  replaceAutomationSecret: async () => {
    throw new Error("no hub");
  },
  automationUnusable: async () => RequestBarrier.$zero,
  automationRows: async () => [],
  cancelBotWait: async () => {},
  automationTools: async () => [],
  gitHubRepositories: async () => [],
  gitHubPullRequests: async () => [],
  canvasImages: async () => [],
  putCanvasImage: async () => {},
  mailOrganizations: async () => [],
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
  setConnectorForWorkers: async () => {},
  workerConnections: async () => [],
  connectionsKeptFromWorkers: async () => [],
  setConnectionForWorkers: async () => {},
  startConnectorSignIn: async () => {
    throw new Error("no hub");
  },
  connectorSignInProgress: async () => ({
    state: SignInState.SignInWaiting,
    detail: "",
  }),
  cancelConnectorSignIn: async () => {},
  secrets: async () => [],
  workersOn: async () => false,
  keptWorkers: async () => [],
  workers: async () => [],
  worker: async () => {
    throw new Error("no such worker");
  },
  onWorkersChanged: () => () => {},
  stopWorker: async () => {},
  stopWorkers: async () => {},
  sendAboutWorker: async () => {},
  deleteWorkerFiles: async () => {},
  openWorkerFolder: async () => {},
  workerLeft: async () => ({
    unknown: false,
    bytes: 0,
    files: null,
    moreFiles: false,
    clones: null,
    checked: "",
  }),
  workerSteps: async () => [],
  siteAddresses: async () => [],
  checkSites: async () => [],
  confirmSite: async () => {
    throw new Error("no hub");
  },
  siteTold: async () => {
    throw new Error("no hub");
  },
  runningVersion: async () => "",
  checkUpdate: async () => ({
    current: "0.1.0",
    currentDate: "0001-01-01T00:00:00Z",
    latest: "0.1.0",
    available: false,
    downloadUrl: "https://garam.sh/download",
    viaSystem: false,
    managed: false,
    inApp: false,
  }),
  prepareUpdate: async () => {
    throw new Error("no hub");
  },
  installUpdate: async () => {
    throw new Error("no hub");
  },
  wentBackFrom: async () => "",
  tryUpdateAgain: async () => {
    throw new Error("no hub");
  },
  daemonWentBackFrom: async () => "",
  tryDaemonAgain: async () => {
    throw new Error("no hub");
  },
  onDaemonChanged: () => () => {},
  onDataCopying: () => () => {},
  prepareChange: async () => {
    throw new Error("no hub");
  },
  stayOnVersion: async () => {},
  changeVersion: async () => {
    throw new Error("no hub");
  },
  takeHanded: async () => ({ page: "", missed: "" }),
  addSecret: async () => {
    throw new Error("no hub");
  },
  changeSecret: async () => {
    throw new Error("no hub");
  },
  removeSecret: async () => {
    throw new Error("no hub");
  },
  giveSecret: async () => {
    throw new Error("no hub");
  },
  takeBackSecret: async () => {
    throw new Error("no hub");
  },
  setSecretForWorkers: async () => {
    throw new Error("no hub");
  },
  orgKeys: async () => [],
  slackLink: async () => ({
    connected: false,
    linked: false,
    name: "",
    try: null,
  }),
  endSlackLink: async () => {},
  groups: async () => [],
  createGroup: async () => {
    throw new Error("no hub");
  },
};
