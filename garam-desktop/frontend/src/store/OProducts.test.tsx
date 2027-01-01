import { forgetHeld, HeldFor } from "@garam/design/hooks/use-held";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { LanguageProvider } from "../i18n";
import { OProducts, type OProductsCore } from "./OProducts";
import type { Board, MakerProduct, Order, OrderDetail } from "../core/shop";
import { stubShop } from "../testing/stubShop";

afterEach(() => {
  cleanup();
  localStorage.clear();
});

const product = (over: Partial<MakerProduct> = {}): MakerProduct => ({
  id: "p-1",
  org: "acme",
  name: "Mug",
  manager: "grn:root/iam/user/sam",
  promotion: {
    title: "Hand-made mug",
    summary: "A mug",
    introduction: "By hand.",
    hasImage: false,
    kind: "other",
    durationHours: 0,
  },
  published: false,
  processes: 2,
  openItems: 1,
  createdAt: "2026-12-13T00:00:00Z",
  ...over,
});

const board = (): Board => ({
  product: product(),
  processes: [
    {
      id: "pr-1",
      name: "Design",
      owner: "grn:root/iam/user/sam",
      next: ["pr-2"],
    },
    { id: "pr-2", name: "Ship", owner: "grn:root/iam/user/mina", next: [] },
  ],
  items: [
    {
      id: "i-1",
      process: "pr-1",
      title: "Sketch the handle",
      content: "",
      state: "open",
      changedAt: "2026-12-13T00:00:00Z",
    },
    {
      id: "i-2",
      process: "pr-2",
      title: "Box it",
      content: "",
      state: "done",
      changedAt: "2026-12-13T00:00:00Z",
    },
  ],
});

const order: Order = {
  id: "o-1",
  product: "p-1",
  productName: "Mug",
  maker: "acme",
  placedBy: "grn:root/iam/user/kim",
  for: "me",
  forSubject: "",
  title: "Two mugs",
  request: "Blue, please.",
  state: "open",
  result: "",
  turn: "maker",
  placedAt: "2026-12-13T00:00:00Z",
  deliveredAt: null,
};

const detail: OrderDetail = {
  order,
  steps: [],
  files: [],
  messages: [
    {
      id: "m-1",
      author: "grn:root/iam/user/kim",
      side: "orderer",
      kind: "message",
      body: "When?",
      at: "2026-12-13T01:00:00Z",
    },
  ],
};

function show(over: Partial<OProductsCore> = {}) {
  const core = {
    ...stubShop,
    orgProducts: vi.fn(async () => [product()]),
    productBoard: vi.fn(async () => board()),
    ...over,
  } as OProductsCore;
  render(<OProducts core={core} org="acme" />);
  return core;
}

test("shows the work board: each process with its items and who leads it", async () => {
  show();

  expect(await screen.findByText("Design")).toBeTruthy();
  expect(screen.getByText("Led by sam")).toBeTruthy();
  expect(screen.getByText("Led by mina")).toBeTruthy();
  expect(screen.getByText("Sketch the handle")).toBeTruthy();
  expect(screen.getByText("Not in the Store")).toBeTruthy();
  expect(screen.getByText("1 open")).toBeTruthy();
  // Only what is not done can be marked done.
  expect(
    screen.getByRole("button", { name: "Mark done: Sketch the handle" }),
  ).toBeTruthy();
  expect(
    screen.queryByRole("button", { name: "Mark done: Box it" }),
  ).toBeNull();
});

test("finishes an item and reads the board again", async () => {
  const finished = vi.fn(async () => {});
  const core = show({ finishProductItem: finished });

  fireEvent.click(
    await screen.findByRole("button", { name: "Mark done: Sketch the handle" }),
  );

  await waitFor(() => expect(finished).toHaveBeenCalledWith("acme", "i-1"));
  await waitFor(() => expect(core.productBoard).toHaveBeenCalledTimes(2));
});

test("says when the organization has no product", async () => {
  show({ orgProducts: async () => [] });

  expect(
    await screen.findByText("This organization has no product yet."),
  ).toBeTruthy();
});

test("says a refused read in words", async () => {
  show({
    orgProducts: async () => {
      throw new Error("not a member");
    },
  });

  expect((await screen.findByRole("alert")).textContent).toContain(
    "Couldn’t read the products",
  );
});

