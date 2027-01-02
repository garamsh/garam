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

import { Chat } from "./Chat";
import type { HubCore, Participant } from "../core/hub";
import {
  ListingState,
  LoginState,
  Advice,
  SignInKind,
  type Core,
} from "../core/place";
import { StarsContext } from "../components/stars";
import { stubCore } from "../testing/stubCore";
import { Kind } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/participant";
import {
  State,
  TaskState,
} from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/message";
import { Kind as MessageKind } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/message";

afterEach(cleanup);

const who = (id: string, kind: Participant["kind"], name: string) => ({
  id,
  kind,
  name,
  role: "",
  look: "",
});

const chatWith = (
  id: string,
  over: { name?: string; archived?: boolean } = {},
) => ({
  with: id,
  unread: 0,
  name: "",
  title: "",
  archived: false,
  ...over,
  last: {
    id: `last-${id}`,
    kind: MessageKind.KindChat,
    sender: "owner",
    recipient: id,
    group: "",
    body: "Hello",
    repliedTo: "",
    Card: "",
    sentAt: "2026-12-11T10:00:00Z",
    state: State.StateSent,
    task: TaskState.$zero,
  },
});

const listed = (...names: string[]) => ({
  state: ListingState.ListingRead,
  bots: names.map((name) => ({
    name,
    owner: "",
    revision: "1",
    role: "",
    harness: "claude-code",
    model: "",
    stopped: false,
    stopping: false,
    activity: { finished: [] },
  })),
  detail: "",
  user: "",
  daemonOlder: false,
});

function show(
  over: Partial<Core & HubCore>,
  chats: ReturnType<typeof chatWith>[],
  live: string[] = ["ada", "bo"],
) {
  render(
    <Chat
      finding={false}
      setFinding={() => {}}
      profile={() => null}
      newBot={() => {}}
      signInToClaude={() => {}}
      core={stubCore({
        participants: async () => [
          who("ada", Kind.KindBot, "Ada"),
          who("bo", Kind.KindBot, "Bo"),
          who("owner", Kind.KindPerson, "Sam"),
        ],
        conversations: async () => chats,
        listBots: async () => listed(...live) as never,
        ...over,
      })}
    />,
  );
}

const menuOf = async (name: string, item: string) => {
  fireEvent.contextMenu(
    (
      await screen.findByRole("button", {
        name: `Manage the chat with ${name}`,
      })
    ).closest("li")!,
  );
  fireEvent.click(await screen.findByRole("menuitem", { name: item }));
};

test("renames a chat from the row's menu", async () => {
  const setChat = vi.fn(async () => {});
  show({ setChat }, [chatWith("ada")]);

  await menuOf("Ada", "Rename");
  const field = screen.getByRole("textbox", { name: "Chat name" });
  fireEvent.change(field, { target: { value: " Release notes " } });
  fireEvent.submit(field);

  await waitFor(() =>
    expect(setChat).toHaveBeenCalledWith("ada", { name: "Release notes" }),
  );
});

test("stars a chat from the row's menu, which a phone's head does not", async () => {
  const toggle = vi.fn();
  render(
    <StarsContext.Provider
      value={{ all: [], starred: (_, id) => id === "bo", toggle }}
    >
      <Chat
        finding={false}
        setFinding={() => {}}
        profile={() => null}
        newBot={() => {}}
        signInToClaude={() => {}}
        core={stubCore({
          participants: async () => [
            who("ada", Kind.KindBot, "Ada"),
            who("bo", Kind.KindBot, "Bo"),
          ],
          conversations: async () => [chatWith("ada"), chatWith("bo")],
          listBots: async () => listed("ada", "bo") as never,
        })}
      />
    </StarsContext.Provider>,
  );

  await menuOf("Ada", "Star");
  expect(toggle).toHaveBeenCalledWith({
    kind: "chat",
    id: "ada",
    name: "Ada",
  });

  await menuOf("Bo", "Remove star");
  expect(toggle).toHaveBeenLastCalledWith({
    kind: "chat",
    id: "bo",
    name: "Bo",
  });
});

