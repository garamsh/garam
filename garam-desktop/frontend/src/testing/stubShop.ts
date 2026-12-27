import type { Core } from "../core/place";

// A Store with no product, no order and no organization product, for a
// test to override.
export const stubShop: Pick<
  Core,
  | "storeProducts"
  | "storeProduct"
  | "storeCover"
  | "orderingNames"
  | "placeStoreOrder"
  | "myOrders"
  | "myOrder"
  | "sayToMaker"
  | "askChanges"
  | "withdrawOrder"
  | "orgProducts"
  | "productBoard"
  | "finishProductItem"
  | "receivedOrders"
  | "receivedOrder"
  | "sayToOrderer"
  | "promoteProduct"
  | "publishProduct"
  | "myOrderFile"
  | "receivedOrderFile"
  | "addOrderResult"
  | "removeOrderResult"
> = {
  storeProducts: async () => [],
  storeProduct: async (id) => ({
    id,
    org: "",
    orgName: "",
    name: "",
    title: "",
    summary: "",
    introduction: "",
    hasImage: false,
    kind: "other",
    durationHours: 0,
    chain: [],
    maker: null,
    createdAt: "2026-12-13T00:00:00Z",
  }),
  storeCover: async () => "",
  orderingNames: async () => [],
  placeStoreOrder: async (product, draft) => ({
    id: "o-1",
    product,
    productName: "",
    maker: "",
    placedBy: "",
    for: draft.for,
    forSubject: draft.subject,
    title: draft.title,
    request: draft.request,
    state: "open",
    result: "",
    turn: "maker",
    placedAt: "2026-12-13T00:00:00Z",
    deliveredAt: null,
  }),
  myOrders: async () => [],
  myOrder: async (id) => ({
    order: {
      id,
      product: "",
      productName: "",
      maker: "",
      placedBy: "",
      for: "me",
      forSubject: "",
      title: "",
      request: "",
      state: "open",
      result: "",
      turn: "maker",
      placedAt: "2026-12-13T00:00:00Z",
      deliveredAt: null,
    },
    steps: [],
    messages: [],
    files: [],
  }),
  sayToMaker: async () => {},
  askChanges: async () => {},
  withdrawOrder: async () => {},
  orgProducts: async () => [],
  productBoard: async (_org, product) => ({
    product: {
      id: product,
      org: "",
      name: "",
      manager: "",
      promotion: {
        title: "",
        summary: "",
        introduction: "",
        hasImage: false,
        kind: "other",
        durationHours: 0,
      },
      published: false,
      processes: 0,
      openItems: 0,
      createdAt: "2026-12-13T00:00:00Z",
    },
    processes: [],
    items: [],
  }),
  finishProductItem: async () => {},
  receivedOrders: async () => [],
  receivedOrder: async (_org, id) => ({
    order: {
      id,
      product: "",
      productName: "",
      maker: "",
      placedBy: "",
      for: "me",
      forSubject: "",
      title: "",
      request: "",
      state: "open",
      result: "",
      turn: "maker",
      placedAt: "2026-12-13T00:00:00Z",
      deliveredAt: null,
    },
    steps: [],
    messages: [],
    files: [],
  }),
  sayToOrderer: async () => {},
  myOrderFile: async () => ({ mediaType: "", data: "" }),
  receivedOrderFile: async () => ({ mediaType: "", data: "" }),
  addOrderResult: async (_org, _order, upload) => ({
    id: "f-1",
    name: upload.name,
    mediaType: "",
    size: 0,
    role: "result",
    createdAt: "2026-12-13T00:00:00Z",
  }),
  removeOrderResult: async () => {},
  promoteProduct: async (org, product, about) => ({
    id: product,
    org,
    name: "",
    manager: "",
    promotion: about,
    published: false,
    processes: 0,
    openItems: 0,
    createdAt: "2026-12-13T00:00:00Z",
  }),
  publishProduct: async (org, product, shown) => ({
    id: product,
    org,
    name: "",
    manager: "",
    promotion: {
      title: "",
      summary: "",
      introduction: "",
      hasImage: false,
      kind: "other",
      durationHours: 0,
    },
    published: shown,
    processes: 0,
    openItems: 0,
    createdAt: "2026-12-13T00:00:00Z",
  }),
};
