import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { type HubCore, ItemState, Kind, type Participant } from "./hub";
import { Products } from "./Products";
import { productHub, stubHub } from "./stubHub";
import { stubOrganization } from "./stubOrganization";
import { stubRegisteredBots } from "./stubRegisteredBots";

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

const who = (id: string, kind: Participant["kind"], name: string) => ({
  id,
  kind,
  name,
  role: "",
  look: "",
});

const PEOPLE = [
  who("owner", Kind.KindPerson, "Sam"),
  who("ada", Kind.KindBot, "Ada"),
];

const choose = (name: RegExp, value: string) =>
  fireEvent.change(screen.getByRole("combobox", { name }), {
    target: { value },
  });

const type = (name: string, value: string) =>
  fireEvent.change(screen.getByRole("textbox", { name }), {
    target: { value },
  });

const click = async (name: string | RegExp) =>
  fireEvent.click(await screen.findByRole("button", { name }));

// Adds a process from the product's page, after the ones named next.
async function addProcess(name: string, next: string[] = []) {
  await click("Add process");
  type("Name", name);
  choose(/^Owner/, "owner");
  next.forEach((one) =>
    fireEvent.click(screen.getByRole("checkbox", { name: one })),
  );
  await click("Add process");
  await screen.findByRole("region", { name });
}

test("refuses a product without a manager before asking the core", async () => {
  const createProduct = vi.fn(stubHub.createProduct);
  render(
    <Products
      org="acme"
      core={{
        ...stubHub,
        ...stubOrganization,
        ...stubRegisteredBots,
        participants: async () => PEOPLE,
        createProduct,
      }}
    />,
  );

  await click("New product");
  type("Name", "Website");
  await click("Create product");

  expect((await screen.findByRole("alert")).textContent).toBe(
    "Choose who manages the product.",
  );
  expect(createProduct).not.toHaveBeenCalled();
});

test("shows lists the core answers as null as empty", async () => {
  render(
    <Products
      org="acme"
      core={{
        ...stubHub,
        ...stubOrganization,
        ...stubRegisteredBots,
        participants: async () => PEOPLE,
        products: async () => [
          {
            id: "p1",
            name: "Website",
            manager: "ada",
            organization: "acme",
            promotion: { title: "", summary: "", introduction: "", image: "" },
            published: false,
          },
        ],
        product: async () => ({
          product: {
            id: "p1",
            name: "Website",
            manager: "ada",
            organization: "acme",
            promotion: { title: "", summary: "", introduction: "", image: "" },
            published: false,
          },
          processes: [
            {
              id: "s1",
              product: "p1",
              name: "Draft",
              owner: "ada",
              next: null,
            },
          ],
        }),
        items: async () => [
          {
            id: "i1",
            product: "p1",
            process: "s1",
            parent: "",
            title: "Logo",
            content: "",
            state: ItemState.StateOpen,
            subItems: null,
            changedAt: "",
          },
        ],
      }}
    />,
  );

  await click(/^Website/);

  const draft = await screen.findByRole("region", { name: "Draft" });
  expect(within(draft).getByText("Final")).toBeDefined();
  expect(within(draft).getByText("Logo")).toBeDefined();
  expect(screen.queryByRole("alert")).toBeNull();
});

test("keeps the last list and says why where a later read fails", async () => {
  vi.useFakeTimers();
  const products = vi
    .fn<HubCore["products"]>()
    .mockResolvedValueOnce([
      {
        id: "p1",
        name: "Website",
        manager: "ada",
        organization: "acme",
        promotion: { title: "", summary: "", introduction: "", image: "" },
        published: false,
      },
    ])
    .mockRejectedValue(new Error("the hub is closed"));
  render(
    <Products
      org="acme"
      core={{
        ...stubHub,
        ...stubOrganization,
        ...stubRegisteredBots,
        participants: async () => PEOPLE,
        products,
      }}
    />,
  );
  await act(() => vi.advanceTimersByTimeAsync(0));

  await act(() => vi.advanceTimersByTimeAsync(2_000));

  expect(screen.getByRole("alert").textContent).toBe(
    "Couldn’t read the products: the hub is closed",
  );
  expect(
    [...screen.getByRole("list", { name: "Products" }).children].map(
      (row) => row.textContent,
    ),
  ).toEqual(["Website"]);
});

