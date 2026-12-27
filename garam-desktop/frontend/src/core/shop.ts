import {
  MakerService,
  ShopService,
} from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import type * as account from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/account";

// The types of what the Store and the products answer are generated
// from the core's Go types (make -C garam-desktop gen); these are the
// page's names for them.
export type StoreProduct = account.StoreProduct;
export type Order = account.Order;
export type OrderDetail = Omit<
  account.OrderDetail,
  "steps" | "messages" | "files"
> & {
  steps: account.OrderStep[];
  messages: account.OrderMessage[];
  files: account.OrderFile[];
};
export type OrderFile = account.OrderFile;
export type FileUpload = account.FileUpload;
export type FileContent = account.FileContent;
export type OrderDraft = account.OrderDraft;
export type OrderingName = account.OrderingName;
export type MakerProduct = account.MakerProduct;
export type Board = Omit<account.Board, "processes" | "items"> & {
  processes: account.Process[];
  items: account.Item[];
};
export type Promotion = account.Promotion;

// An order with the steps and messages a Go slice may leave null.
const whole = (detail: account.OrderDetail) => ({
  ...detail,
  steps: detail.steps ?? [],
  messages: detail.messages ?? [],
  files: detail.files ?? [],
});

// What the page asks of the core about the Store and about an
// organization's products (ADR-0266, ADR-0267): garam keeps them, so
// each call is the signed-in account's.
export const shopCore = {
  // kind is empty for every kind.
  storeProducts: async (query: string, kind = "") =>
    (await ShopService.Products(query, kind)) ?? [],
  storeProduct: async (id: string) => await ShopService.Product(id),
  // A data: URL, empty where the product has no cover.
  storeCover: async (id: string) => await ShopService.Cover(id),
  // The names an order may be placed in besides the person's own.
  orderingNames: async () => (await ShopService.Names()) ?? [],
  placeStoreOrder: async (product: string, draft: OrderDraft) =>
    await ShopService.Place(product, draft),
  myOrders: async () => (await ShopService.Orders()) ?? [],
  myOrder: async (id: string) => whole(await ShopService.Order(id)),
  sayToMaker: async (id: string, body: string) => {
    await ShopService.Say(id, body);
  },
  askChanges: async (id: string, body: string) => {
    await ShopService.AskChanges(id, body);
  },
  withdrawOrder: async (id: string) => {
    await ShopService.Withdraw(id);
  },
  // A document attached to one of the person's orders, or a file the
  // maker handed over.
  myOrderFile: async (order: string, file: string) =>
    await ShopService.File(order, file),
  orgProducts: async (org: string) => (await MakerService.Products(org)) ?? [],
  productBoard: async (org: string, product: string) => {
    const board = await MakerService.Board(org, product);
    return {
      ...board,
      processes: board.processes ?? [],
      items: board.items ?? [],
    };
  },
  finishProductItem: async (org: string, item: string) => {
    await MakerService.Finish(org, item);
  },
  receivedOrders: async (org: string, product: string) =>
    (await MakerService.Orders(org, product)) ?? [],
  receivedOrder: async (org: string, id: string) =>
    whole(await MakerService.Order(org, id)),
  sayToOrderer: async (org: string, id: string, body: string) => {
    await MakerService.Say(org, id, body);
  },
  receivedOrderFile: async (org: string, order: string, file: string) =>
    await MakerService.File(org, order, file),
  addOrderResult: async (org: string, order: string, upload: FileUpload) =>
    await MakerService.AddResult(org, order, upload),
  removeOrderResult: async (org: string, order: string, file: string) => {
    await MakerService.RemoveResult(org, order, file);
  },
  promoteProduct: async (org: string, product: string, about: Promotion) =>
    await MakerService.Promote(org, product, about),
  publishProduct: async (org: string, product: string, shown: boolean) =>
    await MakerService.Publish(org, product, shown),
};
