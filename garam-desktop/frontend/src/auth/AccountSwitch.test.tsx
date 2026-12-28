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

import { stubLocalStorage } from "@garam/design/testing/storage";

import { App } from "../App";
import { CloseGuard } from "../computer/CloseGuard";
import { NodeType } from "../core/coworkCore";
import { Cowork } from "../cowork/Cowork";
import { keepCowork } from "../cowork/coworkKept";
import { toMenu } from "../testing/shellTesting";
import { stubCore } from "../testing/stubCore";
import { coworkNode, fakeCowork } from "../testing/stubCowork";
import { organizationsOf } from "../testing/stubOrganization";

stubLocalStorage();

afterEach(() => {
  cleanup();
  localStorage.clear();
});

// A space with one page, whose writes fail until `online` is called.
const offline = (storage: "pc" | "server") => {
  const space = fakeCowork(
    [coworkNode("Readme", NodeType.NodePage, { body: "There." })],
    storage,
  );
  const written = space.pages.change;
  space.pages.change = async () => {
    throw new TypeError("offline");
  };
  return {
    space,
    online: () => {
      space.pages.change = written;
    },
    name: () => space.nodes.find((n) => n.id === "n-Readme")?.name,
  };
};

// Lets the try a screen makes as it is taken down come back refused.
const settled = () =>
  act(() => new Promise<void>((done) => setTimeout(done, 20)));

const person = (id: string) => ({ id, name: id, orgs: [] });
const openReadme = async () =>
  fireEvent.click(
    await within(await screen.findByRole("tree")).findByRole("treeitem", {
      name: /^Readme/,
    }),
  );
// Past the pause that typing waits for before it is sent.
const SENT = { timeout: 3000 };

const title = async () => screen.findByRole("textbox", { name: "Title" });
const write = async (words: string) => {
  const box = await title();
  box.textContent = words;
  fireEvent.input(box);
  await screen.findByText("Not saved: the server cannot be reached", {}, SENT);
};

const screenOf = (
  core: ReturnType<typeof stubCore>,
  space: string,
  account: string,
) => (
  <Cowork
    core={core}
    space={space}
    account={account}
    title="Acme"
    openLink={() => {}}
  />
);

// What one account wrote in an organization and could not save, then
// left.
const leftBy = async (account: string) => {
  const org = offline("server");
  let ask = (_: boolean) => {};
  const close = vi.fn(async () => {});
  let who = account;
  const core = stubCore({
    coworkSpace: () => org.space,
    me: async () => person(who),
    onClosing: (to) => {
      ask = to;
      return () => {};
    },
    close,
  });
  const down = render(screenOf(core, "o1", account));
  await openReadme();
  await write("A's words");
  down.unmount();
  await settled();
  org.online();
  return {
    org,
    core,
    close,
    ask: () => act(() => ask(false)),
    become: (next: string) => {
      who = next;
    },
  };
};

test("closing the app under another account writes nothing the one before left", async () => {
  const left = await leftBy("grn:user:a");
  left.become("grn:user:b");
  render(<CloseGuard core={left.core} />);

  await left.ask();

  await waitFor(() => expect(left.close).toHaveBeenCalled());
  expect(left.org.name()).toBe("Readme");
  expect(screen.queryByRole("alertdialog")).toBeNull();
});

test("another account sees nothing the one before left while the members are unread", async () => {
  const left = await leftBy("grn:user:a");
  left.become("grn:user:b");
  left.org.space.people = () => new Promise(() => {});

  render(screenOf(left.core, "o1", "grn:user:b"));
  await openReadme();

  expect((await title()).textContent).toBe("Readme");
  await act(() => keepCowork(left.core, "grn:user:b"));
  expect(left.org.name()).toBe("Readme");
});

test("an organization's Cowork waits until the account is known", () => {
  render(screenOf(stubCore(), "o1", ""));

  expect(screen.queryByRole("button", { name: "New page" })).toBeNull();
});