test("builds a product managed by a new group and runs an item through a branch", async () => {
  const core = { ...productHub(PEOPLE), ...stubOrganization };
  const handOn = vi.spyOn(core, "handOn");
  render(<Products org="acme" core={core} />);

  // A group, made from the manager's picker, manages the product.
  await click("New product");
  type("Name", "Website");
  await click("New group");
  const dialog = await screen.findByRole("dialog");
  fireEvent.change(within(dialog).getByRole("textbox", { name: "Name" }), {
    target: { value: "Crew" },
  });
  fireEvent.change(within(dialog).getByRole("combobox", { name: /^Lead/ }), {
    target: { value: "ada" },
  });
  fireEvent.click(within(dialog).getByRole("button", { name: "Create group" }));
  await screen.findByRole("option", { name: "Crew" });
  expect(
    (screen.getByRole("combobox", { name: /^Manager/ }) as HTMLSelectElement)
      .value,
  ).toBe("g1");
  await click("Create product");
  await screen.findByText("Managed by Crew");

  // A→B and A→{C,D}: A's next processes are B, C and D.
  await addProcess("B");
  await addProcess("C");
  await addProcess("D");
  await addProcess("A", ["B", "C", "D"]);

  await click("New item in A");
  type("Title", "Launch");
  await click("Create item");
  await screen.findByRole("heading", { name: "Launch" });

  // Two next processes make a sub-item in each, which the dialog says
  // before the owner confirms.
  await click("Hand on");
  fireEvent.click(screen.getByRole("checkbox", { name: "C" }));
  fireEvent.click(screen.getByRole("checkbox", { name: "D" }));
  expect(screen.getByRole("alertdialog").textContent).toContain(
    "This makes 2 sub-items, one in each of C and D. “Launch” waits until they are all done.",
  );
  await click("Make sub-items");
  expect(handOn).toHaveBeenCalledWith("i7", ["s4", "s5"]);

  const subs = await screen.findByRole("list", { name: "Sub-items of Launch" });
  expect([...subs.children].map((row) => row.textContent)).toEqual([
    "Launchin COpen",
    "Launchin DOpen",
  ]);
  expect(screen.getByText("Waiting on sub-items")).toBeDefined();

  for (const at of ["C", "D"]) {
    await click(`Launchin ${at}Open`);
    await screen.findByText(`In ${at} of Website`);
    await click("Finish");
    await screen.findByText("Done");
    await click("Launch");
  }
  await screen.findByText("In A of Website");
  expect(screen.getByText("Open")).toBeDefined();

  await click("Hand on");
  fireEvent.click(screen.getByRole("checkbox", { name: "B" }));
  await click(/^Hand on$/);
  await screen.findByText("In B of Website");
  await click("Finish");
  // Done itself, and each of its sub-items done.
  await waitFor(() => expect(screen.getAllByText("Done")).toHaveLength(3));
  expect(screen.queryByRole("button", { name: "Finish" })).toBeNull();

  // No view of it says who is a person and who a bot.
  expect(document.body.textContent).not.toMatch(/\b(bot|person|human)\b/i);
});

test("removes a product with its processes and items once the owner confirms", async () => {
  const core = { ...productHub(PEOPLE), ...stubOrganization };
  const product = await core.createProduct({ name: "Website", manager: "ada" });
  const draft = await core.addProcess(product.id, {
    name: "Draft",
    owner: "owner",
    next: null,
  });
  await core.createItem({
    product: product.id,
    process: draft.id,
    title: "Logo",
    content: "",
  });
  const removeProduct = vi.spyOn(core, "removeProduct");
  render(<Products org="acme" core={core} />);

  await click(/^Website/);
  await screen.findByRole("region", { name: "Draft" });
  await click("Remove");
  expect(screen.getByRole("alertdialog").textContent).toContain(
    "Its 1 process and 1 item go with it",
  );
  expect(removeProduct).not.toHaveBeenCalled();
  fireEvent.click(
    within(screen.getByRole("alertdialog")).getByRole("button", {
      name: "Remove",
    }),
  );

  expect(await screen.findByText("No products yet.")).toBeDefined();
  expect(removeProduct).toHaveBeenCalledWith(product.id);
});

test("says in words why the core keeps a process that holds items", async () => {
  const core = { ...productHub(PEOPLE), ...stubOrganization };
  const product = await core.createProduct({ name: "Website", manager: "ada" });
  const draft = await core.addProcess(product.id, {
    name: "Draft",
    owner: "owner",
    next: null,
  });
  await core.createItem({
    product: product.id,
    process: draft.id,
    title: "Logo",
    content: "",
  });
  render(<Products org="acme" core={core} />);

  await click(/^Website/);
  await click("Remove Draft");
  fireEvent.click(
    within(screen.getByRole("alertdialog")).getByRole("button", {
      name: "Remove",
    }),
  );

  expect((await screen.findByRole("alert")).textContent).toBe(
    "Couldn’t remove it: the process holds items",
  );
  expect(screen.getByRole("alertdialog")).toBeDefined();
});

test("shows the organization's bot usage above the products", async () => {
  const botUsage = vi.fn(async () => ({
    period: "2026-12-01",
    hours: 85,
    limit: 100,
    state: "warning",
    notices: [],
  }));
  render(
    <Products
      org="acme"
      core={{ ...productHub(PEOPLE), ...stubOrganization, botUsage }}
    />,
  );

  expect(await screen.findByText("85 of 100 hours this month")).toBeDefined();
  expect(botUsage).toHaveBeenCalledWith("acme");
});