test("lists an archived chat only in the archive", async () => {
  show({}, [chatWith("ada"), chatWith("bo", { archived: true })]);

  const list = await screen.findByRole("list", { name: "Chats" });
  expect(within(list).queryByText("Bo")).toBeNull();

  fireEvent.click(screen.getByRole("button", { name: "Archived" }));

  const archive = screen.getByRole("list", { name: "Archived" });
  expect(within(archive).getByText("Bo")).toBeDefined();
  expect(within(archive).queryByText("Ada")).toBeNull();
});

test("archives the chats picked at once", async () => {
  const setChat = vi.fn(async () => {});
  show({ setChat }, [chatWith("ada"), chatWith("bo")]);

  await menuOf("Ada", "Select");
  fireEvent.click(screen.getByRole("checkbox", { name: "Bo" }));
  expect(screen.getByRole("status").textContent).toBe("2 selected");
  fireEvent.click(screen.getByRole("button", { name: "Archive" }));

  await waitFor(() => expect(setChat).toHaveBeenCalledTimes(2));
  expect(setChat).toHaveBeenCalledWith("bo", { archived: true });
});

test("asks once before a chat is deleted, and takes it off the list", async () => {
  const deleteChat = vi.fn(async () => ({
    keptBy: "",
    missing: "",
    retries: false,
    botRemoved: false,
  }));
  show({ deleteChat }, [chatWith("ada"), chatWith("bo")]);

  await menuOf("Bo", "Delete");
  const dialog = screen.getByRole("alertdialog");
  expect(dialog.textContent).toContain(
    "The files the bot made while working, its memory and documents stay.",
  );
  expect(deleteChat).not.toHaveBeenCalled();
  fireEvent.click(within(dialog).getByRole("button", { name: "Delete" }));

  await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
  expect(deleteChat).toHaveBeenCalledWith("bo");
  expect(
    within(screen.getByRole("list", { name: "Chats" })).queryByText("Bo"),
  ).toBeNull();
});

test("says what did not go and goes on with it when asked again", async () => {
  const deleteChat = vi
    .fn()
    .mockRejectedValueOnce(new Error("The service is not running."))
    .mockResolvedValue({
      keptBy: "",
      missing: "",
      retries: false,
      botRemoved: false,
    });
  show({ deleteChat }, [chatWith("ada")]);

  await menuOf("Ada", "Delete");
  const dialog = screen.getByRole("alertdialog");
  fireEvent.click(within(dialog).getByRole("button", { name: "Delete" }));

  expect((await within(dialog).findByRole("alert")).textContent).toContain(
    "The service is not running.",
  );
  fireEvent.click(within(dialog).getByRole("button", { name: "Delete" }));
  await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
  expect(deleteChat).toHaveBeenCalledTimes(2);
});

test("says where an engine keeps its record of a deleted chat", async () => {
  show(
    {
      deleteChat: async () => ({
        keptBy: "codex",
        missing: "",
        retries: false,
        botRemoved: false,
      }),
    },
    [chatWith("ada")],
  );

  await menuOf("Ada", "Delete");
  const dialog = screen.getByRole("alertdialog");
  fireEvent.click(within(dialog).getByRole("button", { name: "Delete" }));

  expect(
    await within(dialog).findByText(/codex still keeps its record/),
  ).toBeDefined();
  within(dialog).getByText("Chat deleted");
  fireEvent.click(within(dialog).getByRole("button", { name: "OK" }));
  await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
});

test("names the program this PC lacks to remove an engine's record", async () => {
  show(
    {
      deleteChat: async () => ({
        keptBy: "opencode",
        missing: "sqlite3",
        retries: true,
        botRemoved: false,
      }),
    },
    [chatWith("ada")],
  );

  await menuOf("Ada", "Delete");
  const dialog = screen.getByRole("alertdialog");
  fireEvent.click(within(dialog).getByRole("button", { name: "Delete" }));

  expect(
    await within(dialog).findByText(/opencode still keeps .* no sqlite3/),
  ).toBeDefined();
});

