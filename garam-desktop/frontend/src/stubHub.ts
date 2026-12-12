import {
  ConnectorState,
  DocumentLevel,
  type Group,
  type HubCore,
  type Item,
  ItemState,
  type Move,
  OWNER,
  type Participant,
  type Process,
  type Product,
  SignInState,
  Woken,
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
  threads: async (bot) => [
    { id: "default", bot, title: "", createdAt: "", closed: false },
  ],
  createThread: async () => {
    throw new Error("no hub");
  },
  renameThread: async () => {},
  closeThread: async () => {},
  conversationBetween: async () => [],
  conversations: async () => [],
  send: async () => {},
  sendWithFiles: async () => {},
  messageFile: async () => ({ name: "", type: "", data: "" }),
  sendMail: async () => {},
  inbox: async () => [],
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
  products: async () => [],
  product: async () => {
    throw new Error("no hub");
  },
  createProduct: async () => {
    throw new Error("no hub");
  },
  changeProduct: async () => {
    throw new Error("no hub");
  },
  setPromotion: async () => {
    throw new Error("no hub");
  },
  publish: async () => {
    throw new Error("no hub");
  },
  unpublish: async () => {
    throw new Error("no hub");
  },
  orders: async () => [],
  order: async () => {
    throw new Error("no hub");
  },
  placeOrder: async () => {
    throw new Error("no hub");
  },
  removeProduct: async () => {},
  addProcess: async () => {
    throw new Error("no hub");
  },
  changeProcess: async () => {
    throw new Error("no hub");
  },
  removeProcess: async () => {},
  items: async () => [],
  item: async () => {
    throw new Error("no hub");
  },
  createItem: async () => {
    throw new Error("no hub");
  },
  changeItem: async () => {
    throw new Error("no hub");
  },
  handOn: async () => {
    throw new Error("no hub");
  },
  finishItem: async () => {
    throw new Error("no hub");
  },
};

// A hub that keeps groups, products, processes and items in memory by
// the core's rules as the owner acts (#2438), for the tests of the
// screens that build and run a product. Every wake is not-woken.
export function productHub(participants: Participant[]): HubCore {
  const groups: Group[] = [];
  const products: Product[] = [];
  const processes: Process[] = [];
  const items: Item[] = [];
  const moves: Move[] = [];
  let made = 0;
  const id = (prefix: string) => `${prefix}${++made}`;
  const found = <T extends { id: string }>(all: T[], id: string) => {
    const one = all.find((each) => each.id === id);
    if (!one) throw new Error(`no such ${id}`);
    return one;
  };
  const resolves = (who: string) =>
    participants.some((one) => one.id === who) ||
    groups.some((one) => one.id === who);
  const lead = (who: string) =>
    groups.find((one) => one.id === who)?.lead ?? who;
  const move = (item: string, from: string, to: string[]) =>
    moves.push({
      id: id("m"),
      item,
      from,
      to,
      by: OWNER,
      at: "2026-12-11T10:00:00Z",
      woken: Woken.WokenNobody,
    });
  const checkNext = (product: string, self: string, next: string[]) => {
    for (const one of next) {
      if (one === self) throw new Error("a process can't follow itself");
      if (found(processes, one).product !== product)
        throw new Error("a next process is of another product");
    }
  };
  const join = (parent: string) => {
    const item = found(items, parent);
    const subs = (item.subItems ?? []).map((sub) => found(items, sub));
    if (subs.every((sub) => sub.state === ItemState.StateDone))
      item.state = ItemState.StateOpen;
  };
  return {
    ...stubHub,
    participants: async () => participants,
    groups: async () => [...groups],
    createGroup: async ({ name, lead, members }) => {
      const group = {
        id: id("g"),
        name,
        lead,
        members: [...new Set([lead, ...(members ?? [])])],
      };
      groups.push(group);
      return group;
    },
    products: async () => [...products],
    product: async (product) => ({
      product: { ...found(products, product) },
      processes: processes
        .filter((one) => one.product === product)
        .map((one) => ({ ...one })),
    }),
    createProduct: async ({ name, manager }) => {
      if (!resolves(manager)) throw new Error("a product needs a manager");
      const product = {
        id: id("p"),
        name,
        manager,
        organization: "acme",
        promotion: { title: "", summary: "", introduction: "", image: "" },
        published: false,
      };
      products.push(product);
      return product;
    },
    changeProduct: async (product, { name, manager }) => {
      if (!resolves(manager)) throw new Error("a product needs a manager");
      return Object.assign(found(products, product), { name, manager });
    },
    setPromotion: async (product, promotion) =>
      Object.assign(found(products, product), { promotion }),
    publish: async (product) =>
      Object.assign(found(products, product), { published: true }),
    unpublish: async (product) =>
      Object.assign(found(products, product), { published: false }),
    removeProduct: async (product) => {
      products.splice(products.indexOf(found(products, product)), 1);
    },
    addProcess: async (product, { name, owner, next }) => {
      const process = { id: id("s"), product, name, owner, next };
      checkNext(product, process.id, next ?? []);
      processes.push(process);
      return process;
    },
    changeProcess: async (process, { name, owner, next }) => {
      const kept = found(processes, process);
      checkNext(kept.product, process, next ?? []);
      return Object.assign(kept, { name, owner, next });
    },
    removeProcess: async (process) => {
      if (items.some((item) => item.process === process))
        throw new Error("the process holds items");
      if (processes.some((one) => one.next?.includes(process)))
        throw new Error("another process names it next");
      processes.splice(processes.indexOf(found(processes, process)), 1);
    },
    items: async ({ product, process, owner, state }) =>
      items
        .filter(
          (item) =>
            (!product || item.product === product) &&
            (!process || item.process === process) &&
            (!state || item.state === state) &&
            (!owner || lead(found(processes, item.process).owner) === owner),
        )
        .map((item) => ({ ...item })),
    item: async (item) => ({
      item: { ...found(items, item) },
      moves: moves.filter((one) => one.item === item),
    }),
    createItem: async ({ product, process, title, content }) => {
      const item: Item = {
        id: id("i"),
        product,
        process,
        parent: "",
        title,
        content,
        state: ItemState.StateOpen,
        subItems: null,
        changedAt: "2026-12-11T10:00:00Z",
      };
      items.push(item);
      move(item.id, "", [process]);
      return item;
    },
    changeItem: async (item, { title, content }) =>
      Object.assign(found(items, item), { title, content }),
    handOn: async (handed, next) => {
      const item = found(items, handed);
      if (item.state !== ItemState.StateOpen)
        throw new Error("the item isn't open");
      const from = item.process;
      if (next.length === 1) item.process = next[0];
      else {
        item.state = ItemState.StateWaiting;
        item.subItems = next.map((process) => {
          const sub = { ...item, id: id("i"), process, parent: item.id };
          sub.state = ItemState.StateOpen;
          sub.subItems = null;
          items.push(sub);
          return sub.id;
        });
      }
      move(item.id, from, next);
      return { ...item };
    },
    finishItem: async (finished) => {
      const item = found(items, finished);
      if ((found(processes, item.process).next ?? []).length > 0)
        throw new Error("the item isn't at a final process");
      item.state = ItemState.StateDone;
      if (item.parent) join(item.parent);
      return { ...item };
    },
  };
}
