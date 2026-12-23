import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { forgetHeld, HeldFor, useHeld } from "@garam/design/hooks/use-held";
import { stubLocalStorage } from "@garam/design/testing/storage";

import { App } from "./App";
import { dropCowork } from "./Cowork";
import { NodeType } from "./coworkCore";
import { spaceMenu, toMenu, toPeople } from "./shellTesting";
import { stubCore } from "./stubCore";
import { coworkNode, fakeCowork } from "./stubCowork";
import { organizationsOf } from "./stubOrganization";
import { stubShop } from "./stubShop";

stubLocalStorage();

afterEach(() => {
  cleanup();
  forgetHeld();
  localStorage.clear();
});

const sam = {
  id: "u1",
  name: "Sam",
  since: "2026-12-01T00:00:00Z",
  role: "owner",
  you: false,
};

async function show(over: Parameters<typeof stubCore>[0] = {}) {
  render(
    <App
      core={stubCore({
        ...organizationsOf([{ id: "o1", name: "Acme" }], "o1"),
        ...over,
      })}
    />,
  );
  await screen.findByRole("button", { name: "Account" });
  await act(async () => {});
}

// Goes to another menu and back to `menu`.
function leaveAndReturn(menu: string) {
  toMenu("My bots");
  toMenu(menu);
}

test("a Cowork document is the one shown as the menu is left and come back to", async () => {
  await show({
    coworkSpace: () =>
      fakeCowork([
        coworkNode("Roadmap", NodeType.NodePage),
        coworkNode("Notes", NodeType.NodePage),
      ]),
  });
  toMenu("Cowork");
  const notes = () =>
    within(spaceMenu()).findByRole("treeitem", { name: /^Notes/ });
  fireEvent.click(await notes());
  await screen.findByRole("textbox", { name: "Title" });

  leaveAndReturn("Cowork");

  expect((await notes()).getAttribute("aria-current")).toBe("page");
  expect(
    (await screen.findByRole("textbox", { name: "Title" })).textContent,
  ).toBe("Notes");
});

test("what was typed to find a team is there as Teams is come back to", async () => {
  await show({
    teams: async () =>
      Array.from({ length: 11 }, (_, i) => ({
        id: `dev${i}`,
        grn: `team/dev${i}`,
        name: `dev${i}`,
        parent: "",
        about: "",
        contact: "",
      })),
    teamMembers: async () => [],
  });
  toMenu("Teams");
  fireEvent.mouseDown(await screen.findByRole("tab", { name: "List" }), {
    button: 0,
  });
  fireEvent.change(await screen.findByLabelText("Find a team"), {
    target: { value: "de" },
  });

  leaveAndReturn("Teams");

  expect(
    ((await screen.findByLabelText("Find a team")) as HTMLInputElement).value,
  ).toBe("de");
});

test("the filter chosen among the people stays as Teams is come back to", async () => {
  await show({ members: async () => [sam] });
  toMenu("Teams");
  await toPeople("Sam");
  const bots = () =>
    within(screen.getByRole("group", { name: "People and bots" })).getByRole(
      "button",
      {
        name: "Bots",
      },
    );
  await screen.findByRole("group", { name: "People and bots" });
  fireEvent.click(bots());

  leaveAndReturn("Teams");

  await screen.findByRole("group", { name: "People and bots" });
  expect(bots().getAttribute("aria-pressed")).toBe("true");
});

