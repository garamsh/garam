import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import {
  byId,
  expectTouchSized,
  makePage,
  mount,
} from "../../../testing/cowork";
import type { Managers, Role } from "../../port/model";
import { ShareDialog } from "../share-dialog";
import { shareSummary } from "../summary";

const top = makePage("top", { title: "Plans" });
const own = makePage("own", {
  parent: "top",
  title: "Kickoff",
  share: [
    { who: "minji", role: "edit" },
    { who: "team-design", role: "comment" },
  ],
});
const child = makePage("child", { parent: "own", title: "Agenda" });

function dialog(
  over: {
    role?: Role | null;
    page?: typeof own;
    restricted?: boolean;
    above?: boolean;
    restrictionUnread?: boolean;
    shareRoles?: Role[];
    unread?: () => void;
    managers?: () => Promise<Managers | null>;
    told?: (page: string, who: string[] | null) => void;
    // What an app with no such thing leaves out.
    without?: ("orgDefault" | "setOrgRole")[];
  } = {},
) {
  const page = over.page ?? own;
  const pages = byId(top, own, child, page);
  if (over.restricted) pages[own.id] = { ...own, restricted: true };
  if (over.above) pages[own.id] = { ...own, restrictedBy: "top" };
  const calls = {
    setShare: vi.fn(),
    setOrgRole: vi.fn(),
    setPublicLink: vi.fn(),
    close: vi.fn(),
  };
  mount(
    <ShareDialog
      page={pages[page.id]}
      pages={pages}
      orgDefault={over.without?.includes("orgDefault") ? undefined : "view"}
      owner="me"
      managers={over.managers && { read: over.managers, of: 1 }}
      told={over.told}
      open
      close={calls.close}
      closed={() => {}}
      role={over.role === undefined ? "manage" : over.role}
      setShare={calls.setShare}
      setOrgRole={
        over.without?.includes("setOrgRole") ? undefined : calls.setOrgRole
      }
      setPublicLink={calls.setPublicLink}
      unread={over.unread}
      restrictionUnread={over.restrictionUnread}
    />,
    { shareRoles: over.shareRoles },
  );
  return calls;
}

const row = (name: string) =>
  screen.getByText(name).closest("li") as HTMLElement;