test("signing out asks about an organization's unsaved writing, keeps the person's own, and leaves the next account neither", async () => {
  const org = offline("server");
  const mine = offline("pc");
  let who = "grn:user:a";
  const signOut = vi.fn(async () => ({ revoked: true }));
  const core = stubCore({
    ...organizationsOf([{ id: "o1", name: "Acme" }], "o1"),
    coworkSpace: (space) => (space === "" ? mine.space : org.space),
    me: async () => person(who),
    signOut,
    startSignIn: async () => ({ url: "" }),
  });
  render(<App core={core} />);
  await screen.findByRole("button", { name: "Acme, switch organization" });
  toMenu("Cowork");
  await openReadme();
  await write("A's words");
  toMenu("My documents");
  await settled();
  await openReadme();
  await write("My words");
  const out = async () => {
    fireEvent.keyDown(screen.getByRole("button", { name: "Account" }), {
      key: "Enter",
    });
    fireEvent.click(await screen.findByRole("menuitem", { name: "Sign out" }));
    return within(await screen.findByRole("alertdialog"));
  };

  fireEvent.click((await out()).getByRole("button", { name: "Stay" }));
  expect(signOut).not.toHaveBeenCalled();
  fireEvent.click(
    (await out()).getByRole("button", { name: "Sign out anyway" }),
  );
  await waitFor(() => expect(signOut).toHaveBeenCalled());

  who = "grn:user:b";
  await settled();
  org.online();
  fireEvent.click(await screen.findByRole("button", { name: "Sign in" }));
  fireEvent.click(
    within(screen.getByRole("main")).getByRole("button", { name: "Sign in" }),
  );
  await screen.findByRole("button", { name: "Account" });
  mine.online();
  await act(() => keepCowork(core, "grn:user:b"));

  expect(org.name()).toBe("Readme");
  expect(mine.name()).toBe("My words");
});

test("writing no later try will keep is shown to be copied and can be given up", async () => {
  const space = fakeCowork(
    [coworkNode("Readme", NodeType.NodePage, { body: "There." })],
    "server",
  );
  space.pages.change = async () => {
    throw Object.assign(new Error("gone"), { status: 404 });
  };
  let ask = (_: boolean) => {};
  const close = vi.fn(async () => {});
  const copy = vi.fn(async () => {});
  const core = stubCore({
    coworkSpace: () => space,
    me: async () => person("grn:user:a"),
    onClosing: (to) => {
      ask = to;
      return () => {};
    },
    close,
    copy,
  });
  const down = render(screenOf(core, "o1", "grn:user:a"));
  await openReadme();
  const box = await title();
  box.textContent = "Kept nowhere";
  fireEvent.input(box);
  await settled();
  down.unmount();
  await settled();
  render(<CloseGuard core={core} />);

  await act(() => ask(false));
  expect(close).not.toHaveBeenCalled();
  const dialog = within(await screen.findByRole("alertdialog"));
  fireEvent.click(dialog.getByRole("button", { name: "Copy" }));
  expect(copy).toHaveBeenCalledWith(expect.stringContaining("Kept nowhere"));
  fireEvent.click(dialog.getByRole("button", { name: "Discard this" }));

  // Nothing else is unkept, so the app goes on closing.
  await waitFor(() => expect(close).toHaveBeenCalled());
});

test("closing with nothing of an organization's unsaved asks nobody who is signed in", async () => {
  const mine = offline("pc");
  let ask = (_: boolean) => {};
  const close = vi.fn(async () => {});
  const me = vi.fn(async () => person("grn:user:a"));
  const core = stubCore({
    coworkSpace: () => mine.space,
    me,
    onClosing: (to) => {
      ask = to;
      return () => {};
    },
    close,
  });
  render(screenOf(core, "", ""));
  await openReadme();
  await write("My words");
  mine.online();
  render(<CloseGuard core={core} />);

  await act(() => ask(false));

  await waitFor(() => expect(close).toHaveBeenCalled());
  expect(mine.name()).toBe("My words");
  expect(me).not.toHaveBeenCalled();
});

test("an organization's Cowork shows that the account is being read, and offers to read it again", async () => {
  const again = vi.fn();
  const shown = (failure?: string) => (
    <Cowork
      core={stubCore()}
      space="o1"
      title="Acme"
      openLink={() => {}}
      accountFailure={failure}
      readAccount={again}
    />
  );
  const { rerender } = render(shown());
  expect(screen.getByRole("status").getAttribute("aria-busy")).toBe("true");

  rerender(shown("Could not read"));

  expect(screen.getByRole("alert").textContent).toBe("Could not read");
  fireEvent.click(screen.getByRole("button", { name: "Try again" }));
  expect(again).toHaveBeenCalled();
});