test("lists the received orders and writes to the orderer", async () => {
  const said = vi.fn(async () => {});
  show({
    receivedOrders: async () => [order],
    receivedOrder: async () => detail,
    sayToOrderer: said,
  });

  fireEvent.click(await screen.findByRole("tab", { name: "Orders" }));
  fireEvent.click(await screen.findByText("Two mugs"));
  expect(await screen.findByText("When?")).toBeTruthy();
  fireEvent.change(screen.getByLabelText("Reply to the orderer"), {
    target: { value: "Friday" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Send" }));

  await waitFor(() =>
    expect(said).toHaveBeenCalledWith("acme", "o-1", "Friday"),
  );
});

test("hands a result file over, reads the order again and takes a file back", async () => {
  const handed = vi.fn(
    async (_org: string, _order: string, up: { name: string }) => ({
      id: "f-9",
      name: up.name,
      mediaType: "image/png",
      size: 3,
      role: "result",
      createdAt: "2026-12-13T02:00:00Z",
    }),
  );
  const taken = vi.fn(async () => {});
  const withResult = {
    ...detail,
    files: [
      {
        id: "f-1",
        name: "brief.txt",
        mediaType: "text/plain",
        size: 5,
        role: "attachment",
        createdAt: "2026-12-13T00:30:00Z",
      },
      {
        id: "f-8",
        name: "mug.png",
        mediaType: "image/png",
        size: 3,
        role: "result",
        createdAt: "2026-12-13T01:30:00Z",
      },
    ],
  };
  show({
    receivedOrders: async () => [order],
    receivedOrder: async () => withResult,
    addOrderResult: handed,
    removeOrderResult: taken,
  });

  fireEvent.click(await screen.findByRole("tab", { name: "Orders" }));
  fireEvent.click(await screen.findByText("Two mugs"));
  expect(await screen.findByText("Your turn")).toBeTruthy();
  expect(screen.getByText("Documents attached")).toBeTruthy();
  fireEvent.change(screen.getByLabelText("Hand a file over"), {
    target: { files: [new File(["abc"], "new.png", { type: "image/png" })] },
  });
  fireEvent.click(screen.getByRole("button", { name: "Hand over" }));
  await waitFor(() =>
    expect(handed).toHaveBeenCalledWith("acme", "o-1", {
      name: "new.png",
      data: btoa("abc"),
    }),
  );
  fireEvent.click(screen.getByRole("button", { name: "Take back mug.png" }));
  await waitFor(() => expect(taken).toHaveBeenCalledWith("acme", "o-1", "f-8"));
});

test("says when no order was received", async () => {
  show();

  fireEvent.click(await screen.findByRole("tab", { name: "Orders" }));

  expect(await screen.findByText("No order received yet.")).toBeTruthy();
});

test("saves what the Store shows and switches it on", async () => {
  // What garam holds, which a read after a save answers.
  let kept = product();
  const promoted = vi.fn(async (_org: string, _id: string, about) => {
    kept = { ...kept, promotion: about };
    return kept;
  });
  const published = vi.fn(async () => {
    kept = { ...kept, published: true };
    return kept;
  });
  show({
    orgProducts: async () => [kept],
    promoteProduct: promoted,
    publishProduct: published,
  });

  fireEvent.click(await screen.findByRole("tab", { name: "About" }));
  fireEvent.change(screen.getByLabelText("Short intro"), {
    target: { value: "A better mug" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Save" }));
  await waitFor(() =>
    expect(promoted).toHaveBeenCalledWith("acme", "p-1", {
      title: "Hand-made mug",
      summary: "A better mug",
      introduction: "By hand.",
      hasImage: false,
      kind: "other",
      durationHours: 0,
    }),
  );
  expect(await screen.findByText("Saved.")).toBeTruthy();

  fireEvent.click(screen.getByRole("button", { name: "Show in the Store" }));
  await waitFor(() =>
    expect(published).toHaveBeenCalledWith("acme", "p-1", true),
  );
  expect(await screen.findByText("In the Store")).toBeTruthy();
});

test("counts a field put back as it was as not changed", async () => {
  let kept = product();
  const core = {
    ...stubShop,
    orgProducts: async () => [kept],
    productBoard: async () => board(),
  } as OProductsCore;
  const screenOf = (
    <HeldFor account="sam">
      <OProducts core={core} org="acme" />
    </HeldFor>
  );
  const first = render(screenOf);
  fireEvent.click(await screen.findByRole("tab", { name: "About" }));
  for (const value of ["A better mug", "A mug"])
    fireEvent.change(screen.getByLabelText("Short intro"), {
      target: { value },
    });
  first.unmount();
  kept = product({
    promotion: { ...kept.promotion, summary: "Said elsewhere" },
  });

  render(screenOf);
  const summary = await screen.findByLabelText<HTMLInputElement>("Short intro");
  expect(summary.value).toBe("Said elsewhere");
  forgetHeld();
});

test("says what the platform refused when showing the product", async () => {
  show({
    publishProduct: async () => {
      throw new Error("a process is needed");
    },
  });

  fireEvent.click(await screen.findByRole("tab", { name: "About" }));
  fireEvent.click(screen.getByRole("button", { name: "Show in the Store" }));

  expect((await screen.findByRole("alert")).textContent).toContain(
    "a process is needed",
  );
});

test("the products are in Korean", async () => {
  localStorage.setItem("garam-desktop:language", "ko");
  render(
    <LanguageProvider
      core={{ language: async () => "ko", setLanguage: async () => "ko" }}
    >
      <OProducts
        core={
          {
            ...stubShop,
            orgProducts: async () => [product()],
            productBoard: async () => board(),
          } as OProductsCore
        }
        org="acme"
      />
    </LanguageProvider>,
  );

  expect(await screen.findByRole("heading", { name: "제품" })).toBeTruthy();
  expect(await screen.findByText("스토어에 비공개")).toBeTruthy();
  expect(screen.getByRole("tab", { name: "작업 보드" })).toBeTruthy();
});

test("draws the products read before while it reads them again", async () => {
  let answer = async () => [product()];
  const core = {
    ...stubShop,
    orgProducts: () => answer(),
    productBoard: async () => board(),
  } as OProductsCore;
  const screenOf = (
    <HeldFor account="sam">
      <OProducts core={core} org="acme" />
    </HeldFor>
  );
  const first = render(screenOf);
  await screen.findByRole("list", { name: "Products" });
  first.unmount();
  answer = () => new Promise(() => {});

  render(screenOf);
  expect(screen.getByRole("button", { name: product().name })).toBeTruthy();
  forgetHeld();
});