describe("the Share dialog", () => {
  it("draws who manages the page as read, in place of the owner", async () => {
    dialog({ managers: async () => ({ who: ["loa"] }) });
    const line = await screen.findByText("Loa");
    expect(
      within(line.closest("li") as HTMLElement).getByText("role.manage"),
    ).toBeTruthy();
    expect(screen.queryByText("Me")).toBeNull();
  });

  it("draws the owner where nothing tells who manages", async () => {
    dialog({ managers: async () => null });
    expect(await screen.findByText("Me")).toBeTruthy();
  });

  it("says a folder shows its words alone where only those are shown", () => {
    const folder = makePage("d", { title: "Box", folder: true });
    dialog({ page: folder });
    const note = screen.getByText("folder.shareNote");
    const link = screen.getByRole("checkbox", { name: "share.publicLink" });
    expect(link.compareDocumentPosition(note)).toBe(
      Node.DOCUMENT_POSITION_FOLLOWING,
    );
  });

  it("does not say it to a member who shares a folder and has no link", () => {
    const folder = makePage("d", { title: "Box", folder: true });
    dialog({ page: folder, role: "edit" });
    expect(screen.queryByText("folder.shareNote")).toBeNull();
  });

  it("says it of a folder in a person's own Cowork", () => {
    const folder = makePage("d", { title: "Box", folder: true });
    dialog({ page: folder, without: ["orgDefault", "setOrgRole"] });
    expect(screen.getByText("folder.shareNote")).toBeVisible();
  });

  it("lists the owner, each grant by name and the organization's own line", () => {
    dialog();
    expect(row("Me")).toHaveTextContent("role.manage");
    expect(row("Minji")).toHaveTextContent("role.edit");
    expect(row("Design team")).toHaveTextContent("role.comment");
    expect(screen.getByText("share.org")).toBeVisible();
    expect(row("Minji")).toHaveTextContent("share.reach n=1");
  });

  it("offers only the roles the app keeps", async () => {
    dialog({ shareRoles: ["comment", "edit"] });
    await userEvent.click(within(row("Minji")).getByRole("button"));
    expect(screen.getAllByRole("menuitem").map((i) => i.textContent)).toEqual([
      "role.comment",
      "role.edit",
      "share.remove",
    ]);
  });

  it("says the grants could not be read, and writes nothing until they are", async () => {
    const unread = vi.fn();
    dialog({ unread });
    expect(screen.getByRole("alert")).toHaveTextContent("share.unread");
    expect(screen.queryByRole("textbox")).toBeNull();
    expect(screen.queryByRole("checkbox")).toBeNull();
    expect(within(row("Minji")).queryByRole("button")).toBeNull();
    await userEvent.click(screen.getByRole("button", { name: "save.retry" }));
    expect(unread).toHaveBeenCalled();
  });

  it("lets a manager change a role among all four", async () => {
    const { setShare } = dialog();
    await userEvent.click(within(row("Minji")).getByRole("button"));
    expect(screen.getAllByRole("menuitem").map((i) => i.textContent)).toEqual([
      "role.view",
      "role.comment",
      "role.edit",
      "role.manage",
      "share.remove",
    ]);
    await userEvent.click(
      screen.getByRole("menuitem", { name: "role.manage" }),
    );
    expect(setShare).toHaveBeenCalledWith([
      { who: "minji", role: "manage" },
      { who: "team-design", role: "comment" },
    ]);
  });

  it("says no pages under it are reached by a grant of one page alone", () => {
    dialog({
      page: makePage("own", {
        parent: "top",
        title: "Kickoff",
        share: [
          { who: "minji", role: "edit", pageOnly: true },
          { who: "team-design", role: "comment" },
        ],
      }),
    });
    expect(row("Minji")).not.toHaveTextContent("share.reach");
    expect(row("Design team")).toHaveTextContent("share.reach n=1");
  });

  it("offers no managing by a grant of one page alone", async () => {
    dialog({
      page: makePage("own", {
        parent: "top",
        title: "Kickoff",
        share: [{ who: "minji", role: "edit", pageOnly: true }],
      }),
    });
    await userEvent.click(within(row("Minji")).getByRole("button"));
    expect(screen.getByRole("menuitem", { name: "role.edit" })).toBeVisible();
    expect(
      screen.queryByRole("menuitem", { name: "role.manage" }),
    ).not.toBeInTheDocument();
  });

  it("removes a grant", async () => {
    const { setShare } = dialog();
    await userEvent.click(within(row("Minji")).getByRole("button"));
    await userEvent.click(
      screen.getByRole("menuitem", { name: "share.remove" }),
    );
    expect(setShare).toHaveBeenCalledWith([
      { who: "team-design", role: "comment" },
    ]);
  });

  it("adds a person or a team found by name, as an editor, and not one already there", async () => {
    const { setShare } = dialog({
      page: { ...own, share: [{ who: "team-design", role: "view" }] },
    });
    await userEvent.type(
      screen.getByRole("textbox", { name: "share.add" }),
      "lo",
    );
    await userEvent.click(screen.getByRole("button", { name: "Loa" }));
    expect(setShare).toHaveBeenCalledWith([
      { who: "team-design", role: "view" },
      { who: "loa", role: "edit" },
    ]);
    await userEvent.type(
      screen.getByRole("textbox", { name: "share.add" }),
      "design",
    );
    expect(screen.queryByRole("button", { name: "Design team" })).toBeNull();
  });

  it("changes the role of the organization's members", async () => {
    const { setOrgRole } = dialog();
    await userEvent.click(within(row("share.org")).getByRole("button"));
    await userEvent.click(
      screen.getByRole("menuitem", { name: "role.comment" }),
    );
    expect(setOrgRole).toHaveBeenCalledWith("comment");
  });

  it("narrows the page to the grants named, and drops the organization's line", async () => {
    const { setShare } = dialog();
    await userEvent.click(screen.getAllByRole("checkbox")[0]);
    expect(setShare).toHaveBeenCalledWith(own.share, true);
  });

  it("shows a narrowed page as restricted, with no role for the organization", () => {
    dialog({ restricted: true });
    expect(screen.getByText("share.restrictedHere")).toBeVisible();
    expect(
      within(row("share.restrictedHere")).queryByRole("button"),
    ).toBeNull();
  });

  it("says nothing of the narrowing where the list alone is changed", async () => {
    const { setShare } = dialog({ restricted: true });
    await userEvent.click(within(row("Minji")).getByRole("button"));
    await userEvent.click(
      screen.getByRole("menuitem", { name: "role.comment" }),
    );
    expect(setShare.mock.calls[0]).toHaveLength(1);
  });

  it("changes no narrowing that has not been read", () => {
    dialog({ restrictionUnread: true });
    expect(screen.getAllByRole("checkbox")[0]).toBeDisabled();
    expect(
      screen.getByRole("button", { name: "share.sameAsAbove" }),
    ).toBeDisabled();
  });

  it("shows what a page above narrows, which is changed there", () => {
    dialog({ above: true });
    expect(row("share.restrictedHere")).toHaveTextContent(
      "share.inherited page=Plans",
    );
    expect(screen.getAllByRole("checkbox")[0]).toBeChecked();
    expect(screen.getAllByRole("checkbox")[0]).toBeDisabled();
  });

  it("says a page above narrows it without naming one that cannot be seen", () => {
    dialog({ page: { ...own, restrictedBy: "unseen" } });
    expect(row("share.restrictedHere")).toHaveTextContent(
      "share.narrowedAbove",
    );
    expect(row("share.restrictedHere")).not.toHaveTextContent(
      /share\.narrowed(?!Above)/,
    );
  });

  it("draws who manages the page on one line, and no identifier", async () => {
    dialog({ managers: async () => ({ who: ["minji", "grn:nobody"] }) });
    await waitFor(() => expect(row("Minji")).toHaveTextContent("role.manage"));
    expect(screen.getAllByText("Minji")).toHaveLength(1);
    expect(screen.queryByText("grn:nobody")).toBeNull();
  });

  it("takes a demoted manager off the managers' line at once", async () => {
    const told = vi.fn();
    dialog({
      page: { ...own, share: [{ who: "minji", role: "manage" }] },
      managers: async () => ({ who: ["minji"] }),
      told,
    });
    await waitFor(() => expect(told).toHaveBeenCalled());
    await userEvent.click(within(row("Minji")).getByRole("button"));
    await userEvent.click(screen.getByRole("menuitem", { name: "role.edit" }));
    expect(told).toHaveBeenLastCalledWith("own", []);
  });

  it("keeps the share's line of a manager nobody names", async () => {
    dialog({
      page: { ...own, share: [{ who: "grn:nobody", role: "edit" }] },
      managers: async () => ({ who: ["grn:nobody"] }),
    });
    await waitFor(() =>
      expect(screen.queryByText("Me")).not.toBeInTheDocument(),
    );
    expect(row("grn:nobody")).toHaveTextContent("role.edit");
  });

  it("tells no count where only some managers were asked about", async () => {
    const told = vi.fn();
    dialog({
      managers: async () => ({ who: ["minji"], partial: true }),
      told,
    });
    await waitFor(() => expect(told).toHaveBeenCalledWith("own", null));
    expect(row("Minji")).toHaveTextContent("role.manage");
  });

  it("turns the link for anyone on and off", async () => {
    const { setPublicLink } = dialog();
    await userEvent.click(
      screen.getByRole("checkbox", { name: /share.publicLink/ }),
    );
    expect(setPublicLink).toHaveBeenCalledWith(true);
  });

  it("takes the page back to the access above it", async () => {
    const { setShare } = dialog();
    await userEvent.click(
      screen.getByRole("button", { name: "share.sameAsAbove" }),
    );
    expect(setShare).toHaveBeenCalledWith(undefined);
  });

  it("shows a page under another the access it goes by, said to come from above", () => {
    dialog({ page: child as typeof own });
    expect(row("Minji")).toHaveTextContent("share.inherited page=Kickoff");
    expect(
      screen.queryByRole("button", { name: "share.sameAsAbove" }),
    ).toBeNull();
  });

  it("shows a reader the list as words, with nothing that opens or changes", () => {
    dialog({ role: "edit" });
    expect(screen.getByText("share.onlyManage")).toBeVisible();
    expect(screen.queryByRole("textbox", { name: "share.add" })).toBeNull();
    expect(screen.queryByRole("checkbox")).toBeNull();
    expect(within(row("Minji")).queryByRole("button")).toBeNull();
    expect(within(row("Minji")).getByText("role.edit")).toBeVisible();
  });

  it("only tints the page behind it", () => {
    dialog();
    expect(document.querySelector('[data-slot="dialog-overlay"]')).toHaveClass(
      "flat-shade",
    );
  });

  it("gives every press 44px with a finger", () => {
    dialog();
    expectTouchSized(document.body);
  });
});