test("says this PC tries again to remove an engine's record", async () => {
  show(
    {
      deleteChat: async () => ({
        keptBy: "opencode",
        missing: "",
        retries: true,
        botRemoved: false,
      }),
    },
    [chatWith("ada")],
  );

  await menuOf("Ada", "Delete");
  const dialog = screen.getByRole("alertdialog");
  fireEvent.click(within(dialog).getByRole("button", { name: "Delete" }));

  expect(
    await within(dialog).findByText(/tries to remove it again/),
  ).toBeDefined();
});

test("says a removed bot's engine may keep a record of the chat", async () => {
  show(
    {
      deleteChat: async () => ({
        keptBy: "",
        missing: "",
        retries: false,
        botRemoved: true,
      }),
    },
    [chatWith("ada")],
  );

  await menuOf("Ada", "Delete");
  const dialog = screen.getByRole("alertdialog");
  fireEvent.click(within(dialog).getByRole("button", { name: "Delete" }));

  expect(
    await within(dialog).findByText(/removed bot’s engine may still keep/),
  ).toBeDefined();
});

test("keeps saying an engine's record stays while some chats did not go", async () => {
  const deleteChat = vi
    .fn()
    .mockResolvedValueOnce({
      keptBy: "codex",
      missing: "",
      retries: false,
      botRemoved: false,
    })
    .mockRejectedValueOnce(new Error("the daemon does not answer"))
    .mockResolvedValue({
      keptBy: "",
      missing: "",
      retries: false,
      botRemoved: false,
    });
  show({ deleteChat }, [chatWith("ada"), chatWith("bo")]);

  await menuOf("Ada", "Select");
  fireEvent.click(screen.getByRole("checkbox", { name: "Bo" }));
  fireEvent.click(screen.getByRole("button", { name: "Delete" }));
  const dialog = await screen.findByRole("alertdialog");
  fireEvent.click(within(dialog).getByRole("button", { name: "Delete" }));

  await within(dialog).findByRole("alert");
  within(dialog).getByText(/codex still keeps its record/);
  fireEvent.click(within(dialog).getByRole("button", { name: "Delete" }));

  await within(dialog).findByRole("button", { name: "OK" });
  within(dialog).getByText(/codex still keeps its record/);
});

test("reads a deleted bot's chat and offers nothing to write it with", async () => {
  show({}, [chatWith("bo")], ["ada"]);

  const list = await screen.findByRole("list", { name: "Chats" });
  expect(within(list).getByText("Deleted bot")).toBeDefined();
  expect(
    await screen.findByRole("heading", { level: 1, name: "Bo" }),
  ).toBeDefined();
  expect(screen.queryByRole("textbox")).toBeNull();
});

// A PC that holds no login of Claude's, at a daemon that names no bot
// which waits for one.
const signedOut: Partial<Core> = {
  login: async () => ({
    state: LoginState.LoginRead,
    login: { harness: "claude-code", state: "missing" },
    waitingNamed: false,
    detail: "",
  }),
  engines: async () => [
    {
      id: "claude-code",
      name: "Claude Code",
      company: "Anthropic",
      command: "claude",
      installed: true,
      signIn: { kind: SignInKind.SignInPlace, command: "" },
      hosts: null,
      models: [],
      keylessKnown: false,
      fetched: false,
      unfetchable: false,
      missing: [],
      elsewhere: false,
      advice: Advice.AdviceNone,
    },
  ],
};
const signInLine = { name: "Claude needs a sign-in" };

test("asks for a sign-in once in an archived chat", async () => {
  show(signedOut, [chatWith("ada", { archived: true })], ["ada"]);

  fireEvent.click(await screen.findByRole("button", { name: "Archived" }));
  fireEvent.click(
    within(screen.getByRole("list", { name: "Archived" })).getByText("Ada"),
  );

  await screen.findByRole("heading", { level: 1, name: "Ada" });
  expect(await screen.findAllByRole("region", signInLine)).toHaveLength(1);
});

test("asks for no sign-in in a deleted bot's chat", async () => {
  const login = vi.fn(signedOut.login!);
  show({ ...signedOut, login }, [chatWith("bo")], ["ada"]);

  await screen.findByRole("heading", { level: 1, name: "Bo" });
  await waitFor(() => expect(login).toHaveBeenCalled());
  await act(async () => {});
  expect(screen.queryByRole("region", signInLine)).toBeNull();
});
