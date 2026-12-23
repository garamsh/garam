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
  const box = narrowing(dialog);
  expect(box === null || box.hasAttribute("disabled")).toBe(true);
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

test("moving a page out from under a narrowed one says access changed", async () => {
  vi.spyOn(OrgCoworkService, "Sharing").mockImplementation(((
    _: string,
    id: string,
  ) =>
    Promise.resolve({
      ...held,
      shares: [],
      listedOnly: id === "n-Plans",
      listedAbove: id === "n-Plans" ? undefined : "n-Plans",
    })) as unknown as typeof OrgCoworkService.Sharing);
  const space = {
    ...fakeCowork([coworkNode("Plans"), coworkNode("Plans/Kickoff")], "server"),
    sharing: coworkCore.coworkSpace("acme").sharing,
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
  fireEvent.keyDown(await tree.findByRole("treeitem", { name: /Kickoff/ }), {
    key: "ArrowLeft",
    altKey: true,
  });

  expect(await screen.findByText(/Access now follows/)).toBeTruthy();
});