describe("the word on the Share button", () => {
  const t = (w: string, v?: Record<string, string | number>) =>
    `${w}${v ? ` ${v.n}` : ""}`;
  const grants = [{ who: "minji", role: "edit" as const }];

  it("says everyone where no page narrows who is reached, and how many more", () => {
    expect(shareSummary(t, { grants: [], from: null })).toBe("share.everyone");
    expect(
      shareSummary(t, { grants, from: makePage("a", { share: grants }) }),
    ).toBe("share.everyonePlus 1");
  });

  it("counts each person once where a page narrows it, and only once all are known", () => {
    const from = makePage("a", { restricted: true });
    expect(shareSummary(t, { grants, from })).toBe("share.restrictedHere");
    expect(
      shareSummary(t, { grants, from }, { managers: ["me", "minji"] }),
    ).toBe("share.count 2");
    expect(
      shareSummary(
        t,
        { grants, from },
        { managers: ["me"], teams: [{ id: "minji" }] },
      ),
    ).toBe("share.restrictedHere");
    expect(
      shareSummary(t, { grants, from: null }, { above: true, managers: [] }),
    ).toBe("share.restrictedHere");
  });
});

describe("the organization's line where its role cannot be changed", () => {
  const org = () => screen.queryByText(/^share\.(org|restrictedHere)$/);

  it("says the role as words", () => {
    dialog({ without: ["setOrgRole"] });
    const line = org()!.closest("li")!;
    expect(line).toHaveTextContent("role.view");
    expect(within(line).queryByRole("button")).toBeNull();
  });

  it("still says the page is narrowed", () => {
    dialog({ without: ["setOrgRole"], restricted: true });
    expect(org()).toHaveTextContent("share.restrictedHere");
  });

  it("is left out where there is no organization", () => {
    dialog({ without: ["orgDefault", "setOrgRole"] });
    expect(org()).toBeNull();
    expect(row("Minji")).toBeVisible();
  });
});

it("does not offer the organization's role under a page that narrows", () => {
  const narrowing = { ...top, restricted: true };
  mount(
    <ShareDialog
      page={own}
      pages={byId(narrowing, own)}
      orgDefault="edit"
      owner="me"
      open
      close={() => {}}
      closed={() => {}}
      role="manage"
      setShare={() => {}}
      setOrgRole={() => {}}
    />,
  );
  expect(
    screen.getByRole("checkbox", { name: /share\.restrict/ }),
  ).toBeChecked();
  expect(screen.getByText("share.restrictedHere")).toBeInTheDocument();
  expect(screen.queryByText("share.org")).not.toBeInTheDocument();
});