// The Store with one product, open at its order form, which is written
// in.
async function writeOrder(over: Parameters<typeof stubCore>[0] = {}) {
  const mug = {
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
  await show({
    ...stubShop,
    storeProducts: vi.fn(async () => [mug]),
    storeProduct: vi.fn(async () => mug),
    ...over,
  });
  fireEvent.click(screen.getByRole("button", { name: "Store" }));
  fireEvent.click(await screen.findByRole("button", { name: /Hand-made mug/ }));
  fireEvent.change(await screen.findByRole("textbox", { name: "Title" }), {
    target: { value: "Two mugs" },
  });
  // Typed before the form is subscribed to what it holds, it is drawn
  // only once it is, and until then the order cannot be sent.
  await vi.waitFor(() => expect(button("Send order").disabled).toBe(false));
}

async function leaveAndReturnToStore() {
  toMenu("My bots");
  fireEvent.click(screen.getByRole("button", { name: "Store" }));
  await screen.findByRole("textbox", { name: "Title" });
}

const orderTitle = () =>
  screen.getByRole<HTMLInputElement>("textbox", { name: "Title" }).value;

const button = (name: string) =>
  screen.getByRole<HTMLButtonElement>("button", { name });

test("an order being written in the Store is there as the Store is come back to", async () => {
  await writeOrder();

  await leaveAndReturnToStore();

  expect(orderTitle()).toBe("Two mugs");
});

test("a file chosen for an order is not sent once its box no longer shows it", async () => {
  const place = vi.fn(stubShop.placeStoreOrder);
  await writeOrder({ placeStoreOrder: place });
  fireEvent.change(document.querySelector('input[type="file"]')!, {
    target: { files: [new File(["x"], "plan.txt")] },
  });

  await leaveAndReturnToStore();
  fireEvent.click(button("Send order"));

  await vi.waitFor(() => expect(place).toHaveBeenCalled());
  expect(place.mock.calls[0]?.[1].files).toEqual([]);
});

test("an order on its way is not sent twice, and keeps its words if it fails", async () => {
  let fail: (error: Error) => void = () => {};
  const place = vi.fn(
    () =>
      new Promise<never>((_, reject) => {
        fail = reject;
      }),
  );
  const orders = vi.fn(stubShop.myOrders);
  await writeOrder({ placeStoreOrder: place, myOrders: orders });
  fireEvent.click(button("Send order"));

  // The files are read first, so the order goes out a moment after.
  await vi.waitFor(() => expect(place).toHaveBeenCalled());

  await leaveAndReturnToStore();
  expect(button("Sending…").disabled).toBe(true);
  orders.mockClear();

  await act(async () => fail(new Error("no room")));
  expect(screen.getByRole("alert").textContent).toContain("no room");
  expect(orderTitle()).toBe("Two mugs");
  expect(button("Send order").disabled).toBe(false);
  expect(place).toHaveBeenCalledTimes(1);
  // It may have been placed all the same, so the list is read again.
  expect(orders).toHaveBeenCalled();
});

test("an order placed while the Store was left is no longer being written", async () => {
  let placed: () => void = () => {};
  const place = vi.fn(
    (...order: Parameters<typeof stubShop.placeStoreOrder>) =>
      new Promise<Awaited<ReturnType<typeof stubShop.placeStoreOrder>>>(
        (resolve) => {
          placed = () => resolve(stubShop.placeStoreOrder(...order));
        },
      ),
  );
  await writeOrder({ placeStoreOrder: place });
  fireEvent.click(button("Send order"));
  await vi.waitFor(() => expect(place).toHaveBeenCalled());
  await leaveAndReturnToStore();

  await act(async () => placed());

  fireEvent.click(await screen.findByRole("button", { name: "Browse" }));
  fireEvent.click(await screen.findByRole("button", { name: /Hand-made mug/ }));
  await screen.findByRole("textbox", { name: "Title" });
  expect(orderTitle()).toBe("");
});

test("an order that lands late takes nobody from what they went on to", async () => {
  let placed: () => void = () => {};
  const place = vi.fn(
    (...order: Parameters<typeof stubShop.placeStoreOrder>) =>
      new Promise<Awaited<ReturnType<typeof stubShop.placeStoreOrder>>>(
        (resolve) => {
          placed = () => resolve(stubShop.placeStoreOrder(...order));
        },
      ),
  );
  await writeOrder({ placeStoreOrder: place });
  fireEvent.click(button("Send order"));
  await vi.waitFor(() => expect(place).toHaveBeenCalled());
  fireEvent.click(button("Browse"));

  await act(async () => placed());

  expect(button("Browse").getAttribute("aria-current")).toBe("true");
  expect(screen.getByRole("button", { name: /Hand-made mug/ })).toBeDefined();
});

test("a Cowork page that is gone on coming back gives way to Cowork's home", async () => {
  const space = fakeCowork([coworkNode("Notes", NodeType.NodePage)]);
  await show({ coworkSpace: () => space });
  toMenu("Cowork");
  fireEvent.click(
    await within(spaceMenu()).findByRole("treeitem", { name: /^Notes/ }),
  );
  await screen.findByRole("textbox", { name: "Title" });
  toMenu("My bots");
  space.pages.get = async () => {
    throw Object.assign(new Error("gone"), { status: 404 });
  };

  toMenu("Cowork");

  await vi.waitFor(() => {
    const notes = within(spaceMenu()).getByRole("treeitem", { name: /^Notes/ });
    expect(notes.getAttribute("aria-current")).toBeNull();
    expect(screen.queryByRole("textbox", { name: "Title" })).toBeNull();
    expect(screen.queryByRole("alert")).toBeNull();
  });
});

test("leaving the account drops what the screens hold", () => {
  function Box() {
    const [text, setText] = useHeld({ org: "o1", screen: "box" }, "");
    return <input value={text} onChange={(e) => setText(e.target.value)} />;
  }
  render(
    <HeldFor account="sam">
      <Box />
    </HeldFor>,
  );
  const box = () => screen.getByRole<HTMLInputElement>("textbox");
  fireEvent.change(box(), { target: { value: "half a line" } });

  act(() => dropCowork({ coworkSpace: () => fakeCowork([]) }));

  expect(box().value).toBe("");
});
