import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { forgetHeld } from "@garam/design/hooks/use-held";
import { stubLocalStorage } from "@garam/design/testing/storage";

import { App } from "./App";
import { NodeType } from "./cowork";
import { spaceMenu, toMenu, toTeamsList } from "./shellTesting";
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
  await show();
  toMenu("Teams");
  await toTeamsList("People");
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

test("an order being written in the Store is there as the Store is come back to", async () => {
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
  });
  fireEvent.click(screen.getByRole("button", { name: "Store" }));
  fireEvent.click(await screen.findByRole("button", { name: /Hand-made mug/ }));
  fireEvent.change(await screen.findByRole("textbox", { name: "Title" }), {
    target: { value: "Two mugs" },
  });

  toMenu("My bots");
  fireEvent.click(screen.getByRole("button", { name: "Store" }));

  expect(
    (
      (await screen.findByRole("textbox", {
        name: "Title",
      })) as HTMLInputElement
    ).value,
  ).toBe("Two mugs");
});
