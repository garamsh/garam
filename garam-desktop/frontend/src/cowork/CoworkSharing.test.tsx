import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import {
  OrgCoworkService,
  WorkTaskService,
} from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import { ShareRole } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/document";
import { Cowork } from "./Cowork";
import { coworkCore, NodeType, type PageSharing } from "../core/coworkCore";
import { workTaskCalls } from "../core/workTasks";
import { coworkNode, fakeCowork } from "../testing/stubCowork";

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
// as coworkCore.ts makes them.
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
  dialog.queryByRole("checkbox", { name: /^Restricted/ });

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
  expect(
    screen.getByRole("button", { name: /^Share/, hidden: true }).textContent,
  ).not.toMatch(/organization/i);
});

// A task's window may share the page the screen shows: a list read
// before that would take the new share away as it is written.
test("a page shared from a task's window is read again", async () => {
  const read = vi
    .spyOn(OrgCoworkService, "Sharing")
    .mockResolvedValue({ ...held });
  vi.spyOn(WorkTaskService, "Share").mockResolvedValue(undefined as never);
  await openShare();
  await waitFor(() => expect(read).toHaveBeenCalled());
  read.mockClear();

  await workTaskCalls.share("acme", "t1", "grn:acme/iam/document/p1", "Bob");

  await waitFor(() => expect(read).toHaveBeenCalled());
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
    shares?: PageSharing["shares"];
    space?: (space: ReturnType<typeof fakeCowork>) => void;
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
          shares: says.shares ?? [],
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
  says.space?.(space);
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

test("a move the server says changes access is asked first and carries its stamp", async () => {
  let asked: unknown[] = [];
  let made: unknown[] = [];
  const tree = await renderPlaces(["Plans", "Plans/Kickoff"], {
    only: [],
    above: () => ({}),
    space: (space) => {
      space.pages.previewMove = async (...of) => {
        asked = of;
        return { changesAccess: true, stamp: "s-1" };
      };
      const move = space.pages.move;
      space.pages.move = (...of) => {
        made = of;
        return move(...of);
      };
    },
  });

  await press(tree, "ArrowLeft");

  expect(await screen.findByText(/changes who can see it/)).toBeTruthy();
  expect(asked[0]).toBe("n-Plans/Kickoff");
  expect(made).toEqual([]);
  fireEvent.click(screen.getByRole("button", { name: "Move" }));
  await waitFor(() => expect(made[3]).toBe("s-1"));
});

test("a server that cannot say what a move changes is asked about first", async () => {
  const tree = await renderPlaces(["Plans", "Plans/Kickoff"], {
    only: [],
    above: () => ({}),
    space: (space) => {
      space.pages.previewMove = async () => ({
        changesAccess: false,
        unknown: true,
      });
    },
  });

  await press(tree, "ArrowLeft");

  expect(await screen.findByText(/may change who can see it/)).toBeTruthy();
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
  await screen.findByText(/Moved “Kickoff” into/);
  fireEvent.click(await screen.findByRole("button", { name: /^Share/ }));
  const dialog = within(await screen.findByRole("dialog"));

  await waitFor(() =>
    expect(narrowing(dialog)).toHaveProperty("checked", false),
  );
  expect(narrowing(dialog)).toHaveProperty("disabled", false);
});

test("a share write answered after the page moved does not stand", async () => {
  let above: Record<string, string> = { "n-Plans/Kickoff": "n-Plans" };
  let answer = () => {};
  vi.spyOn(OrgCoworkService, "SetShares").mockImplementation(
    (() =>
      new Promise((done) => {
        const was = above["n-Plans/Kickoff"];
        answer = () => done({ ...held, listedAbove: was });
      })) as unknown as typeof OrgCoworkService.SetShares,
  );
  const tree = await renderPlaces(["Plans", "Plans/Kickoff"], {
    only: ["n-Plans"],
    above: () => above,
    moved: () => {
      above = {};
    },
    space: (space) => {
      space.setShares = coworkCore.coworkSpace("acme").setShares;
    },
    shares: held.shares,
  });
  fireEvent.click(await tree.findByText("Kickoff"));
  const share = async () => {
    fireEvent.click(await screen.findByRole("button", { name: /^Share/ }));
    return within(await screen.findByRole("dialog"));
  };
  let dialog = await share();
  fireEvent.pointerDown(await dialog.findByRole("button", { name: "edit" }), {
    button: 0,
    ctrlKey: false,
  });
  fireEvent.click(await screen.findByRole("menuitem", { name: "comment" }));
  await waitFor(() => expect(OrgCoworkService.SetShares).toHaveBeenCalled());
  fireEvent.keyDown(screen.getByRole("dialog"), { key: "Escape" });
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());

  await press(tree, "ArrowLeft");
  await screen.findByText(/Moved “Kickoff” into/);
  answer();

  dialog = await share();
  await waitFor(() =>
    expect(narrowing(dialog)).toHaveProperty("checked", false),
  );
  expect(narrowing(dialog)).toHaveProperty("disabled", false);
});

test("a read of the tree answered late does not put a page back", async () => {
  let release: (() => void) | undefined;
  let holding = false;
  const tree = await renderPlaces(["Plans", "Plans/Kickoff", "Zed"], {
    only: [],
    above: () => ({}),
    space: (space) => {
      const list = space.pages.list;
      space.pages.list = async (...asked) => {
        const read = await list(...asked);
        if (holding && !release)
          await new Promise<void>((done) => {
            release = done;
          });
        return read;
      };
    },
  });
  const level = async () =>
    (await tree.findByRole("treeitem", { name: /Kickoff/ })).getAttribute(
      "aria-level",
    );
  await tree.findByRole("treeitem", { name: /Kickoff/ });

  holding = true;
  fireEvent.keyDown(await tree.findByRole("treeitem", { name: /Zed/ }), {
    key: "ArrowRight",
    altKey: true,
  });
  await waitFor(() => expect(release).toBeTruthy());
  await press(tree, "ArrowLeft");
  await waitFor(async () => expect(await level()).toBe("2"));
  release?.();
  await new Promise((done) => setTimeout(done, 50));

  expect(await level()).toBe("2");
});
