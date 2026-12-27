import { forgetHeld, HeldFor } from "@garam/design/hooks/use-held";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { LanguageProvider } from "../i18n";
import type { Order, OrderDetail, StoreProduct } from "../core/shop";
import { Store, type StoreCore } from "./Store";
import { stubShop } from "../testing/stubShop";

// What a person does on the screen, as events.
const userEvent = {
  setup: () => ({
    click: async (element: Element) => {
      fireEvent.click(element);
    },
    type: async (element: Element, text: string) => {
      fireEvent.change(element, {
        target: { value: text.replace("{enter}", "") },
      });
      if (text.endsWith("{enter}")) fireEvent.submit(element.closest("form")!);
    },
    selectOptions: async (element: Element, value: string) => {
      fireEvent.change(element, { target: { value } });
    },
  }),
};

afterEach(() => {
  cleanup();
  localStorage.clear();
});

const mug: StoreProduct = {
  id: "p-1",
  org: "acme",
  orgName: "Acme",
  name: "Mug",
  title: "Hand-made mug",
  summary: "A mug for your desk",
  introduction: "Thrown and glazed by hand.",
  hasImage: false,
  kind: "other",
  durationHours: 0,
  chain: [],
  maker: null,
  createdAt: "2026-12-13T00:00:00Z",
};

const order = (over: Partial<Order> = {}): Order => ({
  id: "o-1",
  product: "p-1",
  productName: "Mug",
  maker: "acme",
  placedBy: "grn:root/iam/user/sam",
  for: "me",
  forSubject: "",
  title: "Two mugs",
  request: "Blue, please.",
  state: "delivered",
  result: "Shipped to you.",
  turn: "none",
  placedAt: "2026-12-13T00:00:00Z",
  deliveredAt: "2026-12-14T00:00:00Z",
  ...over,
});

const detail = (over: Partial<Order> = {}): OrderDetail => ({
  order: order(over),
  steps: [{ process: "Design", at: "2026-12-13T05:00:00Z" }],
  files: [],
  messages: [
    {
      id: "m-1",
      author: "grn:root/iam/user/sam",
      side: "orderer",
      kind: "change",
      body: "Make it green",
      at: "2026-12-14T01:00:00Z",
    },
  ],
});

function show(over: Partial<StoreCore> = {}) {
  const core = {
    ...stubShop,
    storeProducts: vi.fn(async () => [mug]),
    storeProduct: vi.fn(async () => mug),
    ...over,
  } as StoreCore;
  render(<Store core={core} />);
  return core;
}

// What was typed is drawn only once the form is subscribed to what it
// holds, and until then its button is off and a click on it does nothing.
const enabled = (name: string) =>
  waitFor(() =>
    expect(
      (screen.getByRole("button", { name }) as HTMLButtonElement).disabled,
    ).toBe(false),
  );

test("shows each published product as a card and searches", async () => {
  const user = userEvent.setup();
  const core = show();

  const card = await screen.findByRole("button", { name: /Hand-made mug/ });
  expect(card.textContent).toContain("by Acme");
  await user.type(
    screen.getByRole("searchbox", { name: "Search products or organizations" }),
    "mug{enter}",
  );

  await waitFor(() =>
    expect(core.storeProducts).toHaveBeenLastCalledWith("mug", ""),
  );
});

test("says when no product is found", async () => {
  show({ storeProducts: async () => [] });

  expect(await screen.findByText("No product found.")).toBeTruthy();
});

test("orders as an organization the person may order for", async () => {
  const user = userEvent.setup();
  const placed = vi.fn(async () => order({ state: "open" }));
  show({
    orderingNames: async () => [
      { kind: "organization", subject: "acme", name: "Acme" },
      { kind: "bot", subject: "grn:root/iam/org/acme/bot/desk", name: "Desk" },
    ],
    placeStoreOrder: placed,
    myOrder: async () => detail({ state: "open" }),
  });

  await user.click(
    await screen.findByRole("button", { name: /Hand-made mug/ }),
  );
  expect(await screen.findByText("Thrown and glazed by hand.")).toBeTruthy();
  expect(
    screen.getByText("Free for now, no payment in this version"),
  ).toBeTruthy();
  await user.type(screen.getByLabelText("Title"), "Two mugs");
  expect(screen.getAllByRole("radio").map((chip) => chip.textContent)).toEqual([
    "You",
    "Acme (organization)",
    "Desk (bot)",
  ]);
  expect(
    screen.getByRole("radio", { name: "You" }).getAttribute("aria-checked"),
  ).toBe("true");
  await user.click(screen.getByRole("radio", { name: "Acme (organization)" }));
  // A click that lands before the form is subscribed to what it holds is
  // drawn only once it is.
  await waitFor(() =>
    expect(
      screen
        .getByRole("radio", { name: "Acme (organization)" })
        .getAttribute("aria-checked"),
    ).toBe("true"),
  );
  await user.click(screen.getByRole("button", { name: "Send order" }));

  await waitFor(() =>
    expect(placed).toHaveBeenCalledWith("p-1", {
      title: "Two mugs",
      request: "",
      for: "organization",
      subject: "acme",
      files: [],
    }),
  );
  expect(await screen.findByRole("heading", { name: "Two mugs" })).toBeTruthy();
});

