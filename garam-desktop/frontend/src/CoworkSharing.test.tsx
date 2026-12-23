import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { OrgCoworkService } from "../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import { ShareRole } from "../bindings/github.com/garamsh/garam/garam-desktop/internal/document";
import { Cowork } from "./Cowork";
import { coworkCore, NodeType, type PageSharing } from "./cowork";
import { coworkNode, fakeCowork } from "./stubCowork";

afterEach(cleanup);

const BOB = "grn:acme/iam/user/bob";
const held: PageSharing = {
  shares: [
    {
      id: "share-1",
      recipient: BOB,
      name: "Bob",
      bot: false,
      role: ShareRole.RoleEdit,
      by: "grn:acme/iam/user/ada",
      at: "2026-12-14T09:00:00Z",
    },
  ],
  listedOnly: false,
  recipients: [],
  shared: true,
  bytes: 0,
  limit: 0,
};

// An organization's page whose sharing goes through the app's own calls,
// as cowork.ts makes them.
async function openShare() {
  const acme = coworkCore.coworkSpace("acme");
  const space = {
    ...fakeCowork([coworkNode("Readme", NodeType.NodePage)], "server"),
    sharing: acme.sharing,
    setShares: acme.setShares,
  };
  render(
    <Cowork
      openLink={vi.fn()}
      account="grn:user:sam"
      core={{ coworkSpace: () => space }}
      space="acme"
      title="Acme"
    />,
  );
  const tree = within(await screen.findByRole("tree"));
  fireEvent.click(await tree.findByText("Readme"));
  fireEvent.click(await screen.findByRole("button", { name: /^Share/ }));
  return within(await screen.findByRole("dialog"));
}

const narrowing = (dialog: Awaited<ReturnType<typeof openShare>>) =>
  dialog.queryByRole("checkbox", { name: /^Only those listed/ });

test("the narrowing cannot be set where the sharing was not read", async () => {
  vi.spyOn(OrgCoworkService, "Sharing").mockRejectedValue(new Error("down"));
  const dialog = await openShare();

  await waitFor(() => expect(OrgCoworkService.Sharing).toHaveBeenCalled());
  expect(narrowing(dialog)).toBeNull();
});

// The page reads who it is shared with, and then the screen reads what
// narrows it: the second read may still be on its way.
test("the narrowing cannot be set before the sharing is read", async () => {
  vi.spyOn(OrgCoworkService, "Sharing")
    .mockReturnValue(new Promise(() => {}) as never)
    .mockResolvedValueOnce({ ...held });
  const dialog = await openShare();

  expect(narrowing(dialog)).toHaveProperty("disabled", true);
});

test("a role changed alone says nothing of the narrowing", async () => {
  vi.spyOn(OrgCoworkService, "Sharing").mockResolvedValue({ ...held });
  const set = vi
    .spyOn(OrgCoworkService, "SetShares")
    .mockResolvedValue({ ...held });
  const dialog = await openShare();

  // The read gives the box back: it was not locked for good.
  await waitFor(() =>
    expect(narrowing(dialog)).toHaveProperty("disabled", false),
  );
  fireEvent.pointerDown(await dialog.findByRole("button", { name: "edit" }), {
    button: 0,
    ctrlKey: false,
  });
  fireEvent.click(await screen.findByRole("menuitem", { name: "comment" }));

  await waitFor(() => expect(set).toHaveBeenCalled());
  expect(set.mock.calls[0][3]).toBeNull();
});

// A tree of pages that only those listed reach: those `only` names by
// themselves, and under them what `above` says. The sharing of a page in
// `refused` is not the mover's to read.
async function renderPlaces(
  paths: string[],
  says: {
    only: string[];
    above: () => Record<string, string>;
    refused?: string[];
    moved?: () => void;
  },
) {
  vi.spyOn(OrgCoworkService, "Sharing").mockImplementation(((
    _: string,
    id: string,
  ) =>
    says.refused?.includes(id)
      ? Promise.reject(new Error("refused"))
      : Promise.resolve({
          ...held,
          shares: [],
          listedOnly: says.only.includes(id),
          listedAbove: says.above()[id],
        })) as unknown as typeof OrgCoworkService.Sharing);
  const space = {
    ...fakeCowork(
      paths.map((path) => coworkNode(path)),
      "server",
    ),
    sharing: coworkCore.coworkSpace("acme").sharing,
  };
  const move = space.pages.move;
  space.pages.move = (...asked) => {
    says.moved?.();
    return move(...asked);
  };
  render(
    <Cowork
      openLink={vi.fn()}
      account="grn:user:sam"
      core={{ coworkSpace: () => space }}
      space="acme"
      title="Acme"
    />,
  );
  const tree = within(await screen.findByRole("tree"));
  fireEvent.keyDown(await tree.findByRole("treeitem", { name: /Plans/ }), {
    key: "ArrowRight",
  });
  return tree;
}

const press = async (
  tree: Awaited<ReturnType<typeof renderPlaces>>,
  key: "ArrowLeft" | "ArrowRight",
) =>
  fireEvent.keyDown(await tree.findByRole("treeitem", { name: /Kickoff/ }), {
    key,
    altKey: true,
  });

test("moving a page out from under one the mover cannot read says access changed", async () => {
  const tree = await renderPlaces(["Plans", "Plans/Kickoff"], {
    only: ["n-Plans"],
    above: () => ({ "n-Plans/Kickoff": "n-Plans" }),
    refused: ["n-Plans"],
  });

  await press(tree, "ArrowLeft");

  expect(await screen.findByText(/Access now follows/)).toBeTruthy();
});

test("a move from one narrowed page to another says access changed", async () => {
  const tree = await renderPlaces(["Plans", "Plans/Secrets", "Plans/Kickoff"], {
    only: ["n-Plans", "n-Plans/Secrets"],
    above: () => ({
      "n-Plans/Secrets": "n-Plans",
      "n-Plans/Kickoff": "n-Plans",
    }),
  });

  await press(tree, "ArrowRight");

  expect(await screen.findByText(/Access now follows/)).toBeTruthy();
});

test("a page open while it moves out reads its sharing again", async () => {
  let above: Record<string, string> = { "n-Plans/Kickoff": "n-Plans" };
  const tree = await renderPlaces(["Plans", "Plans/Kickoff"], {
    only: ["n-Plans"],
    above: () => above,
    moved: () => {
      above = {};
    },
  });
  fireEvent.click(await tree.findByText("Kickoff"));
  await waitFor(() =>
    expect(OrgCoworkService.Sharing).toHaveBeenCalledWith(
      expect.anything(),
      "n-Plans/Kickoff",
    ),
  );

  await press(tree, "ArrowLeft");
  await screen.findByText(/Access now follows/);
  fireEvent.click(await screen.findByRole("button", { name: /^Share/ }));
  const dialog = within(await screen.findByRole("dialog"));

  await waitFor(() =>
    expect(narrowing(dialog)).toHaveProperty("checked", false),
  );
  expect(narrowing(dialog)).toHaveProperty("disabled", false);
});