test("orders in the person's own name without a subject", async () => {
  const user = userEvent.setup();
  const placed = vi.fn(async () => order({ state: "open" }));
  show({ placeStoreOrder: placed, myOrder: async () => detail() });

  await user.click(
    await screen.findByRole("button", { name: /Hand-made mug/ }),
  );
  await user.type(await screen.findByLabelText("Title"), "One mug");
  await enabled("Send order");
  await user.click(screen.getByRole("button", { name: "Send order" }));

  await waitFor(() =>
    expect(placed).toHaveBeenCalledWith("p-1", {
      title: "One mug",
      request: "",
      for: "me",
      subject: "",
      files: [],
    }),
  );
});

test("says when the other names could not be read and still orders as the person", async () => {
  const user = userEvent.setup();
  show({
    orderingNames: async () => {
      throw new Error("the platform is unreachable");
    },
  });

  await user.click(
    await screen.findByRole("button", { name: /Hand-made mug/ }),
  );

  expect((await screen.findByRole("alert")).textContent).toContain(
    "Couldn’t read the other names you may order in: the platform is unreachable",
  );
  expect(screen.getAllByRole("radio")).toHaveLength(1);
  expect(
    (screen.getByRole("button", { name: "Send order" }) as HTMLButtonElement)
      .disabled,
  ).toBe(true);
});

test("says why an order was not sent and keeps the form", async () => {
  const user = userEvent.setup();
  show({
    placeStoreOrder: async () => {
      throw new Error("not allowed");
    },
  });

  await user.click(
    await screen.findByRole("button", { name: /Hand-made mug/ }),
  );
  await user.type(await screen.findByLabelText("Title"), "One mug");
  await enabled("Send order");
  await user.click(screen.getByRole("button", { name: "Send order" }));

  expect((await screen.findByRole("alert")).textContent).toContain(
    "Couldn’t send the order",
  );
  expect((screen.getByLabelText("Title") as HTMLInputElement).value).toBe(
    "One mug",
  );
});

test("lists the person's orders with their state in the column", async () => {
  show({ myOrders: async () => [order()] });

  const list = await screen.findByRole("list", { name: "Your orders" });
  expect(within(list).getByText("Two mugs")).toBeTruthy();
  expect(within(list).getByText("Delivered")).toBeTruthy();
});

test("reads a delivered order: steps, result, conversation, and asks for changes", async () => {
  const user = userEvent.setup();
  const asked = vi.fn(async () => {});
  show({
    myOrders: async () => [order()],
    myOrder: async () => detail(),
    askChanges: asked,
  });

  await user.click(await screen.findByText("Two mugs"));

  expect(await screen.findByText("Shipped to you.")).toBeTruthy();
  expect(screen.getByText(/Design/)).toBeTruthy();
  expect(screen.getByText("Make it green")).toBeTruthy();
  expect(screen.getByText(/Asked for changes/)).toBeTruthy();
  // A delivered order cannot be withdrawn.
  expect(screen.queryByRole("button", { name: "Withdraw" })).toBeNull();
  await user.click(screen.getByRole("button", { name: "Ask for changes" }));
  await user.type(
    await screen.findByLabelText("What should change?"),
    "Greener",
  );
  await enabled("Ask for changes");
  await user.click(screen.getByRole("button", { name: "Ask for changes" }));
  await waitFor(() => expect(asked).toHaveBeenCalledWith("o-1", "Greener"));
});

test("writes to the maker and withdraws an open order after asking", async () => {
  const user = userEvent.setup();
  const said = vi.fn(async () => {});
  const withdrawn = vi.fn(async () => {});
  show({
    myOrders: async () => [order({ state: "open" })],
    myOrder: async () =>
      detail({ state: "open", deliveredAt: null, result: "" }),
    sayToMaker: said,
    withdrawOrder: withdrawn,
  });

  await user.click(await screen.findByText("Two mugs"));
  await user.click(await screen.findByRole("button", { name: "Message acme" }));
  await user.type(screen.getByLabelText("Message acme"), "Hello");
  await user.click(screen.getByRole("button", { name: "Send" }));
  await waitFor(() => expect(said).toHaveBeenCalledWith("o-1", "Hello"));

  await user.click(await screen.findByRole("button", { name: "Withdraw" }));
  const sure = screen.getByRole("group", { name: "Withdraw this order?" });
  await user.click(within(sure).getByRole("button", { name: "Withdraw" }));
  await waitFor(() => expect(withdrawn).toHaveBeenCalledWith("o-1"));
});

test("asks nothing about withdrawing as the order is come back to", async () => {
  const core = {
    ...stubShop,
    myOrders: async () => [order({ state: "open" })],
    myOrder: async () =>
      detail({ state: "open", deliveredAt: null, result: "" }),
  } as StoreCore;
  const screenOf = (
    <HeldFor account="sam">
      <Store core={core} />
    </HeldFor>
  );
  const first = render(screenOf);
  fireEvent.click(await screen.findByText("Two mugs"));
  fireEvent.click(await screen.findByRole("button", { name: "Withdraw" }));
  first.unmount();

  render(screenOf);
  await screen.findByRole("button", { name: "Withdraw" });
  expect(screen.queryByRole("group")).toBeNull();
  forgetHeld();
});

test("asks about withdrawing only the order it was asked on", async () => {
  show({
    myOrders: async () => [
      order({ state: "open" }),
      order({ id: "o-2", title: "A bowl", state: "open" }),
    ],
    myOrder: async (id) =>
      detail({
        id,
        title: id === "o-1" ? "Two mugs" : "A bowl",
        state: "open",
        deliveredAt: null,
        result: "",
      }),
  });
  fireEvent.click(await screen.findByText("Two mugs"));
  fireEvent.click(await screen.findByRole("button", { name: "Withdraw" }));

  fireEvent.click(screen.getByText("A bowl"));

  await screen.findByRole("heading", { name: "A bowl" });
  expect(screen.queryByRole("group")).toBeNull();
});

test("offers nothing on a withdrawn order", async () => {
  const user = userEvent.setup();
  show({
    myOrders: async () => [order({ state: "withdrawn" })],
    myOrder: async () => detail({ state: "withdrawn" }),
  });

  await user.click(await screen.findByText("Two mugs"));

  expect(await screen.findByText("Make it green")).toBeTruthy();
  expect(screen.queryByRole("button", { name: /Message/ })).toBeNull();
  expect(screen.queryByRole("button", { name: "Withdraw" })).toBeNull();
});

test("the Store is in Korean", async () => {
  localStorage.setItem("garam-desktop:language", "ko");
  render(
    <LanguageProvider
      core={{ language: async () => "ko", setLanguage: async () => "ko" }}
    >
      <Store
        core={
          {
            ...stubShop,
            storeProducts: async () => [mug],
          } as StoreCore
        }
      />
    </LanguageProvider>,
  );

  expect(await screen.findByRole("heading", { name: "스토어" })).toBeTruthy();
  expect(await screen.findByText("Acme 제작")).toBeTruthy();
  expect(await screen.findByText("아직 주문이 없습니다.")).toBeTruthy();
});

test("asks the Store for the kind a chip names", async () => {
  const user = userEvent.setup();
  const core = show({ storeProducts: vi.fn(async () => [mug]) });
  await screen.findByRole("button", { name: /Hand-made mug/ });

  await user.click(screen.getByRole("radio", { name: "Design" }));

  await waitFor(() =>
    expect(core.storeProducts).toHaveBeenLastCalledWith("", "design"),
  );
});

test("shows how a product is made, how long it takes and who makes it", async () => {
  const user = userEvent.setup();
  show({
    storeProduct: async () => ({
      ...mug,
      durationHours: 48,
      chain: [
        { id: "a", name: "Sketch", next: ["b"] },
        { id: "b", name: "Glaze", next: [] },
      ],
      maker: { products: 3, people: 4, bots: 2 },
    }),
  });

  await user.click(
    await screen.findByRole("button", { name: /Hand-made mug/ }),
  );

  expect(await screen.findByText("How it’s made")).toBeTruthy();
  expect(screen.getByText("Sketch")).toBeTruthy();
  expect(screen.getByText(/Glaze/)).toBeTruthy();
  expect(screen.getByText("Usually 2 days")).toBeTruthy();
  expect(screen.getByText("3 products, 4 people, 2 bots")).toBeTruthy();
});

test("sends the documents attached to an order", async () => {
  const user = userEvent.setup();
  const placed = vi.fn(async () => order({ state: "open" }));
  show({ placeStoreOrder: placed, myOrder: async () => detail() });

  await user.click(
    await screen.findByRole("button", { name: /Hand-made mug/ }),
  );
  await user.type(await screen.findByLabelText("Title"), "One mug");
  fireEvent.change(screen.getByLabelText(/Attach documents/), {
    target: {
      files: [new File(["hello"], "brief.txt", { type: "text/plain" })],
    },
  });
  await user.click(screen.getByRole("button", { name: "Send order" }));

  await waitFor(() =>
    expect(placed).toHaveBeenCalledWith("p-1", {
      title: "One mug",
      request: "",
      for: "me",
      subject: "",
      files: [{ name: "brief.txt", data: btoa("hello") }],
    }),
  );
});
